package holding

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	dec, err := decimal.NewFromString(s)
	if err != nil {
		panic(err)
	}
	return dec
}

func assertEq(t *testing.T, got decimal.Decimal, want string, msg string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Fatalf("%s: got %s, want %s", msg, got.String(), want)
	}
}

// §16 买入：正常买入 + 份额计算（T日净值 1.25，1000 元 => 800 份）
func TestBuySharesCalculation(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	assertEq(t, p.Shares, "800", "shares")
	assertEq(t, p.CostAmount, "1000", "cost")
	assertEq(t, p.AvgCost, "1.25", "avg cost")
}

// §16 收益：单次买入收益（T=12-08 净值 1.25 买入 800 份，12-09 净值 1.26 => 12-09 收益 8 元）
// 份额于 T 日（12-08）计入市值，买入价即 T 日净值，T 日当日无收益，收益自下一净值日起算。
func TestSingleBuyIncome(t *testing.T) {
	events := []Event{
		{Date: "2026-12-08", Type: EventBuy, Shares: d("800"), Amount: d("1000")},
	}
	navs := []NavSnapshot{
		{Date: "2026-12-08", UnitNav: d("1.25")},
		{Date: "2026-12-09", UnitNav: d("1.26")},
	}
	series := DailyIncomeSeries(events, navs)
	if len(series) != 2 {
		t.Fatalf("series len %d", len(series))
	}
	// 12-08：份额当日生效，市值 = 800 × 1.25 = 1000（T 日即体现），当日收益 0
	assertEq(t, series[0].Value, "1000", "12-08 value")
	assertEq(t, series[0].Income, "0", "12-08 income")
	// 12-09：800 × (1.26-1.25) = 8
	assertEq(t, series[1].Income, "8", "12-09 income")
	assertEq(t, series[1].CumIncome, "8", "cum income")
	assertEq(t, series[1].Shares, "800", "12-09 shares")
}

// §16 收益：多次买入的移动加权平均成本
func TestMultipleBuysAvgCost(t *testing.T) {
	p := NewPosition()
	// 第一次：1000 元 @ 1.25 => 800 份
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	// 第二次：2000 元 @ 1.00 => 2000 份
	p.Apply(Event{Date: "2026-12-15", Type: EventBuy, Shares: d("2000"), Amount: d("2000")})
	// 总份额 2800，总成本 3000，均价 = 3000/2800 ≈ 1.071428...
	assertEq(t, p.Shares, "2800", "shares")
	assertEq(t, p.CostAmount, "3000", "cost")
	if got := p.AvgCost.Round(6); !got.Equal(d("1.071429")) {
		t.Fatalf("avg cost %s", got)
	}
}

// §16 卖出：部分卖出 + 已实现收益
func TestPartialSell(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	// 卖出 400 份 @ 净值 1.50 => 卖出金额 600
	// 卖出成本 = 400 × 1.25 = 500 => 已实现收益 100
	p.Apply(Event{Date: "2026-12-20", Type: EventSell, Shares: d("400"), Amount: d("600")})
	assertEq(t, p.Shares, "400", "shares")
	assertEq(t, p.CostAmount, "500", "cost")
	assertEq(t, p.RealizedIncome, "100", "realized")
	assertEq(t, p.AvgCost, "1.25", "avg cost unchanged")
}

// §16 卖出：全部卖出后已实现收益保留，成本归零，收益率除零安全
func TestFullSellRetainsRealized(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	p.Apply(Event{Date: "2026-12-20", Type: EventSell, Shares: d("800"), Amount: d("1200")})
	assertEq(t, p.Shares, "0", "shares")
	assertEq(t, p.CostAmount, "0", "cost")
	assertEq(t, p.RealizedIncome, "200", "realized")

	s := ComputeSummary(p, &NavSnapshot{Date: "2026-12-20", UnitNav: d("1.5")})
	if s.HoldingReturnRate != nil {
		t.Fatal("rate must be nil when cost is zero")
	}
	assertEq(t, s.TotalIncome, "200", "total income")
}

// §16 收益：多次买卖后的移动加权平均成本
func TestMovingWeightedAvgCost(t *testing.T) {
	p := NewPosition()
	// 买 1000 份 @1.00（成本 1000）
	p.Apply(Event{Date: "2026-01-05", Type: EventBuy, Shares: d("1000"), Amount: d("1000")})
	// 买 1000 份 @2.00（成本 2000）=> 均价 1.50
	p.Apply(Event{Date: "2026-01-10", Type: EventBuy, Shares: d("1000"), Amount: d("2000")})
	assertEq(t, p.AvgCost, "1.5", "avg cost")
	// 卖 1000 份 @3.00（金额 3000）=> 成本减少 1500，已实现 1500
	p.Apply(Event{Date: "2026-02-01", Type: EventSell, Shares: d("1000"), Amount: d("3000")})
	assertEq(t, p.RealizedIncome, "1500", "realized")
	assertEq(t, p.Shares, "1000", "shares")
	assertEq(t, p.CostAmount, "1500", "cost")
	assertEq(t, p.AvgCost, "1.5", "avg cost")
	// 再买 1000 份 @1.00（成本 1000）=> 均价 = 2500/2000 = 1.25
	p.Apply(Event{Date: "2026-03-01", Type: EventBuy, Shares: d("1000"), Amount: d("1000")})
	assertEq(t, p.AvgCost, "1.25", "avg cost after rebuy")
}

