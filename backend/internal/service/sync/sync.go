// Package sync 数据同步服务：净值同步（幂等）、基金资料更新、
// 分红同步、交易日历同步、净值缺失检查、数据库备份。
package sync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fundapp/internal/config"
	"fundapp/internal/datasource/eastmoney"
	funddb "fundapp/internal/db"
	"fundapp/internal/model"
	"fundapp/internal/service/holding"
	"fundapp/internal/service/tradecal"
	"fundapp/internal/service/transaction"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Service struct {
	db    *gorm.DB
	em    *eastmoney.Client
	hold  *holding.Service
	txsvc *transaction.Service
	cal   *tradecal.Calendar
	cfg   config.Config
	loc   *time.Location
}

func New(db *gorm.DB, em *eastmoney.Client, hold *holding.Service, txsvc *transaction.Service,
	cal *tradecal.Calendar, cfg config.Config, loc *time.Location) *Service {
	return &Service{db: db, em: em, hold: hold, txsvc: txsvc, cal: cal, cfg: cfg, loc: loc}
}

func today(loc *time.Location) string {
	return time.Now().In(loc).Format("2006-01-02")
}

// SyncCalendar 同步交易日历并记录状态。
func (s *Service) SyncCalendar(ctx context.Context) error {
	n, err := s.cal.Sync(ctx)
	s.setStatus(ctx, "sync:calendar:last", err, fmt.Sprintf("交易日历同步完成：%d 个交易日", n))
	return err
}

// SyncFundNav 同步单只基金净值（增量，幂等，主备数据源冗余）。
// 只存储有需要的区间：自最早初始持仓/最早交易日起；无持仓无交易时只存最新净值。
func (s *Service) SyncFundNav(ctx context.Context, fundID uint) error {
	var fund model.Fund
	if err := s.db.WithContext(ctx).First(&fund, fundID).Error; err != nil {
		return err
	}
	earliest, err := s.earliestNeededDate(ctx, fundID)
	if err != nil {
		return err
	}
	if earliest == "" {
		// 无持仓无交易：只保留近期净值用于展示，不下载完整历史（§5.3 按需获取）
		earliest = shiftDateStr(today(s.loc), -30)
	}

	// 货币基金：同步万份收益/七日年化（unit_nav 恒为 1）
	if fund.IsMoneyFund() {
		return s.syncMoneyFundNav(ctx, fund, earliest)
	}

	navPoints, err := s.em.FetchNavHistory(ctx, fund.FundCode, earliest)
	if err != nil {
		s.setStatus(ctx, navKey(fundID), err, "")
		return err
	}

	count := 0
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, np := range navPoints {
			nav := model.FundNav{
				FundID:         fundID,
				NavDate:        np.Date,
				UnitNav:        np.UnitNav.String(),
				AccumulatedNav: np.AccNav.String(),
				DailyGrowth:    np.DailyGrowth.String(),
				NavType:        model.NavTypeOfficial,
			}
			// 幂等 upsert（唯一约束 fund_id+nav_date+nav_type）
			var existing model.FundNav
			err := tx.Where("fund_id = ? AND nav_date = ? AND nav_type = ?", fundID, np.Date, model.NavTypeOfficial).
				First(&existing).Error
			if err == nil {
				if existing.UnitNav != nav.UnitNav || existing.AccumulatedNav != nav.AccumulatedNav ||
					existing.DailyGrowth != nav.DailyGrowth {
					nav.ID = existing.ID
					if err := tx.Save(&nav).Error; err != nil {
						return err
					}
					count++
				}
				continue
			}
			if err := tx.Create(&nav).Error; err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		s.setStatus(ctx, navKey(fundID), err, "")
		return err
	}

	// 补齐 pending 交易的 T 日净值
	_, _ = s.txsvc.FillMissingNav(ctx, fundID)
	// 到达预计确认日的交易自动确认
	_, _ = s.txsvc.AutoConfirm(ctx, today(s.loc))
	s.setStatus(ctx, navKey(fundID), nil, fmt.Sprintf("净值同步完成：更新 %d 条", count))
	return nil
}

