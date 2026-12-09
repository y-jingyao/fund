// Package eastmoney 封装天天基金 / 东方财富公开接口。
// 所有第三方接口格式集中在此包解析，不泄漏到业务层。
package eastmoney

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// 基金代码列表（全量基金，含名称与官方类型）
	fundCodeSearchURL = "https://fund.eastmoney.com/js/fundcode_search.js"
	// 基金净值/基本数据（成立以来全部单位净值+累计净值+基金经理）
	pingZhongURL = "https://fund.eastmoney.com/pingzhongdata/%s.js"
	// 基金基本概况页（公司/成立日期/类型，HTML 解析）
	jbgkURL = "https://fundf10.eastmoney.com/jbgk_%s.html"
	// 分红送配页（分红记录，HTML 解析）
	fhspURL = "https://fundf10.eastmoney.com/fhsp_%s.html"
	// A 股交易日历备用源：上证指数日 K 线，日期即交易日
	tradingDaysURL = "https://push2his.eastmoney.com/api/qt/stock/kline/get?secid=1.000001&fields1=f1&fields2=f51&klt=101&fqt=0&beg=%s&end=%s&lmt=10000"
	// 历史净值 JSON 接口（pingzhongdata 的冗余源，分页）
	lsjzURL = "https://api.fund.eastmoney.com/f10/lsjz?fundCode=%s&pageIndex=%d&pageSize=20"
)

// Client 东方财富接口客户端。所有接口无 SLA 保证，调用方需处理失败。
type Client struct {
	httpClient *http.Client

	mu           sync.Mutex
	refNavDates  []string  // 基准基金净值日期缓存（交易日历）
	refNavDatesAt time.Time
}

func New(timeout time.Duration) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	// 公开接口无 SLA 且偶发断连（EOF/reset），做有限重试
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		body, err := c.getOnce(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *Client) getOnce(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	// push2his 属于行情接口，使用行情页 Referer；其余使用天天基金 Referer
	if strings.Contains(url, "push2his.eastmoney.com") {
		req.Header.Set("Referer", "https://quote.eastmoney.com/")
	} else {
		req.Header.Set("Referer", "https://fund.eastmoney.com/")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20)) // 上限 64MB
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}
	return body, nil
}

// FundBasic 基金代码列表条目。
type FundBasic struct {
	Code     string
	Name     string
	FundType string // 官方类型，如"混合型-偏股"
}

// FetchFundCodeSearch 获取全量基金列表。
func (c *Client) FetchFundCodeSearch(ctx context.Context) ([]FundBasic, error) {
	body, err := c.get(ctx, fundCodeSearchURL)
	if err != nil {
		return nil, err
	}
	return ParseFundCodeSearch(body)
}

// ParseFundCodeSearch 解析 var r = [["000001","HXCZHH","华夏成长混合","混合型-灵活",...],...]
func ParseFundCodeSearch(body []byte) ([]FundBasic, error) {
	s := strings.TrimPrefix(strings.TrimPrefix(string(body), "\uFEFF"), "var r =")
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), ";"))
	var raw [][]string
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("parse fundcode_search: %w", err)
	}
	out := make([]FundBasic, 0, len(raw))
	for _, item := range raw {
		if len(item) >= 4 {
			out = append(out, FundBasic{Code: item[0], Name: item[2], FundType: item[3]})
		}
	}
	return out, nil
}

// NavPoint 单日净值数据点。
type NavPoint struct {
	Date        string          // YYYY-MM-DD
	UnitNav     decimal.Decimal // 单位净值
	AccNav      decimal.Decimal // 累计净值（可为零值表示缺失）
	DailyGrowth decimal.Decimal // 日增长率（百分比）
}

// PingZhongData pingzhongdata/{code}.js 解析结果。
type PingZhongData struct {
	Name     string
	Code     string
	Managers []string // 现任基金经理姓名
	Navs     []NavPoint
	// 货币基金专用：万份收益（Date + DailyGrowth=万份收益金额）
	MillionIncome []NavPoint
	// 货币基金专用：七日年化收益率（Date + DailyGrowth=年化%）
	SevenDaysIncome []NavPoint
}

