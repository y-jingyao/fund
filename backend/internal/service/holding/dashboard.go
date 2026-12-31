package holding

import (
	"context"
	"sort"
	"strconv"
	"time"

	"fundapp/internal/model"

	"github.com/shopspring/decimal"
)

// HoldingItem 持仓列表条目（含基金信息）。
type HoldingItem struct {
	FundID            uint    `json:"fund_id"`
	FundCode          string  `json:"fund_code"`
	FundName          string  `json:"fund_name"`
	UserAlias         string  `json:"user_alias"`
	ShareClass        string  `json:"share_class"`
	UserCategory      string  `json:"user_category"`
	IsMoneyFund       bool    `json:"is_money_fund"`
	Shares            string  `json:"shares"`
	AvgCost           string  `json:"avg_cost"`
	CostAmount        string  `json:"cost_amount"`
	LatestNav         string  `json:"latest_nav"`
	LatestNavDate     string  `json:"latest_nav_date"`
	LatestMoneyIncome string  `json:"latest_money_income"` // 货币基金：最新万份收益
	LatestSevenDays   string  `json:"latest_seven_days"`   // 货币基金：最新七日年化%
	MarketValue       string  `json:"market_value"`
	HoldingIncome     string  `json:"holding_income"`
	RealizedIncome    string  `json:"realized_income"`
	DividendIncome    string  `json:"dividend_income"`
	TotalIncome       string  `json:"total_income"`
	HoldingReturnRate *string `json:"holding_return_rate"`
	DataIncomplete    bool    `json:"data_incomplete"` // 净值缺失，收益数据不完整
}

