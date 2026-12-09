// Package holding 实现持仓、成本与收益计算。
// 原则：移动加权平均成本法；买卖属于资金流不直接计收益；
// 已实现收益保留；未确认交易不计入持仓；全部使用 decimal 定点数。
package holding

import (
	"sort"

	"github.com/shopspring/decimal"
)

// 精度约定：份额保留 8 位小数（共享份额精度），金额保留 2 位展示但计算用完整精度。
var (
	// Zero 便捷常量
	Zero = decimal.Zero
)

// EventType 持仓事件类型。
type EventType string

const (
	EventOpen            EventType = "open"     // 初始持仓
	EventBuy             EventType = "buy"      // 已确认买入
	EventSell            EventType = "sell"     // 已确认卖出
	EventDividendCash    EventType = "div_cash" // 现金分红
	EventDividendReinvest EventType = "div_reinv" // 红利再投资
)

// Event 持仓时间线事件（按日期排序处理）。
type Event struct {
	Date     string          // 生效日期 YYYY-MM-DD
	Type     EventType
	Shares   decimal.Decimal // buy/open/sell/div_reinv 的份额变动（sell 为正值表示卖出量）
	Amount   decimal.Decimal // buy 的成本金额 / sell 的卖出金额 / 分红总额（每份分红×份额，由调用方算好后传 PerShare 或 Amount）
	PerShare decimal.Decimal // 分红事件：每份分红金额
}

// Position 当前持仓状态。
type Position struct {
	Shares         decimal.Decimal // 当前份额
	CostAmount     decimal.Decimal // 剩余持仓成本
	AvgCost        decimal.Decimal // 单位平均成本（Shares=0 时为 0）
	RealizedIncome decimal.Decimal // 已实现收益（卖出产生）
	DividendIncome decimal.Decimal // 分红收益（现金分红；红利再投资不计入避免重复）
}

// NewPosition 空持仓。
func NewPosition() *Position {
	return &Position{}
}

// Apply 处理单个事件。
func (p *Position) Apply(e Event) {
	switch e.Type {
	case EventOpen, EventBuy:
		p.Shares = p.Shares.Add(e.Shares)
		p.CostAmount = p.CostAmount.Add(e.Amount)
	case EventSell:
		// 卖出成本 = 卖出份额 × 卖出前单位平均成本
		cost := e.Shares.Mul(p.AvgCost)
		p.RealizedIncome = p.RealizedIncome.Add(e.Amount.Sub(cost))
		p.Shares = p.Shares.Sub(e.Shares)
		p.CostAmount = p.CostAmount.Sub(cost)
		// 精度兜底：份额为 0 时成本归零（避免长期累积的尾差）
		if p.Shares.IsZero() {
			p.CostAmount = decimal.Zero
		}
	case EventDividendCash:
		p.DividendIncome = p.DividendIncome.Add(e.Amount)
	case EventDividendReinvest:
		// 红利再投资：增加份额但不计入分红收益（价值通过份额体现，避免重复计算）。
		// 成本不变（成本已由原持仓承担）。
		p.Shares = p.Shares.Add(e.Shares)
	}
	if !p.Shares.IsZero() {
		p.AvgCost = p.CostAmount.Div(p.Shares)
	} else {
		p.AvgCost = decimal.Zero
	}
}

// ApplyAll 按日期排序处理事件列表。
func (p *Position) ApplyAll(events []Event) {
	sorted := make([]Event, len(events))
	copy(sorted, events)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })
	for _, e := range sorted {
		p.Apply(e)
	}
}

// SharesAt 计算指定日期收盘时的份额（含当日事件），用于分红份额确认。
func SharesAt(events []Event, date string) decimal.Decimal {
	sorted := make([]Event, len(events))
	copy(sorted, events)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })
	shares := decimal.Zero
	for _, e := range sorted {
		if e.Date > date {
			break
		}
		switch e.Type {
		case EventOpen, EventBuy, EventDividendReinvest:
			shares = shares.Add(e.Shares)
		case EventSell:
			shares = shares.Sub(e.Shares)
		}
	}
	return shares
}

// Summary 持仓收益汇总。
type Summary struct {
	Shares         decimal.Decimal
	CostAmount     decimal.Decimal
	AvgCost        decimal.Decimal
	RealizedIncome decimal.Decimal
	DividendIncome decimal.Decimal

	LatestNav      decimal.Decimal // 最新正式净值；零值表示缺失
	LatestNavDate  string          // 最新净值日期

	MarketValue    decimal.Decimal // 当前市值 = Shares × LatestNav
	HoldingIncome  decimal.Decimal // 持有收益 = MarketValue - CostAmount
	TotalIncome    decimal.Decimal // 累计收益 = Realized + Holding + DividendIncome

	// HoldingReturnRate 持仓收益率；成本为 0 时为 nil。
	HoldingReturnRate *decimal.Decimal
}