// FetchPingZhongData 获取基金净值与基本数据。
func (c *Client) FetchPingZhongData(ctx context.Context, code string) (*PingZhongData, error) {
	body, err := c.get(ctx, fmt.Sprintf(pingZhongURL, code))
	if err != nil {
		return nil, err
	}
	return ParsePingZhongData(body)
}

// FetchNavHistory 获取基金净值历史（带冗余）。
// 主源 pingzhongdata（全量）；失败时降级到 f10/lsjz JSON 接口（分页增量）。
// earliest 为空时取全量；否则两源都只取 >= earliest 的净值。
func (c *Client) FetchNavHistory(ctx context.Context, code, earliest string) ([]NavPoint, error) {
	pz, err := c.FetchPingZhongData(ctx, code)
	if err == nil {
		if earliest == "" {
			return pz.Navs, nil
		}
		out := make([]NavPoint, 0, len(pz.Navs))
		for _, np := range pz.Navs {
			if np.Date >= earliest {
				out = append(out, np)
			}
		}
		return out, nil
	}
	// 冗余源：f10/lsjz
	return c.FetchNavsFromLSJZ(ctx, code, earliest)
}

type lsjzResponse struct {
	Data struct {
		LSJZList []struct {
			FSRQ  string `json:"FSRQ"`  // 净值日期
			DWJZ  string `json:"DWJZ"`  // 单位净值
			LJJZ  string `json:"LJJZ"`  // 累计净值
			JZZZL string `json:"JZZZL"` // 日增长率 %
		} `json:"LSJZList"`
	} `json:"Data"`
	ErrCode    int `json:"ErrCode"`
	TotalCount int `json:"TotalCount"`
}

// FetchNavsFromLSJZ 从 f10/lsjz JSON 接口分页获取净值（冗余源）。
// 结果按日期升序；earliest 非空时在遇到更早日期后停止翻页。
func (c *Client) FetchNavsFromLSJZ(ctx context.Context, code, earliest string) ([]NavPoint, error) {
	const maxPages = 200 // 安全上限，防止异常死循环
	var out []NavPoint
	seen := map[string]bool{}
	for page := 1; page <= maxPages; page++ {
		body, err := c.get(ctx, fmt.Sprintf(lsjzURL, code, page))
		if err != nil {
			if len(out) > 0 {
				return out, nil // 已有数据，返回部分结果
			}
			return nil, err
		}
		var resp lsjzResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, fmt.Errorf("parse lsjz: %w", err)
		}
		rows := resp.Data.LSJZList
		if len(rows) == 0 {
			break
		}
		stop := false
		for _, r := range rows {
			if r.FSRQ == "" || seen[r.FSRQ] {
				continue
			}
			seen[r.FSRQ] = true
			if earliest != "" && r.FSRQ < earliest {
				stop = true
				continue
			}
			unit, err1 := decimal.NewFromString(r.DWJZ)
			if err1 != nil {
				continue
			}
			acc, _ := decimal.NewFromString(r.LJJZ)
			growth, _ := decimal.NewFromString(r.JZZZL)
			out = append(out, NavPoint{Date: r.FSRQ, UnitNav: unit, AccNav: acc, DailyGrowth: growth})
		}
		if stop {
			break
		}
	}
	// lsjz 返回倒序，统一升序
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("lsjz: no nav data for %s", code)
	}
	return out, nil
}

type netWorthTrendItem struct {
	X            int64            `json:"x"`
	Y            *json.Number     `json:"y"`
	EquityReturn *json.Number     `json:"equityReturn"`
	UnitMoney    string           `json:"unitMoney"`
}