// ListHoldings 全部基金持仓汇总（按用户分类可选过滤）。
// includeZero 为 false 时仅返回持仓 > 0 的基金（总览等使用）；
// 为 true 时同时返回持仓为 0 的基金（持仓页展示已清仓记录使用）。
func (s *Service) ListHoldings(ctx context.Context, category string, includeZero bool) ([]HoldingItem, error) {
	var funds []model.Fund
	q := s.db.WithContext(ctx).Order("fund_code")
	if category != "" {
		q = q.Where("user_category = ?", category)
	}
	if err := q.Find(&funds).Error; err != nil {
		return nil, err
	}
	items := make([]HoldingItem, 0, len(funds))
	for _, f := range funds {
		item, err := s.holdingItem(ctx, f)
		if err != nil {
			return nil, err
		}
		// 持仓为 0 的基金默认不展示（历史清仓基金仍在总收益中计入其已实现收益/分红）
		if !includeZero && decStr(item.Shares).IsZero() {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}

// HoldingForFund 单只基金持仓。
func (s *Service) HoldingForFund(ctx context.Context, fundID uint) (*HoldingItem, error) {
	var f model.Fund
	if err := s.db.WithContext(ctx).First(&f, fundID).Error; err != nil {
		return nil, err
	}
	item, err := s.holdingItem(ctx, f)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Service) holdingItem(ctx context.Context, f model.Fund) (HoldingItem, error) {
	p, err := s.Position(ctx, f.ID)
	if err != nil {
		return HoldingItem{}, err
	}
	nav, err := s.LatestNav(ctx, f.ID)
	if err != nil {
		return HoldingItem{}, err
	}
	sum := ComputeSummary(p, nav)
	isMoney := f.IsMoneyFund()
	moneyIncome := decimal.Zero
	if isMoney {
		// 货币基金：持有收益 = 累计万份收益收入
		mi, err := s.TotalMoneyIncome(ctx, f.ID)
		if err != nil {
			return HoldingItem{}, err
		}
		moneyIncome = mi
		sum.HoldingIncome = moneyIncome
		sum.TotalIncome = p.RealizedIncome.Add(moneyIncome).Add(p.DividendIncome)
		// 货币基金净值恒为 1，未结转的万份收益应计入市值，否则市值与收益口径不一致
		sum.MarketValue = sum.MarketValue.Add(moneyIncome)
		if !p.CostAmount.IsZero() {
			rate := moneyIncome.Div(p.CostAmount).Mul(decimal.NewFromInt(100))
			sum.HoldingReturnRate = &rate
		}
	}
	item := HoldingItem{
		FundID: f.ID, FundCode: f.FundCode, FundName: f.FundName,
		UserAlias: f.UserAlias, ShareClass: f.ShareClass, UserCategory: f.UserCategory,
		IsMoneyFund: isMoney,
		Shares:      p.Shares.String(), AvgCost: p.AvgCost.String(),
		CostAmount:     p.CostAmount.String(),
		RealizedIncome: p.RealizedIncome.String(),
		DividendIncome: p.DividendIncome.String(),
		MarketValue:    sum.MarketValue.String(),
		HoldingIncome:  sum.HoldingIncome.String(),
		TotalIncome:    sum.TotalIncome.String(),
		LatestNav:      sum.LatestNav.String(), LatestNavDate: sum.LatestNavDate,
		DataIncomplete: nav == nil,
	}
	if sum.HoldingReturnRate != nil {
		r := sum.HoldingReturnRate.String()
		item.HoldingReturnRate = &r
	}
	if isMoney {
		// 最新万份收益与七日年化
		var latest model.FundNav
		if err := s.db.WithContext(ctx).
			Where("fund_id = ? AND nav_type = ?", f.ID, model.NavTypeMoney).
			Order("nav_date DESC").First(&latest).Error; err == nil {
			item.LatestMoneyIncome = latest.DailyGrowth
			item.LatestSevenDays = latest.AccumulatedNav
		}
	}
	return item, nil
}

// DashboardSummary Dashboard 顶部汇总。
type DashboardSummary struct {
	TotalAssets     string  `json:"total_assets"`      // 总市值
	TotalIncome     string  `json:"total_income"`      // 累计收益（已实现+持有+分红）
	TodayIncome     string  `json:"today_income"`      // 最新净值日收益（基于正式净值）
	TotalReturnRate *string `json:"total_return_rate"` // 整体收益率（总收益/总成本），成本为 0 时 null
	InvestedCost    string  `json:"invested_cost"`     // 当前持仓成本总额
	RealizedIncome  string  `json:"realized_income"`
	DividendIncome  string  `json:"dividend_income"`
	LatestNavDate   string  `json:"latest_nav_date"` // 收益统计截止的净值日期
	DataIncomplete  bool    `json:"data_incomplete"`
}

// DashboardSummary 计算组合汇总。
func (s *Service) DashboardSummary(ctx context.Context) (DashboardSummary, error) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Find(&funds).Error; err != nil {
		return DashboardSummary{}, err
	}
	assets := decimal.Zero
	income := decimal.Zero
	cost := decimal.Zero
	realized := decimal.Zero
	dividend := decimal.Zero
	todayIncome := decimal.Zero
	latestDate := ""
	incomplete := false
	for _, f := range funds {
		p, err := s.Position(ctx, f.ID)
		if err != nil {
			return DashboardSummary{}, err
		}
		if p.Shares.IsZero() && p.RealizedIncome.IsZero() && p.DividendIncome.IsZero() {
			continue // 无持仓无收益记录，跳过
		}
		nav, err := s.LatestNav(ctx, f.ID)
		if err != nil {
			return DashboardSummary{}, err
		}
		sum := ComputeSummary(p, nav)
		if f.IsMoneyFund() {
			// 货币基金：持有收益 = 累计万份收益收入
			mi, err := s.TotalMoneyIncome(ctx, f.ID)
			if err != nil {
				return DashboardSummary{}, err
			}
			sum.HoldingIncome = mi
			sum.TotalIncome = p.RealizedIncome.Add(mi).Add(p.DividendIncome)
			// 货币基金净值恒为 1，未结转的万份收益应计入市值，否则总市值与累计收益不自洽
			sum.MarketValue = sum.MarketValue.Add(mi)
		}
		if nav == nil {
			if p.Shares.IsPositive() {
				incomplete = true
			}
		} else {
			assets = assets.Add(sum.MarketValue)
			if nav.Date > latestDate {
				latestDate = nav.Date
			}
			if f.IsMoneyFund() {
				// 货币基金：最新万份收益日收益
				series, err := s.MoneyIncomeSeries(ctx, f.ID, shiftDate(nav.Date, -30))
				if err != nil {
					return DashboardSummary{}, err
				}
				if len(series) > 0 {
					todayIncome = todayIncome.Add(series[len(series)-1].Income)
				}
			} else {
				// 最新净值日收益：用最近两个净值日计算
				events, err := s.BuildEvents(ctx, f.ID)
				if err != nil {
					return DashboardSummary{}, err
				}
				navs, err := s.NavSeries(ctx, f.ID, shiftDate(nav.Date, -30))
				if err != nil {
					return DashboardSummary{}, err
				}
				if len(navs) >= 2 {
					series := DailyIncomeSeries(events, navs)
					if len(series) > 0 {
						todayIncome = todayIncome.Add(series[len(series)-1].Income)
					}
				}
			}
		}
		income = income.Add(sum.TotalIncome)
		cost = cost.Add(p.CostAmount)
		realized = realized.Add(p.RealizedIncome)
		dividend = dividend.Add(p.DividendIncome)
	}
	out := DashboardSummary{
		TotalAssets: assets.String(), TotalIncome: income.String(),
		TodayIncome: todayIncome.String(), InvestedCost: cost.String(),
		RealizedIncome: realized.String(), DividendIncome: dividend.String(),
		LatestNavDate: latestDate, DataIncomplete: incomplete,
	}
	if !cost.IsZero() {
		holdingIncome := assets.Sub(cost)
		rate := holdingIncome.Div(cost).Mul(decimal.NewFromInt(100))
		r := rate.String()
		out.TotalReturnRate = &r
	}
	return out, nil
}

func shiftDate(date string, n int) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// TrendPoint 资产/收益趋势数据点。
type TrendPoint struct {
	Date       string `json:"date"`
	TotalValue string `json:"total_value"` // 组合总市值
	Income     string `json:"income"`      // 当日收益
	CumIncome  string `json:"cum_income"`  // 累计收益（不含分红）
}

// DashboardTrends 组合趋势：汇总各基金每日市值与收益。
// 某只基金在某一日缺少净值数据时，沿用其上一个有效净值日的市值（前值结转），
// 当日收益记 0；避免该基金在净值未同步日被整只丢弃导致总市值断崖下跌。
func (s *Service) DashboardTrends(ctx context.Context, days int) ([]TrendPoint, error) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Find(&funds).Error; err != nil {
		return nil, err
	}
	// 先取各基金序列，并汇总出组合日期轴（各基金净值日期的并集）
	seriesByFund := make([][]DailyIncomePoint, 0, len(funds))
	dateSet := map[string]struct{}{}
	for _, f := range funds {
		series, err := s.fundDailySeries(ctx, f)
		if err != nil {
			return nil, err
		}
		if len(series) == 0 {
			continue
		}
		seriesByFund = append(seriesByFund, series)
		for _, pt := range series {
			dateSet[pt.Date] = struct{}{}
		}
	}
	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	// 每只基金在日期轴上的游标，以及其最近一个有效数据点
	cursor := make([]int, len(seriesByFund))
	lastPt := make([]DailyIncomePoint, len(seriesByFund))
	hasLast := make([]bool, len(seriesByFund))

	out := make([]TrendPoint, 0, len(dates))
	for _, d := range dates {
		value := decimal.Zero
		income := decimal.Zero
		cum := decimal.Zero
		for i, series := range seriesByFund {
			for cursor[i] < len(series) && series[cursor[i]].Date <= d {
				lastPt[i] = series[cursor[i]]
				hasLast[i] = true
				cursor[i]++
			}
			if !hasLast[i] {
				continue // 该基金当日尚无持仓数据
			}
			value = value.Add(lastPt[i].Value)
			cum = cum.Add(lastPt[i].CumIncome)
			if lastPt[i].Date == d {
				income = income.Add(lastPt[i].Income) // 仅当日确有净值时计当日收益
			}
		}
		out = append(out, TrendPoint{
			Date: d, TotalValue: value.String(),
			Income: income.String(), CumIncome: cum.String(),
		})
	}
	if days > 0 && len(out) > days {
		out = out[len(out)-days:]
	}
	return out, nil
}