// ComputeSummary 由持仓状态与最新净值计算收益汇总。
// latestNav 为 nil 表示净值缺失：不伪造市值与收益，仅返回持仓状态。
func ComputeSummary(p *Position, latestNav *NavSnapshot) Summary {
	s := Summary{
		Shares:         p.Shares,
		CostAmount:     p.CostAmount,
		AvgCost:        p.AvgCost,
		RealizedIncome: p.RealizedIncome,
		DividendIncome: p.DividendIncome,
	}
	if latestNav != nil {
		s.LatestNav = latestNav.UnitNav
		s.LatestNavDate = latestNav.Date
		s.MarketValue = p.Shares.Mul(latestNav.UnitNav)
		s.HoldingIncome = s.MarketValue.Sub(p.CostAmount)
	}
	s.TotalIncome = p.RealizedIncome.Add(s.HoldingIncome).Add(p.DividendIncome)
	if !p.CostAmount.IsZero() {
		rate := s.HoldingIncome.Div(p.CostAmount).Mul(decimal.NewFromInt(100))
		s.HoldingReturnRate = &rate
	}
	return s
}

// NavSnapshot 某日净值快照。
type NavSnapshot struct {
	Date    string
	UnitNav decimal.Decimal
}

// DailyIncomePoint 单日收益数据点。
type DailyIncomePoint struct {
	Date     string
	Shares   decimal.Decimal // 当日收盘份额
	Nav      decimal.Decimal // 当日净值
	Value    decimal.Decimal // 当日市值
	Income   decimal.Decimal // 当日收益 = Shares×(当日净值-前一净值日净值)
	CumIncome decimal.Decimal // 截至当日累计未实现+已实现（不含分红）
}

// MoneyIncomeSeries 货币基金每日收益序列。
// 规则：当日收益 = 当日收盘份额 × 当日万份收益 / 10000；市值 = 份额 × 1。
// incomes 为 nav_type=money 的数据（DailyGrowth 存万份收益），按日期排序。
func MoneyIncomeSeries(events []Event, incomes []NavSnapshot) []DailyIncomePoint {
	if len(incomes) == 0 {
		return nil
	}
	sorted := make([]Event, len(events))
	copy(sorted, events)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	out := make([]DailyIncomePoint, 0, len(incomes))
	shares := decimal.Zero
	realized := decimal.Zero
	cum := decimal.Zero
	ei := 0
	for _, n := range incomes {
		for ei < len(sorted) && sorted[ei].Date <= n.Date {
			e := sorted[ei]
			switch e.Type {
			case EventOpen, EventBuy, EventDividendReinvest:
				shares = shares.Add(e.Shares)
			case EventSell:
				realized = realized.Add(e.Amount.Sub(e.Shares)) // 货币基金净值恒为 1，成本即份额
				shares = shares.Sub(e.Shares)
			}
			ei++
		}
		// n.UnitNav 字段在此处存万份收益（调用方转换）
		income := shares.Mul(n.UnitNav).Div(decimal.NewFromInt(10000))
		cum = cum.Add(income)
		out = append(out, DailyIncomePoint{
			Date: n.Date, Shares: shares,
			Nav: decimal.NewFromInt(1), Value: shares,
			Income: income, CumIncome: realized.Add(cum),
		})
	}
	return out
}

// TotalMoneyIncome 货币基金累计收益（万份收益口径）。
func TotalMoneyIncome(events []Event, incomes []NavSnapshot) decimal.Decimal {
	series := MoneyIncomeSeries(events, incomes)
	if len(series) == 0 {
		return decimal.Zero
	}
	// 最后一天的 Income 总和（CumIncome 含 realized，这里只取收益部分）
	total := decimal.Zero
	for _, p := range series {
		total = total.Add(p.Income)
	}
	return total
}

// DailyIncomeSeries 计算净值日序列的每日收益。
// navs 需按日期排序且均为正式净值；缺失日期由调用方控制序列范围。
// 规则：份额于买入确认日（income_start_date）生效，卖出于 trade_date 减少。
func DailyIncomeSeries(events []Event, navs []NavSnapshot) []DailyIncomePoint {
	if len(navs) == 0 {
		return nil
	}
	sorted := make([]Event, len(events))
	copy(sorted, events)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	out := make([]DailyIncomePoint, 0, len(navs))
	shares := decimal.Zero
	cost := decimal.Zero
	realized := decimal.Zero
	cum := decimal.Zero
	ei := 0
	var prevNav *decimal.Decimal
	for _, n := range navs {
		// 先处理当日（含）之前生效的事件
		for ei < len(sorted) && sorted[ei].Date <= n.Date {
			e := sorted[ei]
			switch e.Type {
			case EventOpen, EventBuy, EventDividendReinvest:
				shares = shares.Add(e.Shares)
				if e.Type != EventDividendReinvest {
					cost = cost.Add(e.Amount)
				}
			case EventSell:
				avg := decimal.Zero
				if !shares.IsZero() {
					avg = cost.Div(shares)
				}
				costOut := e.Shares.Mul(avg)
				realized = realized.Add(e.Amount.Sub(costOut))
				shares = shares.Sub(e.Shares)
				cost = cost.Sub(costOut)
				if shares.IsZero() {
					cost = decimal.Zero
				}
			}
			ei++
		}
		value := shares.Mul(n.UnitNav)
		var income decimal.Decimal
		if prevNav != nil {
			// 当日收益 = 当日收盘份额 × 净值变动
			income = shares.Mul(n.UnitNav.Sub(*prevNav))
		}
		cum = cum.Add(income)
		out = append(out, DailyIncomePoint{
			Date: n.Date, Shares: shares, Nav: n.UnitNav,
			Value: value, Income: income,
			CumIncome: realized.Add(cum),
		})
		prev := n.UnitNav
		prevNav = &prev
	}
	return out
}
