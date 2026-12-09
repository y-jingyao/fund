package holding

import (
	"context"
	"testing"

	"fundapp/internal/model"

	"gorm.io/gorm"
)

// setupTestDB 使用内存 SQLite 初始化服务测试环境。
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := openTestDB()
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	return gdb
}

// TestAvailableSharesAt 回归测试：卖出校验只能使用 T 日已生效的份额。
// 场景：T=12-07 买入，确认日 12-08（份额 12-08 生效）。
// 12-07 当日可用份额应为 0（不允许卖出尚未生效的份额）；12-08 可用 800。
func TestAvailableSharesAt(t *testing.T) {
	db := setupTestDB(t)
	svc := New(db)
	ctx := context.Background()

	fund := model.Fund{FundCode: "003096", FundName: "中欧医疗健康混合C", ShareClass: "C"}
	if err := db.Create(&fund).Error; err != nil {
		t.Fatal(err)
	}
	tx := model.Transaction{
		FundID: fund.ID, Direction: model.DirectionBuy,
		TradeDate: "2026-12-07", ExpectedConfirmDate: "2026-12-08",
		ActualConfirmDate: "2026-12-08", IncomeStartDate: "2026-12-08",
		ApplicationAmount: "1000", ConfirmedShares: "800",
		Status: model.TxStatusConfirmed, DataAccuracy: model.AccuracyActual,
	}
	if err := db.Create(&tx).Error; err != nil {
		t.Fatal(err)
	}

	// 12-07：买入份额尚未生效 => 可用 0
	avail, err := svc.AvailableSharesAt(ctx, fund.ID, "2026-12-07")
	if err != nil {
		t.Fatal(err)
	}
	if !avail.IsZero() {
		t.Fatalf("12-07 available = %s, want 0", avail)
	}

	// 12-08：份额生效 => 可用 800
	avail, err = svc.AvailableSharesAt(ctx, fund.ID, "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	if avail.String() != "800" {
		t.Fatalf("12-08 available = %s, want 800", avail)
	}

	// 不限日期 => 800
	avail, err = svc.AvailableSharesAt(ctx, fund.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if avail.String() != "800" {
		t.Fatalf("current available = %s, want 800", avail)
	}
}

// TestBuyEventEffectiveAtTradeDate 回归测试：买入确认后份额市值自 T 日（交易日）起计入，
// 可持有日期（分红/可卖出校验）仍为确认日。
func TestBuyEventEffectiveAtTradeDate(t *testing.T) {
	db := setupTestDB(t)
	svc := New(db)
	ctx := context.Background()

	fund := model.Fund{FundCode: "003096", FundName: "中欧医疗健康混合C", ShareClass: "C"}
	if err := db.Create(&fund).Error; err != nil {
		t.Fatal(err)
	}
	tx := model.Transaction{
		FundID: fund.ID, Direction: model.DirectionBuy,
		TradeDate: "2026-12-07", ExpectedConfirmDate: "2026-12-08",
		ActualConfirmDate: "2026-12-08", IncomeStartDate: "2026-12-08",
		ApplicationAmount: "1000", ConfirmedShares: "800",
		Status: model.TxStatusConfirmed, DataAccuracy: model.AccuracyActual,
	}
	if err := db.Create(&tx).Error; err != nil {
		t.Fatal(err)
	}

	events, err := svc.BuildEvents(ctx, fund.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events len %d", len(events))
	}
	if events[0].Date != "2026-12-07" {
		t.Fatalf("event date = %s, want trade date 2026-12-07", events[0].Date)
	}
	if events[0].HoldDate != "2026-12-08" {
		t.Fatalf("event hold date = %s, want confirm date 2026-12-08", events[0].HoldDate)
	}
}

// TestSellCostAfterConfirm 回归测试：买入确认后同日卖出，成本按移动加权平均正确分摊。
func TestSellCostAfterConfirm(t *testing.T) {
	db := setupTestDB(t)
	svc := New(db)
	ctx := context.Background()

	fund := model.Fund{FundCode: "003096", FundName: "中欧医疗健康混合C", ShareClass: "C"}
	if err := db.Create(&fund).Error; err != nil {
		t.Fatal(err)
	}
	// 买入 1000 元 @1.25 => 800 份，12-08 确认生效
	buy := model.Transaction{
		FundID: fund.ID, Direction: model.DirectionBuy,
		TradeDate: "2026-12-07", IncomeStartDate: "2026-12-08",
		ApplicationAmount: "1000", ConfirmedShares: "800",
		Status: model.TxStatusConfirmed, DataAccuracy: model.AccuracyActual,
	}
	// 12-08 卖出 400 份 @1.50 => 金额 600
	sell := model.Transaction{
		FundID: fund.ID, Direction: model.DirectionSell,
		TradeDate: "2026-12-08", ConfirmedShares: "400", ConfirmedAmount: "600",
		RedemptionShares: "400",
		Status: model.TxStatusConfirmed, DataAccuracy: model.AccuracyActual,
	}
	if err := db.Create(&buy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&sell).Error; err != nil {
		t.Fatal(err)
	}

	p, err := svc.Position(ctx, fund.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 卖出成本 = 400 × 1.25 = 500，已实现收益 = 600 - 500 = 100
	if p.Shares.String() != "400" {
		t.Fatalf("shares = %s, want 400", p.Shares)
	}
	if p.CostAmount.String() != "500" {
		t.Fatalf("cost = %s, want 500", p.CostAmount)
	}
	if p.RealizedIncome.String() != "100" {
		t.Fatalf("realized = %s, want 100", p.RealizedIncome)
	}
}