// ParsePingZhongData 解析 pingzhongdata JS 变量。
func ParsePingZhongData(body []byte) (*PingZhongData, error) {
	s := strings.TrimPrefix(string(body), "\uFEFF")
	out := &PingZhongData{}

	if m := regexp.MustCompile(`fS_name\s*=\s*"([^"]*)"`).FindStringSubmatch(s); len(m) > 1 {
		out.Name = m[1]
	}
	if m := regexp.MustCompile(`fS_code\s*=\s*"([^"]*)"`).FindStringSubmatch(s); len(m) > 1 {
		out.Code = m[1]
	}
	if out.Name == "" || out.Code == "" {
		return nil, fmt.Errorf("pingzhongdata: fund not found or invalid response")
	}

	// 现任基金经理
	if raw := extractVarJSON(s, "Data_currentFundManager"); raw != "" {
		var managers []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(raw), &managers); err == nil {
			for _, m := range managers {
				if m.Name != "" {
					out.Managers = append(out.Managers, m.Name)
				}
			}
		}
	}

	// 单位净值历史
	var trend []netWorthTrendItem
	if raw := extractVarJSON(s, "Data_netWorthTrend"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &trend); err != nil {
			return nil, fmt.Errorf("parse netWorthTrend: %w", err)
		}
	}
	// 累计净值（按日期建映射）
	accByDate := map[string]decimal.Decimal{}
	if raw := extractVarJSON(s, "Data_ACWorthTrend"); raw != "" {
		var acc [][2]float64
		if err := json.Unmarshal([]byte(raw), &acc); err == nil {
			for _, pair := range acc {
				d := epochMsToDate(int64(pair[0]))
				accByDate[d] = decimal.NewFromFloat(pair[1])
			}
		}
	}

	out.Navs = make([]NavPoint, 0, len(trend))
	for _, item := range trend {
		if item.Y == nil {
			continue
		}
		date := epochMsToDate(item.X)
		unit, err := decimal.NewFromString(item.Y.String())
		if err != nil {
			continue
		}
		growth := decimal.Zero
		if item.EquityReturn != nil {
			growth, _ = decimal.NewFromString(item.EquityReturn.String())
		}
		out.Navs = append(out.Navs, NavPoint{
			Date:        date,
			UnitNav:     unit,
			AccNav:      accByDate[date],
			DailyGrowth: growth,
		})
	}

	// 货币基金：万份收益与七日年化（[[ts, value],...]）
	out.MillionIncome = parseTsValuePairs(s, "Data_millionCopiesIncome")
	out.SevenDaysIncome = parseTsValuePairs(s, "Data_sevenDaysYearIncome")
	return out, nil
}

// parseTsValuePairs 解析 [[timestamp_ms, value],...] 格式。
func parseTsValuePairs(s, varName string) []NavPoint {
	raw := extractVarJSON(s, varName)
	if raw == "" {
		return nil
	}
	var pairs [][2]float64
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil
	}
	out := make([]NavPoint, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, NavPoint{
			Date:        epochMsToDate(int64(p[0])),
			DailyGrowth: decimal.NewFromFloat(p[1]),
		})
	}
	return out
}

// 东方财富时间戳为北京时间零点（UTC+8 midnight）的毫秒数。
var beijingZone = time.FixedZone("UTC+8", 8*3600)

func epochMsToDate(ms int64) string {
	return time.Unix(ms/1000, 0).In(beijingZone).Format("2006-01-02")
}

// extractVarJSON 从 JS 文本中提取 `var NAME = <json>;` 的 JSON 部分。
// 通过引号与括号深度扫描定位结束分号，避免值内分号误截断。
func extractVarJSON(s, name string) string {
	idx := strings.Index(s, "var "+name+" =")
	if idx < 0 {
		return ""
	}
	i := idx + len("var "+name+" =")
	start := -1
	depth := 0
	inStr := false
	var escaped bool
	for ; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
			if start < 0 {
				start = i
			}
		case '[', '{':
			depth++
			if start < 0 {
				start = i
			}
		case ']', '}':
			depth--
		case ';':
			if start < 0 {
				return ""
			}
			return s[start:i]
		}
	}
	return ""
}

// FundProfile 基金基本概况（jbgk HTML 解析）。
type FundProfile struct {
	Name          string
	Company       string
	EstablishDate string // YYYY-MM-DD
	FundType      string
	Managers      []string
	Benchmark     string
}