func navKey(fundID uint) string { return fmt.Sprintf("sync:nav:%d", fundID) }

// syncMoneyFundNav 货币基金专用同步：万份收益（daily_growth）与七日年化（accumulated_nav）。
func (s *Service) syncMoneyFundNav(ctx context.Context, fund model.Fund, earliest string) error {
	pz, err := s.em.FetchPingZhongData(ctx, fund.FundCode)
	if err != nil {
		s.setStatus(ctx, navKey(fund.ID), err, "")
		return err
	}
	sevenDays := map[string]decimal.Decimal{}
	for _, p := range pz.SevenDaysIncome {
		sevenDays[p.Date] = p.DailyGrowth
	}
	count := 0
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, np := range pz.MillionIncome {
			if np.Date < earliest {
				continue
			}
			nav := model.FundNav{
				FundID:         fund.ID,
				NavDate:        np.Date,
				UnitNav:        "1",
				AccumulatedNav: sevenDays[np.Date].String(),
				DailyGrowth:    np.DailyGrowth.String(),
				NavType:        model.NavTypeMoney,
			}
			var existing model.FundNav
			err := tx.Where("fund_id = ? AND nav_date = ? AND nav_type = ?", fund.ID, np.Date, model.NavTypeMoney).
				First(&existing).Error
			if err == nil {
				if existing.DailyGrowth != nav.DailyGrowth || existing.AccumulatedNav != nav.AccumulatedNav {
					nav.ID = existing.ID
					if err := tx.Save(&nav).Error; err != nil {
						return err
					}
					count++
				}
				continue
			}
			if err := tx.Create(&nav).Error; err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		s.setStatus(ctx, navKey(fund.ID), err, "")
		return err
	}
	_, _ = s.txsvc.FillMissingNav(ctx, fund.ID)
	// 到达预计确认日的交易自动确认
	_, _ = s.txsvc.AutoConfirm(ctx, today(s.loc))
	s.setStatus(ctx, navKey(fund.ID), nil, fmt.Sprintf("货币基金数据同步完成：更新 %d 条", count))
	return nil
}

func shiftDateStr(date string, n int) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// earliestNeededDate 计算净值存储起点：初始持仓基准日或最早非撤销交易日。
func (s *Service) earliestNeededDate(ctx context.Context, fundID uint) (string, error) {
	earliest := ""
	var ob model.OpeningBalance
	if err := s.db.WithContext(ctx).Where("fund_id = ?", fundID).
		Order("snapshot_date").First(&ob).Error; err == nil {
		earliest = ob.SnapshotDate
	}
	var tx model.Transaction
	err := s.db.WithContext(ctx).
		Where("fund_id = ? AND deleted_at IS NULL AND status != ?", fundID, model.TxStatusCancelled).
		Order("trade_date").First(&tx).Error
	if err == nil {
		if earliest == "" || tx.TradeDate < earliest {
			earliest = tx.TradeDate
		}
	}
	return earliest, nil
}

// fundLabel 日志中的基金标识：别名或名称（代码）。
func fundLabel(f model.Fund) string {
	name := f.FundName
	if f.UserAlias != "" {
		name = f.UserAlias
	}
	return fmt.Sprintf("%s(%s)", name, f.FundCode)
}

// latestNavDate 基金当前数据库中的最新净值日期，无数据返回空串。
func (s *Service) latestNavDate(ctx context.Context, fundID uint) string {
	var nav model.FundNav
	err := s.db.WithContext(ctx).Where("fund_id = ?", fundID).Order("nav_date DESC").First(&nav).Error
	if err != nil {
		return ""
	}
	return nav.NavDate
}