func mustDec(s string) decimal.Decimal {
	d, _ := decimal.NewFromString(s)
	return d
}

// fundDailySeries 单只基金的每日收益序列（货币基金按万份收益口径）。
func (s *Service) fundDailySeries(ctx context.Context, f model.Fund) ([]DailyIncomePoint, error) {
	events, err := s.BuildEvents(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		return nil, nil
	}
	if f.IsMoneyFund() {
		return s.MoneyIncomeSeries(ctx, f.ID, "")
	}
	navs, err := s.NavSeries(ctx, f.ID, "")
	if err != nil {
		return nil, err
	}
	if len(navs) == 0 {
		return nil, nil
	}
	return DailyIncomeSeries(events, navs), nil
}

// CategoryTrendValue 单个分组某日趋势数值。
type CategoryTrendValue struct {
	Value     string `json:"value"`      // 当日市值
	Income    string `json:"income"`     // 当日收益
	CumIncome string `json:"cum_income"` // 截至当日累计收益
}

// CategoryTrends 分组趋势：按用户分类汇总的每日市值/收益序列。
type CategoryTrends struct {
	Dates      []string                        `json:"dates"`
	Categories map[string][]CategoryTrendValue `json:"categories"` // key: user_category，与 Dates 对齐（无数据的日期为 nil）
	Total      []CategoryTrendValue            `json:"total"`      // 全组合汇总，与 Dates 对齐
}