var (
	reManagerLink = regexp.MustCompile(`管理人：<a[^>]*>([^<]+)</a>`)
	reLabel       = func(label string) *regexp.Regexp {
		return regexp.MustCompile(label + `：<span>\s*([^<]+?)\s*</span>`)
	}
	reManagerNames = regexp.MustCompile(`基金经理：&nbsp;((?:<a[^>]*>[^<]+</a>&nbsp;)+)`)
	reBenchmark    = regexp.MustCompile(`业绩比较基准</th><td>([^<]+)</td>`)
	reFundShortName = regexp.MustCompile(`基金简称</th><td>([^<]+)</td>`)
	reAnchorText   = regexp.MustCompile(`<a[^>]*>([^<]+)</a>`)
)

// FetchFundProfile 获取基金公司/成立日期等（HTML 解析，字段可能缺失）。
func (c *Client) FetchFundProfile(ctx context.Context, code string) (*FundProfile, error) {
	body, err := c.get(ctx, fmt.Sprintf(jbgkURL, code))
	if err != nil {
		return nil, err
	}
	return ParseFundProfile(body)
}

// ParseFundProfile 解析 jbgk 基本概况页。
func ParseFundProfile(body []byte) (*FundProfile, error) {
	s := string(body)
	p := &FundProfile{}
	if m := reFundShortName.FindStringSubmatch(s); len(m) > 1 {
		p.Name = strings.TrimSpace(m[1])
	}
	if m := reManagerLink.FindStringSubmatch(s); len(m) > 1 {
		p.Company = strings.TrimSpace(m[1])
	}
	if m := reLabel("成立日期").FindStringSubmatch(s); len(m) > 1 {
		p.EstablishDate = strings.TrimSpace(m[1])
	}
	if m := reLabel("类型").FindStringSubmatch(s); len(m) > 1 {
		p.FundType = strings.TrimSpace(m[1])
	}
	if m := reManagerNames.FindStringSubmatch(s); len(m) > 1 {
		for _, a := range reAnchorText.FindAllStringSubmatch(m[1], -1) {
			p.Managers = append(p.Managers, strings.TrimSpace(a[1]))
		}
	}
	if m := reBenchmark.FindStringSubmatch(s); len(m) > 1 {
		p.Benchmark = strings.TrimSpace(m[1])
	}
	return p, nil
}

// Dividend 分红记录。
type Dividend struct {
	RecordDate  string // 权益登记日
	ExDate      string // 除息日
	PaymentDate string // 发放日
	PerShare    decimal.Decimal
}

var (
	reDivRow  = regexp.MustCompile(`<tr><td>\d{4}年</td><td>(\d{4}-\d{2}-\d{2})</td><td>(\d{4}-\d{2}-\d{2})</td><td>每10份派现金([\d.]+)元</td><td>(\d{4}-\d{2}-\d{2})</td></tr>`)
	reDivTen  = decimal.NewFromInt(10)
)

// FetchDividends 获取分红记录（HTML 解析）。
func (c *Client) FetchDividends(ctx context.Context, code string) ([]Dividend, error) {
	body, err := c.get(ctx, fmt.Sprintf(fhspURL, code))
	if err != nil {
		return nil, err
	}
	return ParseDividends(body)
}

// ParseDividends 解析 fhsp 分红页。"每10份派现金x元"折算为每份金额。
func ParseDividends(body []byte) ([]Dividend, error) {
	s := string(body)
	var out []Dividend
	for _, m := range reDivRow.FindAllStringSubmatch(s, -1) {
		per10, err := decimal.NewFromString(m[3])
		if err != nil {
			continue
		}
		out = append(out, Dividend{
			RecordDate:  m[1],
			ExDate:      m[2],
			PaymentDate: m[4],
			PerShare:    per10.Div(reDivTen),
		})
	}
	return out, nil
}

// 基准基金（成立早、净值连续），场外基金净值日期即 A 股交易日。
// 多基准冗余：任一可用即可，取并集避免单只基金数据缺日。
var referenceFundCodes = []string{"000001", "110022", "000311"}

// FetchTradingDays 获取 [beg, end] 区间内 A 股交易日。
// 主源：多只基准基金净值日期并集；备源：上证指数日 K 线。
func (c *Client) FetchTradingDays(ctx context.Context, beg, end string) ([]string, error) {
	days, err := c.fetchTradingDaysFromRefFunds(ctx, beg, end)
	if err == nil {
		return days, nil
	}
	// 备用源：指数 K 线（部分网络环境可达）
	if klineDays, kerr := c.fetchTradingDaysFromKline(ctx, beg, end); kerr == nil {
		return klineDays, nil
	}
	return nil, err
}