// SyncAllNavs 同步全部需要更新的基金净值。单只失败不影响其他基金。
// 日志明细：成功/失败数量，每只基金（成功或失败）同步到的净值日期。
func (s *Service) SyncAllNavs(ctx context.Context) {
	funds, err := s.fundsNeedingSync(ctx)
	if err != nil {
		s.setStatus(ctx, model.SyncKeyGlobalError, err, "")
		return
	}
	if len(funds) == 0 {
		s.setStatus(ctx, model.SyncKeyGlobalLast, nil, "净值同步完成：当前没有需要同步的基金（无持仓且无待确认交易）")
		return
	}
	var okParts, failParts []string
	for _, f := range funds {
		serr := s.SyncFundNav(ctx, f.ID)
		date := s.latestNavDate(ctx, f.ID)
		dateTxt := date
		if dateTxt == "" {
			dateTxt = "无净值"
		}
		if serr != nil {
			failParts = append(failParts, fmt.Sprintf("%s 同步至 %s（%v）", fundLabel(f), dateTxt, serr))
		} else {
			okParts = append(okParts, fmt.Sprintf("%s 至 %s", fundLabel(f), dateTxt))
		}
	}
	// 自动确认到期的 processing 交易
	confirmed, _ := s.txsvc.AutoConfirm(ctx, today(s.loc))
	msg := fmt.Sprintf("净值同步完成：成功 %d 只，失败 %d 只", len(okParts), len(failParts))
	if len(okParts) > 0 {
		msg += "。成功：" + strings.Join(okParts, "、")
	}
	if len(failParts) > 0 {
		msg += "。失败：" + strings.Join(failParts, "、")
		msg = "部分失败：" + msg
	}
	if confirmed > 0 {
		msg += fmt.Sprintf("。自动确认到期交易 %d 笔", confirmed)
	}
	s.setStatus(ctx, model.SyncKeyGlobalLast, nil, msg)
}

// fundsNeedingSync 筛选需要同步的基金：有持仓或有待确认交易 => 每日；其余 => 每周日（降低频率）。
func (s *Service) fundsNeedingSync(ctx context.Context) ([]model.Fund, error) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Where("status = ?", model.FundStatusActive).Find(&funds).Error; err != nil {
		return nil, err
	}
	out := make([]model.Fund, 0, len(funds))
	for _, f := range funds {
		p, err := s.hold.Position(ctx, f.ID)
		if err != nil {
			continue
		}
		hasPending := false
		var cnt int64
		s.db.WithContext(ctx).Model(&model.Transaction{}).
			Where("fund_id = ? AND deleted_at IS NULL AND status IN ?", f.ID,
				[]string{model.TxStatusPending, model.TxStatusProcessing}).Count(&cnt)
		hasPending = cnt > 0
		if p.Shares.IsPositive() || hasPending {
			out = append(out, f)
			continue
		}
		// 无持仓无待确认：周日低频同步
		if time.Now().In(s.loc).Weekday() == time.Sunday {
			out = append(out, f)
		}
	}
	return out, nil
}