// §16 收益：现金分红单独计收益
func TestCashDividend(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	// 每份分红 0.1，持有 800 份 => 80 元分红收益
	p.Apply(Event{Date: "2026-12-15", Type: EventDividendCash, Amount: d("80"), PerShare: d("0.1")})
	assertEq(t, p.DividendIncome, "80", "dividend income")
	assertEq(t, p.Shares, "800", "shares unchanged")
	assertEq(t, p.CostAmount, "1000", "cost unchanged")
}

// §16 收益：红利再投资增加份额且不重复计入收益
func TestReinvestDividendNoDoubleCount(t *testing.T) {
	events := []Event{
		{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")},
		// 分红 80 元按除权日净值 1.0 再投资 => 增加 80 份
		{Date: "2026-12-15", Type: EventDividendReinvest, Shares: d("80"), Amount: d("80")},
	}
	p := NewPosition()
	p.ApplyAll(events)
	assertEq(t, p.Shares, "880", "shares")
	assertEq(t, p.CostAmount, "1000", "cost unchanged")
	assertEq(t, p.DividendIncome, "0", "no dividend income for reinvest")

	// 市值 880（净值 1.0）=> 持有收益 = 880 - 1000 = -120；总收益不含分红重复
	s := ComputeSummary(p, &NavSnapshot{Date: "2026-12-16", UnitNav: d("1.0")})
	assertEq(t, s.MarketValue, "880", "market value")
	assertEq(t, s.HoldingIncome, "-120", "holding income")
	assertEq(t, s.TotalIncome, "-120", "total income no double count")
}

// §16 收益：净值缺失时不伪造市值与收益
func TestMissingNav(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")})
	s := ComputeSummary(p, nil)
	assertEq(t, s.MarketValue, "0", "no fake market value")
	assertEq(t, s.HoldingIncome, "0", "no fake holding income")
	assertEq(t, s.TotalIncome, "0", "total income without nav")
	if s.LatestNavDate != "" {
		t.Fatal("latest nav date should be empty")
	}
}

// §16 收益：初始持仓参与计算
func TestOpeningBalance(t *testing.T) {
	p := NewPosition()
	p.Apply(Event{Date: "2026-01-01", Type: EventOpen, Shares: d("500"), Amount: d("600")})
	assertEq(t, p.Shares, "500", "shares")
	assertEq(t, p.CostAmount, "600", "cost")
	assertEq(t, p.AvgCost, "1.2", "avg cost")
}

// SharesAt：分红权益登记日的份额确认（买入确认日生效，卖出 trade_date 减少）
func TestSharesAt(t *testing.T) {
	events := []Event{
		{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")},
		{Date: "2026-12-20", Type: EventSell, Shares: d("300"), Amount: d("375")},
		{Date: "2026-12-25", Type: EventBuy, Shares: d("100"), Amount: d("130")},
	}
	// 12-19：只有第一次买入生效 => 800
	assertEq(t, SharesAt(events, "2026-12-19"), "800", "shares at 12-19")
	// 12-20：卖出当日减少 => 500
	assertEq(t, SharesAt(events, "2026-12-20"), "500", "shares at 12-20")
	// 12-25 之后 => 600
	assertEq(t, SharesAt(events, "2026-12-26"), "600", "shares at 12-26")
}

// §16 收益：历史交易修改后重新计算（引擎无状态，传入新事件集即得新结果）
func TestRecomputeAfterHistoryEdit(t *testing.T) {
	original := []Event{
		{Date: "2026-12-09", Type: EventBuy, Shares: d("800"), Amount: d("1000")},
	}
	p := NewPosition()
	p.ApplyAll(original)
	assertEq(t, p.Shares, "800", "original shares")

	// 用户修改历史交易（金额 1000 => 2000，份额 800 => 1600），重新计算
	edited := []Event{
		{Date: "2026-12-09", Type: EventBuy, Shares: d("1600"), Amount: d("2000")},
	}
	p2 := NewPosition()
	p2.ApplyAll(edited)
	assertEq(t, p2.Shares, "1600", "recomputed shares")
	assertEq(t, p2.CostAmount, "2000", "recomputed cost")
}

// DailyIncomeSeries：先卖后买交错事件与累计收益
func TestDailyIncomeSeriesWithSell(t *testing.T) {
	events := []Event{
		{Date: "2026-01-05", Type: EventBuy, Shares: d("1000"), Amount: d("1000")},
		{Date: "2026-01-08", Type: EventSell, Shares: d("500"), Amount: d("600")}, // @1.2 卖出，已实现 100
	}
	navs := []NavSnapshot{
		{Date: "2026-01-05", UnitNav: d("1.0")},
		{Date: "2026-01-06", UnitNav: d("1.1")},
		{Date: "2026-01-07", UnitNav: d("1.2")},
		{Date: "2026-01-08", UnitNav: d("1.2")},
	}
	series := DailyIncomeSeries(events, navs)
	if len(series) != 4 {
		t.Fatalf("len %d", len(series))
	}
	// 01-06 收益 = 1000×0.1 = 100；累计 100
	assertEq(t, series[1].Income, "100", "01-06 income")
	// 01-07 收益 = 1000×0.1 = 100；累计 200
	assertEq(t, series[2].Income, "100", "01-07 income")
	// 01-08：份额 500（卖出后），净值不变收益 0；
	// 累计 = 未实现 100（500 份×(1.2-1.0)）+ 已实现 100（卖出 500 份赚 100）= 200，不重复计数
	assertEq(t, series[3].Shares, "500", "01-08 shares")
	assertEq(t, series[3].Income, "0", "01-08 income")
	assertEq(t, series[3].CumIncome, "200", "01-08 cum (realized included)")
}
