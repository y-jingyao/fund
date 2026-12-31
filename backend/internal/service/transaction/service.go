// Package transaction 交易管理服务：买入/卖出录入、T 日判断、
// 份额计算、可用份额校验、交易确认与撤销。
package transaction

import (
	"context"
	"errors"
	"fmt"
	"time"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"
	"fundapp/internal/service/tradecal"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	ErrNotFound     = errors.New("transaction not found")
	ErrFundNotFound = errors.New("fund not found")
	ErrInsufficient = errors.New("卖出份额超过可用份额")
)

// parseFee 解析手动填写的费用（空值视为 0，不允许负数）。
func parseFee(s string) (decimal.Decimal, error) {
	if s == "" {
		return decimal.Zero, nil
	}
	fee, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("费用金额格式错误")
	}
	if fee.IsNegative() {
		return decimal.Zero, fmt.Errorf("费用不能为负数")
	}
	return fee, nil
}

type Service struct {
	db   *gorm.DB
	cal  *tradecal.Calendar
	hold *holding.Service
}

func New(db *gorm.DB, cal *tradecal.Calendar, hold *holding.Service) *Service {
	return &Service{db: db, cal: cal, hold: hold}
}

// CreateInput 买入/卖出录入。
type CreateInput struct {
	FundID          uint      `json:"fund_id" binding:"required"`
	Direction       string    `json:"direction" binding:"required"` // buy / sell
	Amount          string    `json:"amount"`                       // 买入：申购金额（含费总投入）
	Shares          string    `json:"shares"`                       // 卖出：卖出份额
	FeeAmount       string    `json:"fee_amount"`                   // 手动填写的申购费/赎回费（可选，默认 0）
	ApplicationTime time.Time `json:"application_time" binding:"required"`
	Remark          string    `json:"remark"`
}