func (c *Client) fetchTradingDaysFromRefFunds(ctx context.Context, beg, end string) ([]string, error) {
	c.mu.Lock()
	cached := c.refNavDates
	at := c.refNavDatesAt
	c.mu.Unlock()
	if len(cached) == 0 || time.Since(at) > time.Hour {
		// 多基准基金取并集，单只失败不阻塞
		set := map[string]bool{}
		var lastErr error
		for _, code := range referenceFundCodes {
			pz, err := c.FetchPingZhongData(ctx, code)
			if err != nil {
				lastErr = err
				continue
			}
			for _, np := range pz.Navs {
				set[np.Date] = true
			}
		}
		if len(set) == 0 {
			return nil, fmt.Errorf("fetch reference fund navs: %w", lastErr)
		}
		cached = make([]string, 0, len(set))
		for d := range set {
			cached = append(cached, d)
		}
		sortStrings(cached)
		c.mu.Lock()
		c.refNavDates = cached
		c.refNavDatesAt = time.Now()
		c.mu.Unlock()
	}
	out := make([]string, 0, 256)
	for _, d := range cached {
		if d >= beg && d <= end {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no trading days in range [%s, %s]", beg, end)
	}
	return out, nil
}

func (c *Client) fetchTradingDaysFromKline(ctx context.Context, beg, end string) ([]string, error) {
	body, err := c.get(ctx, fmt.Sprintf(tradingDaysURL, strings.ReplaceAll(beg, "-", ""), strings.ReplaceAll(end, "-", "")))
	if err != nil {
		return nil, err
	}
	days, err := ParseTradingDays(body)
	if err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("kline: empty result")
	}
	return days, nil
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

type klineResponse struct {
	Rc   int `json:"rc"`
	Data struct {
		Klines []string `json:"klines"`
	} `json:"data"`
}

// ParseTradingDays 解析上证指数 K 线响应。
func ParseTradingDays(body []byte) ([]string, error) {
	var resp klineResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse kline: %w", err)
	}
	if resp.Rc != 0 || resp.Data.Klines == nil {
		return nil, fmt.Errorf("kline: unexpected response rc=%d", resp.Rc)
	}
	out := make([]string, 0, len(resp.Data.Klines))
	for _, line := range resp.Data.Klines {
		// fields2=f51 时整行就是日期；兼容 "日期,..." 的完整 K 线格式
		date := strings.SplitN(line, ",", 2)[0]
		if len(date) == 10 {
			out = append(out, date)
		}
	}
	return out, nil
}

// DetectShareClass 从基金名称识别份额类别（仅支持 B / C）。
// 返回空字符串表示无法识别（应拒绝添加）。
func DetectShareClass(name string) string {
	n := strings.TrimSpace(name)
	// 括号形式 "（C）" / "(C)" / "（C类）"
	if strings.HasSuffix(n, ")") || strings.HasSuffix(n, "）") {
		n = strings.TrimSuffix(n, ")")
		n = strings.TrimSuffix(n, "）")
		if i := strings.LastIndexAny(n, "(（"); i >= 0 {
			n = n[i+1:]
		}
	}
	// 连字符形式 "XX-C"
	if i := strings.LastIndex(n, "-"); i >= 0 {
		n = n[i+1:]
	}
	n = strings.TrimSuffix(n, "类") // 处理 "C类"
	if n == "" {
		return ""
	}
	// 取名称末尾字符判断（如 "中欧医疗健康混合C"）
	switch strings.ToUpper(n[len(n)-1:]) {
	case "A":
		return "A"
	case "B":
		return "B"
	case "C":
		return "C"
	}
	return ""
}

// IsSpecialRule 判断是否为 QDII/FOF 等特殊规则基金（货币基金按普通规则处理）。
func IsSpecialRule(fundType string) bool {
	return strings.Contains(fundType, "QDII") ||
		strings.Contains(fundType, "FOF") ||
		strings.Contains(fundType, "商品")
}