// DashboardCategoryTrends 四类分组趋势（每日收益/累计收益/市值），供分组图表与分布图表使用。
// 某只基金在某一日缺少净值数据时，沿用其上一个有效净值日的市值与累计收益（前值结转），
// 当日收益记 0；避免该基金在净值未同步日被整只丢弃导致分组/汇总数值断崖或归零。
func (s *Service) DashboardCategoryTrends(ctx context.Context, days int) (*CategoryTrends, error) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Find(&funds).Error; err != nil {
		return nil, err
	}

	// 每只基金序列 + 组合日期轴（并集）
	type fundSeries struct {
		cat    string
		series []DailyIncomePoint
	}
	fs := make([]fundSeries, 0, len(funds))
	dateSet := map[string]struct{}{}
	for _, f := range funds {
		series, err := s.fundDailySeries(ctx, f)
		if err != nil {
			return nil, err
		}
		if len(series) == 0 {
			continue
		}
		fs = append(fs, fundSeries{cat: f.UserCategory, series: series})
		for _, pt := range series {
			dateSet[pt.Date] = struct{}{}
		}
	}
	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	// 每只基金在日期轴上的游标与最近有效数据点（前值结转）
	cursor := make([]int, len(fs))
	lastPt := make([]DailyIncomePoint, len(fs))
	hasLast := make([]bool, len(fs))

	byDate := map[string]map[string]*CategoryTrendValue{}
	totalByDate := map[string]*CategoryTrendValue{}
	for _, d := range dates {
		for i, f := range fs {
			for cursor[i] < len(f.series) && f.series[cursor[i]].Date <= d {
				lastPt[i] = f.series[cursor[i]]
				hasLast[i] = true
				cursor[i]++
			}
			if !hasLast[i] {
				continue // 该基金当日尚无持仓数据
			}
			pt := lastPt[i]
			m := byDate[d]
			if m == nil {
				m = map[string]*CategoryTrendValue{}
				byDate[d] = m
			}
			agg := m[f.cat]
			if agg == nil {
				agg = &CategoryTrendValue{}
				m[f.cat] = agg
			}
			agg.Value = mustDec(agg.Value).Add(pt.Value).String()
			agg.CumIncome = mustDec(agg.CumIncome).Add(pt.CumIncome).String()
			if pt.Date == d {
				agg.Income = mustDec(agg.Income).Add(pt.Income).String() // 仅当日确有净值时计当日收益
			}

			tot := totalByDate[d]
			if tot == nil {
				tot = &CategoryTrendValue{}
				totalByDate[d] = tot
			}
			tot.Value = mustDec(tot.Value).Add(pt.Value).String()
			tot.CumIncome = mustDec(tot.CumIncome).Add(pt.CumIncome).String()
			if pt.Date == d {
				tot.Income = mustDec(tot.Income).Add(pt.Income).String()
			}
		}
	}

	if days > 0 && len(dates) > days {
		dates = dates[len(dates)-days:]
	}

	// 收集出现过的分类（按固定顺序）
	catSet := map[string]bool{}
	for _, d := range dates {
		for cat := range byDate[d] {
			catSet[cat] = true
		}
	}
	cats := make([]string, 0, len(catSet))
	for _, c := range []string{model.CategoryMoney, model.CategoryBond, model.CategoryHybrid, model.CategoryStock} {
		if catSet[c] {
			cats = append(cats, c)
		}
	}
	out := &CategoryTrends{
		Dates:      dates,
		Categories: map[string][]CategoryTrendValue{},
		Total:      make([]CategoryTrendValue, len(dates)),
	}
	for i, d := range dates {
		if t := totalByDate[d]; t != nil {
			out.Total[i] = *t
		}
		for _, cat := range cats {
			arr := out.Categories[cat]
			if arr == nil {
				arr = make([]CategoryTrendValue, len(dates))
				out.Categories[cat] = arr
			}
			if v := byDate[d][cat]; v != nil {
				arr[i] = *v
			}
		}
	}
	return out, nil
}

// FundTrends 每只基金趋势：按基金汇总的每日市值/收益序列。
type FundTrends struct {
	Dates []string                        `json:"dates"`
	Funds map[string][]CategoryTrendValue `json:"funds"` // key: fund_id（十进制字符串），与 Dates 对齐
}