// Create 录入交易，自动计算 T 日/净值/预计确认日/预计份额或金额。
func (s *Service) Create(ctx context.Context, in CreateInput) (*model.Transaction, error) {
	if in.Direction != model.DirectionBuy && in.Direction != model.DirectionSell {
		return nil, fmt.Errorf("无效交易方向")
	}
	var fund model.Fund
	if err := s.db.WithContext(ctx).First(&fund, in.FundID).Error; err != nil {
		return nil, ErrFundNotFound
	}
	if fund.Status != model.FundStatusActive {
		return nil, fmt.Errorf("基金已归档")
	}

	tradeDate := s.cal.DetermineTradeDate(in.ApplicationTime)
	expectedConfirm, err := s.cal.ExpectedConfirmDate(tradeDate)
	if err != nil {
		return nil, err
	}

	fee, err := parseFee(in.FeeAmount)
	if err != nil {
		return nil, err
	}

	tx := &model.Transaction{
		FundID:              in.FundID,
		Direction:           in.Direction,
		ApplicationTime:     in.ApplicationTime,
		TradeDate:           tradeDate,
		NavDate:             tradeDate,
		ExpectedConfirmDate: expectedConfirm,
		FeeAmount:           fee.String(),
		Remark:              in.Remark,
		Status:              model.TxStatusPending,
		DataAccuracy:        model.AccuracyPending,
	}

	// 取 T 日正式净值
	nav, ok, err := s.hold.OfficialNavAt(ctx, in.FundID, tradeDate)
	if err != nil {
		return nil, err
	}
	if ok {
		tx.ConfirmedNav = nav.String()
	}

	if in.Direction == model.DirectionBuy {
		amount, err := decimal.NewFromString(in.Amount)
		if err != nil || !amount.IsPositive() {
			return nil, fmt.Errorf("买入金额必须为正数")
		}
		if !fee.IsZero() && fee.GreaterThanOrEqual(amount) {
			return nil, fmt.Errorf("申购费不能大于等于买入金额")
		}
		tx.ApplicationAmount = amount.String()
		if ok {
			// 确认份额 =（申购金额 - 申购费）/ T日单位净值
			shares := amount.Sub(fee).Div(nav)
			tx.EstimatedShares = shares.String()
			tx.ConfirmedShares = shares.String()
			tx.Status = model.TxStatusProcessing
			tx.DataAccuracy = model.AccuracyEstimated
		}
	} else {
		shares, err := decimal.NewFromString(in.Shares)
		if err != nil || !shares.IsPositive() {
			return nil, fmt.Errorf("卖出份额必须为正数")
		}
		// 校验该 T 日可用份额（只含当日已生效份额，含未确认卖出占用检查）
		avail, err := s.hold.AvailableSharesAt(ctx, in.FundID, tradeDate)
		if err != nil {
			return nil, err
		}
		if shares.GreaterThan(avail) {
			return nil, fmt.Errorf("%w：T日 %s 可用 %s，卖出 %s", ErrInsufficient, tradeDate, avail, shares)
		}
		tx.RedemptionShares = shares.String()
		tx.ConfirmedShares = shares.String()
		if ok {
			// 预计赎回金额 = 卖出份额 × T日单位净值 - 赎回费
			gross := shares.Mul(nav)
			if fee.GreaterThanOrEqual(gross) {
				return nil, fmt.Errorf("赎回费不能大于等于赎回总额")
			}
			tx.ConfirmedAmount = gross.Sub(fee).String()
			tx.Status = model.TxStatusProcessing
			tx.DataAccuracy = model.AccuracyEstimated
		}
	}

	if err := s.db.WithContext(ctx).Create(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

// ListFilter 交易查询过滤条件。
type ListFilter struct {
	FundID    uint
	Direction string
	Status    string
	FromDate  string
	ToDate    string
}

// List 查询交易记录。
func (s *Service) List(ctx context.Context, f ListFilter) ([]model.Transaction, error) {
	var txs []model.Transaction
	q := s.db.WithContext(ctx).Where("deleted_at IS NULL").Order("trade_date DESC, id DESC")
	if f.FundID != 0 {
		q = q.Where("fund_id = ?", f.FundID)
	}
	if f.Direction != "" {
		q = q.Where("direction = ?", f.Direction)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.FromDate != "" {
		q = q.Where("trade_date >= ?", f.FromDate)
	}
	if f.ToDate != "" {
		q = q.Where("trade_date <= ?", f.ToDate)
	}
	if err := q.Find(&txs).Error; err != nil {
		return nil, err
	}
	return txs, nil
}

// Get 按 ID 查询。
func (s *Service) Get(ctx context.Context, id uint) (*model.Transaction, error) {
	var tx model.Transaction
	if err := s.db.WithContext(ctx).Where("deleted_at IS NULL").First(&tx, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &tx, nil
}

// UpdateInput 交易编辑。已确认交易同样可修改，修改后持仓/收益/图表按新数据重算。
type UpdateInput struct {
	Amount            *string    `json:"amount"`
	Shares            *string    `json:"shares"`
	FeeAmount         *string    `json:"fee_amount"`
	ApplicationTime   *time.Time `json:"application_time"`
	Remark            *string    `json:"remark"`
	ConfirmedShares   *string    `json:"confirmed_shares"`    // 已确认买入：手动指定的确认份额
	ConfirmedAmount   *string    `json:"confirmed_amount"`    // 已确认卖出：手动指定的赎回金额
	ActualConfirmDate *string    `json:"actual_confirm_date"` // 已确认交易：实际确认日期
}

// Update 编辑交易。已确认交易保持确认状态并允许修改确认数据；关键字段修改后重新计算 T 日与估算/确认值。
func (s *Service) Update(ctx context.Context, id uint, in UpdateInput) (*model.Transaction, error) {
	tx, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if tx.Status == model.TxStatusCancelled {
		return nil, fmt.Errorf("已撤销交易不可编辑")
	}

	oldTradeDate := tx.TradeDate
	oldRedemptionShares := tx.RedemptionShares

	if in.ApplicationTime != nil {
		tx.ApplicationTime = *in.ApplicationTime
	}
	if in.FeeAmount != nil {
		fee, err := parseFee(*in.FeeAmount)
		if err != nil {
			return nil, err
		}
		tx.FeeAmount = fee.String()
	}
	if tx.Direction == model.DirectionBuy {
		if in.Amount != nil {
			amount, err := decimal.NewFromString(*in.Amount)
			if err != nil || !amount.IsPositive() {
				return nil, fmt.Errorf("买入金额必须为正数")
			}
			tx.ApplicationAmount = amount.String()
		}
		if decStr(tx.FeeAmount).GreaterThanOrEqual(decStr(tx.ApplicationAmount)) {
			return nil, fmt.Errorf("申购费不能大于等于买入金额")
		}
	}
	if tx.Direction == model.DirectionSell && in.Shares != nil {
		shares, err := decimal.NewFromString(*in.Shares)
		if err != nil || !shares.IsPositive() {
			return nil, fmt.Errorf("卖出份额必须为正数")
		}
		tx.RedemptionShares = shares.String()
		tx.ConfirmedShares = shares.String()
	}

	// 重新计算 T 日
	newTradeDate := s.cal.DetermineTradeDate(tx.ApplicationTime)
	newExpectedConfirm, err := s.cal.ExpectedConfirmDate(newTradeDate)
	if err != nil {
		return nil, err
	}
	if tx.Direction == model.DirectionSell {
		avail, err := s.hold.AvailableSharesAt(ctx, tx.FundID, newTradeDate)
		if err != nil {
			return nil, err
		}
		// 排除自身占用（原交易日期 <= 新 T 日时可用份额中已包含自身卖出/占用）
		if oldRedemptionShares != "" && oldTradeDate <= newTradeDate {
			avail = avail.Add(decStr(oldRedemptionShares))
		}
		if decStr(tx.RedemptionShares).GreaterThan(avail) {
			return nil, fmt.Errorf("%w：T日 %s 可用 %s，卖出 %s", ErrInsufficient, newTradeDate, avail, tx.RedemptionShares)
		}
	}

	tx.TradeDate = newTradeDate
	tx.NavDate = newTradeDate
	tx.ExpectedConfirmDate = newExpectedConfirm

	nav, ok, err := s.hold.OfficialNavAt(ctx, tx.FundID, tx.TradeDate)
	if err != nil {
		return nil, err
	}
	keyFieldsChanged := in.Amount != nil || in.Shares != nil || in.FeeAmount != nil || in.ApplicationTime != nil

	if tx.Status == model.TxStatusConfirmed {
		// 已确认交易：保持确认状态，可修改确认数据
		if ok {
			tx.ConfirmedNav = nav.String()
		}
		if in.ActualConfirmDate != nil && *in.ActualConfirmDate != "" {
			if _, err := time.ParseInLocation("2006-01-02", *in.ActualConfirmDate, time.UTC); err != nil {
				return nil, fmt.Errorf("actual_confirm_date 格式应为 YYYY-MM-DD")
			}
			tx.ActualConfirmDate = *in.ActualConfirmDate
			tx.IncomeStartDate = *in.ActualConfirmDate
		}
		if tx.Direction == model.DirectionBuy {
			switch {
			case in.ConfirmedShares != nil && *in.ConfirmedShares != "":
				cs, err := decimal.NewFromString(*in.ConfirmedShares)
				if err != nil || !cs.IsPositive() {
					return nil, fmt.Errorf("确认份额必须为正数")
				}
				tx.ConfirmedShares = cs.String()
			case ok && keyFieldsChanged:
				// 金额/费用/T日变化且 T 日净值可用：按 T 日净值重算确认份额
				shares := decStr(tx.ApplicationAmount).Sub(decStr(tx.FeeAmount)).Div(nav)
				tx.ConfirmedShares = shares.String()
				tx.EstimatedShares = shares.String()
			}
		} else {
			tx.ConfirmedShares = tx.RedemptionShares
			switch {
			case in.ConfirmedAmount != nil && *in.ConfirmedAmount != "":
				ca, err := decimal.NewFromString(*in.ConfirmedAmount)
				if err != nil || ca.IsNegative() {
					return nil, fmt.Errorf("确认金额格式错误")
				}
				tx.ConfirmedAmount = ca.String()
			case ok && keyFieldsChanged:
				gross := decStr(tx.RedemptionShares).Mul(nav)
				if decStr(tx.FeeAmount).GreaterThanOrEqual(gross) {
					return nil, fmt.Errorf("赎回费不能大于等于赎回总额")
				}
				tx.ConfirmedAmount = gross.Sub(decStr(tx.FeeAmount)).String()
			}
		}
	} else {
		// 未确认交易：重新计算估算数据
		tx.ConfirmedNav = ""
		tx.EstimatedShares = ""
		tx.ConfirmedAmount = ""
		tx.Status = model.TxStatusPending
		tx.DataAccuracy = model.AccuracyPending
		if ok {
			tx.ConfirmedNav = nav.String()
			fee := decStr(tx.FeeAmount)
			if tx.Direction == model.DirectionBuy {
				shares := decStr(tx.ApplicationAmount).Sub(fee).Div(nav)
				tx.EstimatedShares = shares.String()
				tx.ConfirmedShares = shares.String()
			} else {
				gross := decStr(tx.RedemptionShares).Mul(nav)
				if fee.GreaterThanOrEqual(gross) {
					return nil, fmt.Errorf("赎回费不能大于等于赎回总额")
				}
				tx.ConfirmedAmount = gross.Sub(fee).String()
			}
			tx.Status = model.TxStatusProcessing
			tx.DataAccuracy = model.AccuracyEstimated
		}
	}
	if in.Remark != nil {
		tx.Remark = *in.Remark
	}

	if err := s.db.WithContext(ctx).Save(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

func decStr(s string) decimal.Decimal {
	d, _ := decimal.NewFromString(s)
	return d
}

// Cancel 撤销交易（保留记录用于审计，状态置为 cancelled，不参与持仓计算）。
func (s *Service) Cancel(ctx context.Context, id uint) error {
	return s.db.WithContext(ctx).Model(&model.Transaction{}).
		Where("id = ?", id).Update("status", model.TxStatusCancelled).Error
}

// Delete 删除交易（已确认交易不允许物理删除，应先撤销）。
func (s *Service) Delete(ctx context.Context, id uint) error {
	tx, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if tx.Status == model.TxStatusConfirmed {
		return fmt.Errorf("已确认交易不可删除，请使用撤销")
	}
	return s.db.WithContext(ctx).Delete(tx).Error
}

// ConfirmInput 实际确认数据（用户从基金公司确认结果录入，优先于系统推算）。
type ConfirmInput struct {
	ActualConfirmDate string `json:"actual_confirm_date" binding:"required"`
	ConfirmedShares   string `json:"confirmed_shares"`
	ConfirmedAmount   string `json:"confirmed_amount"`
}

// Confirm 录入实际确认数据：覆盖估算值，状态置为 confirmed。
func (s *Service) Confirm(ctx context.Context, id uint, in ConfirmInput) (*model.Transaction, error) {
	tx, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if tx.Status == model.TxStatusCancelled {
		return nil, fmt.Errorf("已撤销交易不可确认")
	}
	tx.ActualConfirmDate = in.ActualConfirmDate
	tx.IncomeStartDate = in.ActualConfirmDate
	if tx.Direction == model.DirectionBuy {
		if in.ConfirmedShares == "" {
			return nil, fmt.Errorf("买入确认必须提供确认份额")
		}
		if _, err := decimal.NewFromString(in.ConfirmedShares); err != nil {
			return nil, fmt.Errorf("确认份额格式错误")
		}
		tx.ConfirmedShares = in.ConfirmedShares
	} else {
		if in.ConfirmedAmount != "" {
			if _, err := decimal.NewFromString(in.ConfirmedAmount); err != nil {
				return nil, fmt.Errorf("确认金额格式错误")
			}
			tx.ConfirmedAmount = in.ConfirmedAmount
		}
		if tx.ConfirmedShares == "" {
			tx.ConfirmedShares = tx.RedemptionShares
		}
	}
	tx.Status = model.TxStatusConfirmed
	tx.DataAccuracy = model.AccuracyActual
	if err := s.db.WithContext(ctx).Save(tx).Error; err != nil {
		return nil, err
	}
	return tx, nil
}

// AutoConfirm 到达预计确认日的 processing 交易自动确认（数据准确性仍为估算）。
func (s *Service) AutoConfirm(ctx context.Context, today string) (int, error) {
	var txs []model.Transaction
	if err := s.db.WithContext(ctx).
		Where("deleted_at IS NULL AND status = ? AND expected_confirm_date != '' AND expected_confirm_date <= ?",
			model.TxStatusProcessing, today).
		Find(&txs).Error; err != nil {
		return 0, err
	}
	n := 0
	for i := range txs {
		tx := &txs[i]
		tx.Status = model.TxStatusConfirmed
		tx.IncomeStartDate = tx.ExpectedConfirmDate
		if tx.DataAccuracy == model.AccuracyPending {
			tx.DataAccuracy = model.AccuracyEstimated
		}
		if err := s.db.WithContext(ctx).Save(tx).Error; err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// FillMissingNav 净值同步后补齐 pending 交易的 T 日净值并转为 processing。
func (s *Service) FillMissingNav(ctx context.Context, fundID uint) (int, error) {
	var txs []model.Transaction
	if err := s.db.WithContext(ctx).
		Where("deleted_at IS NULL AND fund_id = ? AND status = ?", fundID, model.TxStatusPending).
		Find(&txs).Error; err != nil {
		return 0, err
	}
	n := 0
	for i := range txs {
		tx := &txs[i]
		nav, ok, err := s.hold.OfficialNavAt(ctx, tx.FundID, tx.TradeDate)
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		tx.ConfirmedNav = nav.String()
		fee := decStr(tx.FeeAmount)
		if tx.Direction == model.DirectionBuy {
			amount := decStr(tx.ApplicationAmount)
			shares := amount.Sub(fee).Div(nav)
			tx.EstimatedShares = shares.String()
			tx.ConfirmedShares = shares.String()
		} else {
			tx.ConfirmedAmount = decStr(tx.RedemptionShares).Mul(nav).Sub(fee).String()
			if tx.ConfirmedShares == "" {
				tx.ConfirmedShares = tx.RedemptionShares
			}
		}
		tx.Status = model.TxStatusProcessing
		tx.DataAccuracy = model.AccuracyEstimated
		if err := s.db.WithContext(ctx).Save(tx).Error; err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
