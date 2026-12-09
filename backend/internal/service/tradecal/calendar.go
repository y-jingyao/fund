// Package tradecal 提供 A 股交易日历与 T 日判断。
// 交易日数据自动从上证指数日线获取，无需人工维护；
// 超出已同步范围的日期按"周一至周五为交易日"推断（并标记为推断值）。
package tradecal

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store 持久化已确认交易日。
type Store interface {
	// AllDates 返回所有已知交易日（YYYY-MM-DD 集合）。
	AllDates(ctx context.Context) (map[string]bool, error)
	// UpsertDates 幂等写入交易日。
	UpsertDates(ctx context.Context, dates []string) error
	// MaxDate 返回已知最大交易日，无数据时返回空字符串。
	MaxDate(ctx context.Context) (string, error)
}

// Fetcher 从市场数据源获取交易日。
type Fetcher interface {
	FetchTradingDays(ctx context.Context, beg, end string) ([]string, error)
}

// Calendar 交易日历。并发安全。
type Calendar struct {
	mu     sync.RWMutex
	days   map[string]bool // 已知交易日
	maxDay string          // 已同步到的最大日期
	loc    *time.Location
	store  Store
	fetch  Fetcher
}

func NewCalendar(loc *time.Location, store Store, fetcher Fetcher) *Calendar {
	return &Calendar{days: map[string]bool{}, loc: loc, store: store, fetch: fetcher}
}

// Load 从持久层加载日历到内存。
func (c *Calendar) Load(ctx context.Context) error {
	dates, err := c.store.AllDates(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.days = dates
	c.maxDay = maxDate(dates)
	c.mu.Unlock()
	return nil
}

// Sync 从市场数据源增量同步交易日。
// 首次同步取最近 120 天；之后从已同步最大日期 -7 天补齐到今天。
func (c *Calendar) Sync(ctx context.Context) (int, error) {
	if c.fetch == nil {
		return 0, fmt.Errorf("tradecal: no fetcher configured")
	}
	c.mu.RLock()
	maxDay := c.maxDay
	c.mu.RUnlock()

	today := NowDate(c.loc)
	beg := maxDay
	if beg == "" {
		beg = shiftDate(today, -120)
	} else {
		beg = shiftDate(beg, -7)
	}
	if beg > today {
		beg = shiftDate(today, -120)
	}
	dates, err := c.fetch.FetchTradingDays(ctx, beg, today)
	if err != nil {
		return 0, fmt.Errorf("fetch trading days: %w", err)
	}
	if len(dates) == 0 {
		return 0, fmt.Errorf("fetch trading days: empty result")
	}
	if err := c.store.UpsertDates(ctx, dates); err != nil {
		return 0, err
	}
	c.mu.Lock()
	for _, d := range dates {
		c.days[d] = true
	}
	c.maxDay = maxDate(c.days)
	c.mu.Unlock()
	return len(dates), nil
}

func maxDate(days map[string]bool) string {
	max := ""
	for d := range days {
		if d > max {
			max = d
		}
	}
	return max
}

func shiftDate(date string, n int) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// NowDate 当前业务日期（统一时区）。
func NowDate(loc *time.Location) string {
	return time.Now().In(loc).Format("2006-01-02")
}

// IsTradingDay 判断日期是否为交易日。
// 已知区间内按实际数据；超出已知最大日期时按周一~周五推断。
func (c *Calendar) IsTradingDay(date string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.days[date] {
		return true
	}
	if c.maxDay != "" && date <= c.maxDay {
		return false // 已知区间内不存在 => 非交易日
	}
	return isWeekday(date)
}

func isWeekday(date string) bool {
	t, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return false
	}
	wd := t.Weekday()
	return wd != time.Saturday && wd != time.Sunday
}

// NextTradingDay 返回 date 之后的第一个交易日（不含 date 本身）。
func (c *Calendar) NextTradingDay(date string) (string, error) {
	d := date
	for i := 0; i < 370; i++ {
		t, err := time.ParseInLocation("2006-01-02", d, time.UTC)
		if err != nil {
			return "", fmt.Errorf("invalid date %q", d)
		}
		d = t.AddDate(0, 0, 1).Format("2006-01-02")
		if c.IsTradingDay(d) {
			return d, nil
		}
	}
	return "", fmt.Errorf("no trading day found after %s", date)
}

// PrevTradingDay 返回 date 之前最近的交易/净值日期（含 date 本身若为交易日）。
func (c *Calendar) TradingDayAtOrBefore(date string) string {
	dates := c.KnownDates()
	for i := len(dates) - 1; i >= 0; i-- {
		if dates[i] <= date {
			return dates[i]
		}
	}
	return ""
}

// KnownDates 返回排序后的已知交易日列表。
func (c *Calendar) KnownDates() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.days))
	for d := range c.days {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

const cutoffHM = "15:00"

// DetermineTradeDate 根据申请时间判断 T 日。
// 规则：交易日 15:00 前提交归当日；15:00 整及之后、周末、节假日均顺延至下一交易日。
func (c *Calendar) DetermineTradeDate(appTime time.Time) string {
	app := appTime.In(c.loc)
	date := app.Format("2006-01-02")
	hm := app.Format("15:04")
	if c.IsTradingDay(date) && strings.Compare(hm, cutoffHM) < 0 {
		return date
	}
	next, err := c.NextTradingDay(date)
	if err != nil {
		// 极端情况（数据异常）兜底：按周末顺延
		return nextWeekday(date)
	}
	return next
}

func nextWeekday(date string) string {
	t, _ := time.ParseInLocation("2006-01-02", date, time.UTC)
	for i := 0; i < 14; i++ {
		t = t.AddDate(0, 0, 1)
		if w := t.Weekday(); w != time.Saturday && w != time.Sunday {
			return t.Format("2006-01-02")
		}
	}
	return date
}

// ExpectedConfirmDate 预计确认日：T 日后的下一个交易日（普通场外基金默认 T+1）。
func (c *Calendar) ExpectedConfirmDate(tradeDate string) (string, error) {
	return c.NextTradingDay(tradeDate)
}

// Location 返回业务时区。
func (c *Calendar) Location() *time.Location { return c.loc }
