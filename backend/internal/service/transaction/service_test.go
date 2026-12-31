package transaction

import (
	"context"
	"testing"
	"time"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"
	"fundapp/internal/service/tradecal"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupTxTest(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := gdb.AutoMigrate(
		&model.Fund{}, &model.FundNav{}, &model.Transaction{}, &model.OpeningBalance{},
		&model.FundDividend{}, &model.AdminUser{}, &model.Session{}, &model.TradeDay{}, &model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	ctx := context.Background()
	// 交易日：2026-12-01 ~ 2026-12-31 的工作日
	for d := 1; d <= 31; d++ {
		dt := time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC)
		if dt.Weekday() == time.Saturday || dt.Weekday() == time.Sunday {
			continue
		}
		gdb.Create(&model.TradeDay{Date: dt.Format("2006-01-02")})
	}
	cal := tradecal.NewCalendar(loc, tradecal.NewGormStore(gdb), nil)
	if err := cal.Load(ctx); err != nil {
		t.Fatalf("load calendar: %v", err)
	}
	holdSvc := holding.New(gdb)
	return New(gdb, cal, holdSvc), gdb
}

// TestUpdateConfirmedTransaction 已确认交易可修改：保持确认状态，金额变更时按 T 日净值重算确认份额，
// 手动修改确认份额时以手动值为准，并验证持仓随之变化。
func TestUpdateConfirmedTransaction(t *testing.T) {
	svc, gdb := setupTxTest(t)
	ctx := context.Background()
	loc, _ := time.LoadLocation("Asia/Shanghai")

	fund := model.Fund{FundCode: "003096", FundName: "中欧医疗健康混合C", ShareClass: "C", Status: model.FundStatusActive}
	if err := gdb.Create(&fund).Error; err != nil {
		t.Fatal(err)
	}
	gdb.Create(&model.FundNav{FundID: fund.ID, NavDate: "2026-12-07", UnitNav: "1.25", NavType: model.NavTypeOfficial})
	gdb.Create(&model.FundNav{FundID: fund.ID, NavDate: "2026-12-08", UnitNav: "1.30", NavType: model.NavTypeOfficial})

	appTime := time.Date(2026, 12, 7, 14, 0, 0, 0, loc)
	tx, err := svc.Create(ctx, CreateInput{
		FundID: fund.ID, Direction: model.DirectionBuy,
		Amount: "1000", ApplicationTime: appTime,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if tx.TradeDate != "2026-12-07" || tx.ConfirmedShares != "800" {
		t.Fatalf("created tx trade=%s shares=%s", tx.TradeDate, tx.ConfirmedShares)
	}
	// 确认（实际确认数据）
	confirmed, err := svc.Confirm(ctx, tx.ID, ConfirmInput{ActualConfirmDate: "2026-12-08", ConfirmedShares: "800"})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Status != model.TxStatusConfirmed || confirmed.IncomeStartDate != "2026-12-08" {
		t.Fatalf("confirm result status=%s income_start=%s", confirmed.Status, confirmed.IncomeStartDate)
	}

	// 修改已确认交易的金额：确认份额按 T 日净值（1.25）重算为 1000
	amount := "1250"
	updated, err := svc.Update(ctx, tx.ID, UpdateInput{Amount: &amount})
	if err != nil {
		t.Fatalf("update amount: %v", err)
	}
	if updated.Status != model.TxStatusConfirmed {
		t.Fatalf("status = %s, want confirmed", updated.Status)
	}
	if updated.ConfirmedShares != "1000" {
		t.Fatalf("confirmed shares = %s, want 1000", updated.ConfirmedShares)
	}
	if updated.IncomeStartDate != "2026-12-08" {
		t.Fatalf("income start changed: %s", updated.IncomeStartDate)
	}
	// 持仓份额随之变化
	p, err := holding.New(gdb).Position(ctx, fund.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Shares.String() != "1000" {
		t.Fatalf("position shares = %s, want 1000", p.Shares)
	}

	// 手动修改确认份额：以手动值为准
	cs := "960"
	updated, err = svc.Update(ctx, tx.ID, UpdateInput{ConfirmedShares: &cs})
	if err != nil {
		t.Fatalf("update confirmed shares: %v", err)
	}
	if updated.ConfirmedShares != "960" {
		t.Fatalf("confirmed shares = %s, want 960", updated.ConfirmedShares)
	}

	// 修改申请时间到 12-08 当日：T 日与净值随之变化，确认状态保持
	newTime := time.Date(2026, 12, 8, 10, 0, 0, 0, loc)
	updated, err = svc.Update(ctx, tx.ID, UpdateInput{ApplicationTime: &newTime})
	if err != nil {
		t.Fatalf("update application time: %v", err)
	}
	if updated.TradeDate != "2026-12-08" || updated.ConfirmedNav != "1.3" {
		t.Fatalf("trade=%s nav=%s", updated.TradeDate, updated.ConfirmedNav)
	}
	if updated.Status != model.TxStatusConfirmed {
		t.Fatalf("status = %s, want confirmed", updated.Status)
	}
}