// DashboardFundTrends 每只基金的每日收益/累计收益/市值序列，供收益趋势（每只基金）图表使用。
// 缺失净值日沿用上一有效净值日的市值与累计收益（前值结转），当日收益记 0。
// 已清仓基金（当前持仓为 0）从买入 T 日显示到全部卖出的 T 日（含当日），清仓后的日期不显示。
func (s *Service) DashboardFundTrends(ctx context.Context, days int) (*FundTrends, error) {
	var funds []model.Fund
	if err := s.db.WithContext(ctx).Order("fund_code").Find(&funds).Error; err != nil {
		return nil, err
	}

	type fundSeries struct {
		id     uint
		series []DailyIncomePoint
	}
	fs := make([]fundSeries, 0, len(funds))
	dateSet := map[string]struct{}{}
	for _, f := range funds {
		series, err := s.fundDailySeries(ctx, f)
		if err != nil {
			return nil, err
		}
		if len(series) == 0 {
			continue
		}
		fs = append(fs, fundSeries{id: f.ID, series: series})
		for _, pt := range series {
			dateSet[pt.Date] = struct{}{}
		}
	}
	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	cursor := make([]int, len(fs))
	lastPt := make([]DailyIncomePoint, len(fs))
	hasLast := make([]bool, len(fs))

	// 已清仓基金：只在持仓期间显示（买入 T 日起 → 全部卖出的 T 日止，含卖出当日）；
	// 清仓后的图表日期不显示（为空点，由前端断线）。仍在持仓的基金不受限制（缺失净值日沿用前值结转）。
	cleared := make([]bool, len(fs))
	lastShown := make([]string, len(fs)) // 已清仓时最后显示的日期（清仓日 = 全部卖出的 T 日）
	for i, f := range fs {
		if f.series[len(f.series)-1].Shares.IsPositive() {
			continue // 仍在持仓：不限制结束日期
		}
		cleared[i] = true
		lastNonZero := -1
		for j, pt := range f.series {
			if pt.Shares.IsPositive() {
				lastNonZero = j
			}
		}
		switch {
		case lastNonZero == -1:
			lastShown[i] = "" // 从未持仓：不显示任何日期
		case lastNonZero+1 < len(f.series):
			lastShown[i] = f.series[lastNonZero+1].Date // 清仓日（全部卖出的 T 日）也显示
		default:
			lastShown[i] = f.series[lastNonZero].Date
		}
	}

	result := map[string][]CategoryTrendValue{}
	for _, f := range fs {
		result[strconv.FormatUint(uint64(f.id), 10)] = make([]CategoryTrendValue, len(dates))
	}

	for di, d := range dates {
		for i, f := range fs {
			for cursor[i] < len(f.series) && f.series[cursor[i]].Date <= d {
				lastPt[i] = f.series[cursor[i]]
				hasLast[i] = true
				cursor[i]++
			}
			if !hasLast[i] {
				continue
			}
			if cleared[i] && (lastShown[i] == "" || d > lastShown[i]) {
				continue // 已清仓：清仓日之后的日期不显示
			}
			key := strconv.FormatUint(uint64(f.id), 10)
			arr := result[key]
			pt := lastPt[i]
			arr[di].Value = pt.Value.String()
			arr[di].CumIncome = pt.CumIncome.String()
			if pt.Date == d {
				arr[di].Income = pt.Income.String()
			} else {
				arr[di].Income = "0"
			}
			result[key] = arr
		}
	}

	if days > 0 && len(dates) > days {
		cut := len(dates) - days
		dates = dates[cut:]
		for key, arr := range result {
			result[key] = arr[cut:]
		}
	}

	return &FundTrends{Dates: dates, Funds: result}, nil
}

// AllocationItem 基金配置比例（按用户分类汇总）。
type AllocationItem struct {
	Category string `json:"category"`
	Value    string `json:"value"`
	Percent  string `json:"percent"`
}

// DashboardAllocation 四类基金资产分布。
func (s *Service) DashboardAllocation(ctx context.Context) ([]AllocationItem, error) {
	items, err := s.ListHoldings(ctx, "", false)
	if err != nil {
		return nil, err
	}
	byCat := map[string]decimal.Decimal{}
	total := decimal.Zero
	for _, it := range items {
		mv := mustDec(it.MarketValue)
		if mv.IsZero() {
			continue
		}
		byCat[it.UserCategory] = byCat[it.UserCategory].Add(mv)
		total = total.Add(mv)
	}
	out := make([]AllocationItem, 0, len(byCat))
	for cat, v := range byCat {
		pct := decimal.Zero
		if !total.IsZero() {
			pct = v.Div(total).Mul(decimal.NewFromInt(100))
		}
		out = append(out, AllocationItem{Category: cat, Value: v.String(), Percent: pct.Round(4).String()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Category < out[j].Category })
	return out, nil
}
