// Package holding 提供持仓/成本/收益的 DB 编排层：
// 从初始持仓、已确认交易与分红记录构建事件时间线，调用纯计算引擎。
package holding

import (
	"context"
	"fmt"

	"fundapp/internal/model"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Service {
	return &Service{db: db}
}

// BuildEvents 构建基金的持仓事件时间线（仅含已确认交易，未确认交易不计入持仓）。
func (s *Service) BuildEvents(ctx context.Context, fundID uint) ([]Event, error) {
	var events []Event

	// 初始持仓（取基准日期最新的一条作为起点）
	var obs []model.OpeningBalance
	if err := s.db.WithContext(ctx).Where("fund_id = ?", fundID).
		Order("snapshot_date DESC").Find(&obs).Error; err != nil {
		return nil, err
	}
	if len(obs) > 0 {
		ob := obs[0]
		shares, _ := decimal.NewFromString(ob.Shares)
		cost, _ := decimal.NewFromString(ob.CostAmount)
		events = append(events, Event{
			Date: ob.SnapshotDate, Type: EventOpen, Shares: shares, Amount: cost,
		})
	}

	// 已确认交易
	var txs []model.Transaction
	if err := s.db.WithContext(ctx).
		Where("fund_id = ? AND deleted_at IS NULL AND status = ?", fundID, model.TxStatusConfirmed).
		Order("trade_date, id").Find(&txs).Error; err != nil {
		return nil, err
	}
	for _, tx := range txs {
		switch tx.Direction {
		case model.DirectionBuy:
			shares := decStr(tx.ConfirmedShares)
			amount := decStr(tx.ApplicationAmount)
			// 份额按 T 日净值确认，市值自 T 日起计入；可持有（分红/可卖出）自确认日起算
			holdDate := tx.IncomeStartDate
			if holdDate == "" {
				holdDate = tx.ExpectedConfirmDate
			}
			if holdDate == "" {
				holdDate = tx.TradeDate
			}
			events = append(events, Event{Date: tx.TradeDate, Type: EventBuy, Shares: shares, Amount: amount, HoldDate: holdDate})
		case model.DirectionSell:
			shares := decStr(tx.ConfirmedShares)
			if shares.IsZero() {
				shares = decStr(tx.RedemptionShares)
			}
			amount := decStr(tx.ConfirmedAmount)
			events = append(events, Event{Date: tx.TradeDate, Type: EventSell, Shares: shares, Amount: amount})
		}
	}

	// 分红：现金分红按权益登记日份额确认；红利再投资按除权日净值折算份额
	var divs []model.FundDividend
	if err := s.db.WithContext(ctx).Where("fund_id = ?", fundID).Find(&divs).Error; err != nil {
		return nil, err
	}
	var fund model.Fund
	if err := s.db.WithContext(ctx).First(&fund, fundID).Error; err != nil {
		return nil, err
	}
	for _, dv := range divs {
		perShare := decStr(dv.DividendPerShare)
		if perShare.IsZero() {
			continue
		}
		heldShares := SharesAt(events, dv.RecordDate)
		if heldShares.IsZero() {
			continue
		}
		amount := perShare.Mul(heldShares)
		if fund.DividendMethod == model.DividendReinvest {
			// 红利再投资：按除权日净值折算份额
			exDate := dv.ExDate
			if exDate == "" {
				exDate = dv.RecordDate
			}
			nav, err := s.officialNavAt(ctx, fundID, exDate)
			if err != nil || nav.IsZero() {
				// 净值缺失：不伪造折算份额，跳过并保留数据不完整状态
				continue
			}
			events = append(events, Event{
				Date: exDate, Type: EventDividendReinvest,
				Shares: amount.Div(nav), Amount: amount,
			})
		} else {
			events = append(events, Event{
				Date: dv.RecordDate, Type: EventDividendCash, Amount: amount, PerShare: perShare,
			})
		}
	}

	return events, nil
}

func decStr(s string) decimal.Decimal {
	d, _ := decimal.NewFromString(s)
	return d
}

// Position 计算当前持仓状态（份额/成本/已实现/分红收益）。
func (s *Service) Position(ctx context.Context, fundID uint) (*Position, error) {
	events, err := s.BuildEvents(ctx, fundID)
	if err != nil {
		return nil, err
	}
	p := NewPosition()
	p.ApplyAll(events)
	return p, nil
}

// LatestNav 最新净值（普通基金取正式净值，货币基金取万份收益记录，unit_nav 恒 1）。
func (s *Service) LatestNav(ctx context.Context, fundID uint) (*NavSnapshot, error) {
	navType, err := s.navTypeOf(ctx, fundID)
	if err != nil {
		return nil, err
	}
	var nav model.FundNav
	err = s.db.WithContext(ctx).
		Where("fund_id = ? AND nav_type = ?", fundID, navType).
		Order("nav_date DESC").First(&nav).Error
	if err != nil {
		return nil, nil // 缺失
	}
	return &NavSnapshot{Date: nav.NavDate, UnitNav: decStr(nav.UnitNav)}, nil
}

// navTypeOf 根据基金类型确定净值类型。
func (s *Service) navTypeOf(ctx context.Context, fundID uint) (string, error) {
	var fund model.Fund
	if err := s.db.WithContext(ctx).Select("fund_type", "user_category").First(&fund, fundID).Error; err != nil {
		return model.NavTypeOfficial, err
	}
	if fund.IsMoneyFund() {
		return model.NavTypeMoney, nil
	}
	return model.NavTypeOfficial, nil
}

// OfficialNavAt 某日的净值（按基金类型自动选择 official/money）。
func (s *Service) OfficialNavAt(ctx context.Context, fundID uint, date string) (decimal.Decimal, bool, error) {
	navType, err := s.navTypeOf(ctx, fundID)
	if err != nil {
		return decimal.Zero, false, err
	}
	var nav model.FundNav
	err = s.db.WithContext(ctx).
		Where("fund_id = ? AND nav_date = ? AND nav_type = ?", fundID, date, navType).
		First(&nav).Error
	if err != nil {
		return decimal.Zero, false, nil
	}
	return decStr(nav.UnitNav), true, nil
}

func (s *Service) officialNavAt(ctx context.Context, fundID uint, date string) (decimal.Decimal, error) {
	d, ok, _ := s.OfficialNavAt(ctx, fundID, date)
	if !ok {
		return decimal.Zero, fmt.Errorf("nav missing at %s", date)
	}
	return d, nil
}

// FundSummary 计算单只基金收益汇总。
func (s *Service) FundSummary(ctx context.Context, fundID uint) (Summary, error) {
	p, err := s.Position(ctx, fundID)
	if err != nil {
		return Summary{}, err
	}
	nav, err := s.LatestNav(ctx, fundID)
	if err != nil {
		return Summary{}, err
	}
	return ComputeSummary(p, nav), nil
}

// AvailableShares 可用于卖出的份额：当前已确认持仓份额 - 未确认卖出占用份额。
func (s *Service) AvailableShares(ctx context.Context, fundID uint) (decimal.Decimal, error) {
	return s.AvailableSharesAt(ctx, fundID, "")
}

// AvailableSharesAt 计算指定 T 日可用于卖出的份额：
// 仅统计在该日已确认生效的份额（买入自确认日/收益起算日起可卖出），
// 减去该日（含）之前已确认卖出与未确认卖出占用。
// asOfDate 为空表示不限制日期（当前全部持仓）。
func (s *Service) AvailableSharesAt(ctx context.Context, fundID uint, asOfDate string) (decimal.Decimal, error) {
	events, err := s.BuildEvents(ctx, fundID)
	if err != nil {
		return decimal.Zero, err
	}
	held := decimal.Zero
	for _, e := range events {
		// 买入/初始/再投资份额按可持有日期生效，卖出按交易日扣减
		effDate := e.Date
		if e.Type != EventSell {
			effDate = e.holdDate()
		}
		if asOfDate != "" && effDate > asOfDate {
			continue
		}
		switch e.Type {
		case EventOpen, EventBuy, EventDividendReinvest:
			held = held.Add(e.Shares)
		case EventSell:
			held = held.Sub(e.Shares)
		}
	}
	// 未确认卖出占用（pending/processing 且未删除）
	var txs []model.Transaction
	q := s.db.WithContext(ctx).
		Where("fund_id = ? AND deleted_at IS NULL AND direction = ? AND status IN ?", fundID, model.DirectionSell,
			[]string{model.TxStatusPending, model.TxStatusProcessing})
	if asOfDate != "" {
		q = q.Where("trade_date <= ?", asOfDate)
	}
	if err := q.Find(&txs).Error; err != nil {
		return decimal.Zero, err
	}
	locked := decimal.Zero
	for _, tx := range txs {
		locked = locked.Add(decStr(tx.RedemptionShares))
	}
	avail := held.Sub(locked)
	if avail.IsNegative() {
		avail = decimal.Zero
	}
	return avail, nil
}

// NavSeries 基金净值序列（升序，按基金类型自动选择 official/money），可选起始日期。
func (s *Service) NavSeries(ctx context.Context, fundID uint, fromDate string) ([]NavSnapshot, error) {
	navType, err := s.navTypeOf(ctx, fundID)
	if err != nil {
		return nil, err
	}
	var navs []model.FundNav
	q := s.db.WithContext(ctx).
		Where("fund_id = ? AND nav_type = ?", fundID, navType).
		Order("nav_date")
	if fromDate != "" {
		q = q.Where("nav_date >= ?", fromDate)
	}
	if err := q.Find(&navs).Error; err != nil {
		return nil, err
	}
	out := make([]NavSnapshot, 0, len(navs))
	for _, n := range navs {
		out = append(out, NavSnapshot{Date: n.NavDate, UnitNav: decStr(n.UnitNav)})
	}
	return out, nil
}

// MoneyIncomeSeries 货币基金每日收益序列（万份收益口径）。
func (s *Service) MoneyIncomeSeries(ctx context.Context, fundID uint, fromDate string) ([]DailyIncomePoint, error) {
	events, err := s.BuildEvents(ctx, fundID)
	if err != nil {
		return nil, err
	}
	// 货币基金：NavSnapshot.UnitNav 存万份收益
	var rows []model.FundNav
	q := s.db.WithContext(ctx).
		Where("fund_id = ? AND nav_type = ?", fundID, model.NavTypeMoney).
		Order("nav_date")
	if fromDate != "" {
		q = q.Where("nav_date >= ?", fromDate)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	incomes := make([]NavSnapshot, 0, len(rows))
	for _, r := range rows {
		incomes = append(incomes, NavSnapshot{Date: r.NavDate, UnitNav: decStr(r.DailyGrowth)})
	}
	return MoneyIncomeSeries(events, incomes), nil
}

// TotalMoneyIncome 货币基金累计收益。
func (s *Service) TotalMoneyIncome(ctx context.Context, fundID uint) (decimal.Decimal, error) {
	series, err := s.MoneyIncomeSeries(ctx, fundID, "")
	if err != nil {
		return decimal.Zero, err
	}
	total := decimal.Zero
	for _, p := range series {
		total = total.Add(p.Income)
	}
	return total, nil
}