// SyncDividends 同步单只基金分红记录（幂等）。
func (s *Service) SyncDividends(ctx context.Context, fundID uint) error {
	var fund model.Fund
	if err := s.db.WithContext(ctx).First(&fund, fundID).Error; err != nil {
		return err
	}
	divs, err := s.em.FetchDividends(ctx, fund.FundCode)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, d := range divs {
			rec := model.FundDividend{
				FundID:           fundID,
				RecordDate:       d.RecordDate,
				ExDate:           d.ExDate,
				PaymentDate:      d.PaymentDate,
				DividendPerShare: d.PerShare.String(),
				DividendMethod:   model.DividendCash,
			}
			var existing model.FundDividend
			err := tx.Where("fund_id = ? AND record_date = ?", fundID, d.RecordDate).First(&existing).Error
			if err == nil {
				if existing.ExDate != rec.ExDate || existing.DividendPerShare != rec.DividendPerShare ||
					existing.PaymentDate != rec.PaymentDate {
					rec.ID = existing.ID
					rec.DividendMethod = existing.DividendMethod
					if err := tx.Save(&rec).Error; err != nil {
						return err
					}
				}
				continue
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SyncAllDividends 同步全部基金分红。单只失败不影响其他基金。
func (s *Service) SyncAllDividends(ctx context.Context) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Find(&funds).Error; err != nil {
		return
	}
	var failParts []string
	okCount := 0
	for _, f := range funds {
		if err := s.SyncDividends(ctx, f.ID); err != nil {
			failParts = append(failParts, fmt.Sprintf("%s（%v）", fundLabel(f), err))
		} else {
			okCount++
		}
	}
	msg := fmt.Sprintf("分红同步完成：成功 %d 只，失败 %d 只", okCount, len(failParts))
	if len(failParts) > 0 {
		msg = "部分失败：" + msg + "。失败：" + strings.Join(failParts, "、")
	}
	s.setStatus(ctx, "sync:dividend:last", nil, msg)
}

// CheckMissingNavs 检查持仓/待确认交易所需净值缺失（仅记录状态，不伪造数据）。
// 日志明细：基准交易日、哪些基金净值未更新到基准日（最新到几号）、待确认交易 T 日净值缺失。
func (s *Service) CheckMissingNavs(ctx context.Context) {
	td := today(s.loc)
	baseDay := s.cal.TradingDayAtOrBefore(td)
	if baseDay == "" {
		baseDay = td
	}
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Where("status = ?", model.FundStatusActive).Find(&funds).Error; err != nil {
		return
	}
	// 1) 有持仓或有待确认交易的基金：最新净值是否已更新到基准交易日
	checked := 0
	var stale []string
	for _, f := range funds {
		var openTx int64
		s.db.WithContext(ctx).Model(&model.Transaction{}).
			Where("fund_id = ? AND deleted_at IS NULL AND status IN ?", f.ID,
				[]string{model.TxStatusPending, model.TxStatusProcessing}).Count(&openTx)
		hasHolding := false
		if p, err := s.hold.Position(ctx, f.ID); err == nil && p.Shares.IsPositive() {
			hasHolding = true
		}
		if !hasHolding && openTx == 0 {
			continue // 无持仓无待确认交易，不参与每日检查
		}
		checked++
		latest := s.latestNavDate(ctx, f.ID)
		if latest == "" {
			stale = append(stale, fmt.Sprintf("%s 无净值数据", fundLabel(f)))
		} else if latest < baseDay {
			stale = append(stale, fmt.Sprintf("%s 最新至 %s（缺 %s）", fundLabel(f), latest, baseDay))
		}
	}
	// 2) 待确认（pending）交易的 T 日净值缺失
	var txMissing []string
	for _, f := range funds {
		var txs []model.Transaction
		s.db.WithContext(ctx).Where("fund_id = ? AND deleted_at IS NULL AND status = ?", f.ID, model.TxStatusPending).
			Find(&txs)
		for _, tx := range txs {
			_, ok, _ := s.hold.OfficialNavAt(ctx, f.ID, tx.TradeDate)
			if !ok {
				txMissing = append(txMissing, fmt.Sprintf("%s T日 %s", fundLabel(f), tx.TradeDate))
			}
		}
	}
	msg := fmt.Sprintf("净值缺失检查（基准交易日 %s，检查 %d 只）：", baseDay, checked)
	if len(stale) == 0 {
		msg += "所有基金净值已更新至基准日"
	} else {
		msg += fmt.Sprintf("净值未更新 %d 只：%s", len(stale), strings.Join(stale, "、"))
	}
	if len(txMissing) > 0 {
		msg += "；待确认交易 T 日净值缺失：" + strings.Join(txMissing, "、")
	} else {
		msg += "；待确认交易 T 日净值无缺失"
	}
	s.setStatus(ctx, "sync:missing:last", nil, msg)
}

// RefreshProfiles 更新全部基金官方资料。单只失败不影响其他基金。
func (s *Service) RefreshProfiles(ctx context.Context) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Find(&funds).Error; err != nil {
		return
	}
	updated := 0
	var failParts []string
	for i := range funds {
		f := &funds[i]
		profile, err := s.em.FetchFundProfile(ctx, f.FundCode)
		if err != nil || profile == nil {
			if err != nil {
				failParts = append(failParts, fmt.Sprintf("%s（%v）", fundLabel(*f), err))
			} else {
				failParts = append(failParts, fmt.Sprintf("%s（无返回数据）", fundLabel(*f)))
			}
			continue
		}
		changed := false
		if profile.Company != "" && profile.Company != f.FundCompany {
			f.FundCompany = profile.Company
			changed = true
		}
		if profile.EstablishDate != "" && profile.EstablishDate != f.EstablishDate {
			f.EstablishDate = profile.EstablishDate
			changed = true
		}
		if profile.FundType != "" && profile.FundType != f.FundType {
			f.FundType = profile.FundType
			f.SpecialRule = eastmoney.IsSpecialRule(profile.FundType)
			changed = true
		}
		if profile.Benchmark != "" && profile.Benchmark != f.Benchmark {
			f.Benchmark = profile.Benchmark
			changed = true
		}
		if len(profile.Managers) > 0 {
			mgr := strings.Join(profile.Managers, "、")
			if mgr != f.FundManager {
				f.FundManager = mgr
				changed = true
			}
		}
		if changed {
			s.db.WithContext(ctx).Save(f)
			updated++
		}
	}
	msg := fmt.Sprintf("基金资料更新完成：共 %d 只，更新 %d 只，失败 %d 只", len(funds), updated, len(failParts))
	if len(failParts) > 0 {
		msg = "部分失败：" + msg + "。失败：" + strings.Join(failParts, "、")
	}
	s.setStatus(ctx, "sync:profile:last", nil, msg)
}

// Backup 数据库备份（VACUUM INTO 一致快照），保留最近 N 份。
func (s *Service) Backup(ctx context.Context) error {
	dir := filepath.Join(s.cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dest := filepath.Join(dir, fmt.Sprintf("fund-%s.db", time.Now().In(s.loc).Format("20060102-150405")))
	_ = os.Remove(dest) // VACUUM INTO 要求目标文件不存在
	if err := funddb.Backup(s.db, dest); err != nil {
		s.setStatus(ctx, "sync:backup:last", err, "")
		return err
	}
	// 清理旧备份
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) > s.cfg.BackupKeepNum {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sortStrings(names)
		for _, name := range names[:len(names)-s.cfg.BackupKeepNum] {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	s.setStatus(ctx, "sync:backup:last", nil, fmt.Sprintf("数据库备份完成：%s（保留最近 %d 份）", filepath.Base(dest), s.cfg.BackupKeepNum))
	return nil
}

func sortStrings(s []string) {
	for i := 0; i < len(s); i++ {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

// 同步状态日志最大长度（防止无限增长占用空间）
const maxStatusLen = 2000

// 同步日志历史保留条数
const maxSyncLogs = 300

// syncLogTask 将同步状态键映射为日志任务名；返回空串表示不记入日志历史（单只基金状态）。
func syncLogTask(key string) string {
	switch key {
	case model.SyncKeyGlobalLast, model.SyncKeyGlobalError:
		return "nav"
	case "sync:dividend:last":
		return "dividend"
	case "sync:missing:last":
		return "missing"
	case "sync:profile:last":
		return "profile"
	case "sync:calendar:last":
		return "calendar"
	case "sync:backup:last":
		return "backup"
	}
	return ""
}

// recordLog 追加一条同步日志（仅保留最近 maxSyncLogs 条）。
func (s *Service) recordLog(ctx context.Context, task string, failed bool, msg string) {
	if len(msg) > maxStatusLen {
		msg = msg[:maxStatusLen] + "…"
	}
	s.db.WithContext(ctx).Create(&model.SyncLog{Task: task, Message: msg, Failed: failed})
	s.db.WithContext(ctx).Exec(
		"DELETE FROM sync_logs WHERE id NOT IN (SELECT id FROM sync_logs ORDER BY id DESC LIMIT ?)", maxSyncLogs)
}

// SyncLogItem 同步日志条目（供同步页展示）。
type SyncLogItem struct {
	ID        uint      `json:"id"`
	Task      string    `json:"task"`
	Message   string    `json:"message"`
	Failed    bool      `json:"failed"`
	CreatedAt time.Time `json:"created_at"`
}

// Logs 返回最近同步日志（按时间倒序）。
func (s *Service) Logs(ctx context.Context, limit int) ([]SyncLogItem, error) {
	if limit <= 0 || limit > maxSyncLogs {
		limit = 100
	}
	var rows []model.SyncLog
	if err := s.db.WithContext(ctx).Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SyncLogItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, SyncLogItem{
			ID: r.ID, Task: r.Task, Message: r.Message, Failed: r.Failed, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// SyncLogQuery 同步日志查询条件。
type SyncLogQuery struct {
	Task   string // 空表示全部任务
	Failed *bool  // nil 表示全部状态
	Limit  int
	Offset int
}

// QueryLogs 按条件分页查询同步日志（按时间倒序），返回当页条目与总数。
func (s *Service) QueryLogs(ctx context.Context, q SyncLogQuery) ([]SyncLogItem, int64, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	build := func() *gorm.DB {
		t := s.db.WithContext(ctx).Model(&model.SyncLog{})
		if q.Task != "" {
			t = t.Where("task = ?", q.Task)
		}
		if q.Failed != nil {
			t = t.Where("failed = ?", *q.Failed)
		}
		return t
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.SyncLog
	if err := build().Order("id DESC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]SyncLogItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, SyncLogItem{
			ID: r.ID, Task: r.Task, Message: r.Message, Failed: r.Failed, CreatedAt: r.CreatedAt,
		})
	}
	return out, total, nil
}

// SyncFundNavByUser 手动同步单只基金净值并记录日志。
func (s *Service) SyncFundNavByUser(ctx context.Context, fundID uint) error {
	var fund model.Fund
	if err := s.db.WithContext(ctx).First(&fund, fundID).Error; err != nil {
		return err
	}
	err := s.SyncFundNav(ctx, fundID)
	dateTxt := s.latestNavDate(ctx, fundID)
	if dateTxt == "" {
		dateTxt = "无净值"
	}
	if err != nil {
		s.recordLog(ctx, "nav", true, fmt.Sprintf("单只基金净值同步：%s 失败（同步至 %s）：%v", fundLabel(fund), dateTxt, err))
	} else {
		s.recordLog(ctx, "nav", false, fmt.Sprintf("单只基金净值同步：%s 成功，同步至 %s", fundLabel(fund), dateTxt))
	}
	return err
}

func (s *Service) setStatus(ctx context.Context, key string, err error, detail string) {
	val := detail
	if err != nil {
		val = "失败：" + err.Error()
	}
	if len(val) > maxStatusLen {
		val = val[:maxStatusLen] + "…"
	}
	var st model.AppSetting
	errFind := s.db.WithContext(ctx).Where("setting_key = ?", key).First(&st).Error
	if errFind == nil {
		s.db.WithContext(ctx).Model(&st).Update("setting_value", val)
	} else {
		s.db.WithContext(ctx).Create(&model.AppSetting{SettingKey: key, SettingValue: val})
	}
	// 追加到日志历史
	if task := syncLogTask(key); task != "" {
		failed := err != nil || strings.HasPrefix(val, "失败") || strings.HasPrefix(val, "部分失败")
		s.recordLog(ctx, task, failed, val)
	}
}

// Status 返回同步状态汇总（供同步页面展示）。
func (s *Service) Status(ctx context.Context) ([]SyncStatusItem, error) {
	var settings []model.AppSetting
	if err := s.db.WithContext(ctx).Where("setting_key LIKE ?", "sync:%").Find(&settings).Error; err != nil {
		return nil, err
	}
	items := make([]SyncStatusItem, 0, len(settings))
	for _, st := range settings {
		items = append(items, SyncStatusItem{
			Key: st.SettingKey, Value: st.SettingValue, UpdatedAt: st.UpdatedAt,
		})
	}
	return items, nil
}

type SyncStatusItem struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}
