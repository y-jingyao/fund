package tradecal

import (
	"context"
	"testing"
	"time"
)

type fakeStore struct {
	days map[string]bool
}

func (s *fakeStore) AllDates(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	for d, v := range s.days {
		out[d] = v
	}
	return out, nil
}

func (s *fakeStore) UpsertDates(ctx context.Context, dates []string) error {
	for _, d := range dates {
		s.days[d] = true
	}
	return nil
}

func (s *fakeStore) MaxDate(ctx context.Context) (string, error) { return "", nil }

var testLoc = func() *time.Location {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	return loc
}()

// 合成日历：2026-12-04(五)、12-07(一)、12-08(二)、12-10(四)、12-11(五) 为交易日；
// 12-09 模拟节假日（工作日但休市）。
func newTestCalendar(t *testing.T) *Calendar {
	t.Helper()
	store := &fakeStore{days: map[string]bool{
		"2026-12-04": true,
		"2026-12-07": true,
		"2026-12-08": true,
		"2026-12-10": true,
		"2026-12-11": true,
	}}
	c := NewCalendar(testLoc, store, nil)
	if err := c.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func at(date, hm string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+hm, testLoc)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDetermineTradeDate_BeforeCutoff(t *testing.T) {
	c := newTestCalendar(t)
	// 交易日 14:59 提交 => 当日 T
	if got := c.DetermineTradeDate(at("2026-12-08", "14:59")); got != "2026-12-08" {
		t.Fatalf("got %s", got)
	}
}

func TestDetermineTradeDate_AtCutoff(t *testing.T) {
	c := newTestCalendar(t)
	// 交易日 15:00 整 => 下一交易日（12-09 休市，顺延到 12-10）
	if got := c.DetermineTradeDate(at("2026-12-08", "15:00")); got != "2026-12-10" {
		t.Fatalf("got %s", got)
	}
}

func TestDetermineTradeDate_AfterCutoff(t *testing.T) {
	c := newTestCalendar(t)
	// 交易日 15:01 => 下一交易日
	if got := c.DetermineTradeDate(at("2026-12-08", "15:01")); got != "2026-12-10" {
		t.Fatalf("got %s", got)
	}
}

func TestDetermineTradeDate_FridayAfterCutoff(t *testing.T) {
	c := newTestCalendar(t)
	// 周五 15:00 后 => 顺延到下周一（12-07）
	if got := c.DetermineTradeDate(at("2026-12-04", "16:30")); got != "2026-12-07" {
		t.Fatalf("got %s", got)
	}
}

func TestDetermineTradeDate_Weekend(t *testing.T) {
	c := newTestCalendar(t)
	// 周六提交 => 顺延到下周一
	if got := c.DetermineTradeDate(at("2026-12-05", "10:00")); got != "2026-12-07" {
		t.Fatalf("got %s", got)
	}
	// 周日提交 => 顺延到下周一
	if got := c.DetermineTradeDate(at("2026-12-06", "10:00")); got != "2026-12-07" {
		t.Fatalf("got %s", got)
	}
}

func TestDetermineTradeDate_Holiday(t *testing.T) {
	c := newTestCalendar(t)
	// 12-09 为节假日 => 顺延到 12-10
	if got := c.DetermineTradeDate(at("2026-12-09", "10:00")); got != "2026-12-10" {
		t.Fatalf("got %s", got)
	}
}

func TestExpectedConfirmDate(t *testing.T) {
	c := newTestCalendar(t)
	// T=12-08，预计确认日=下一交易日=12-10（12-09 休市）
	got, err := c.ExpectedConfirmDate("2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-12-10" {
		t.Fatalf("got %s", got)
	}
}

func TestTradingDayAtOrBefore(t *testing.T) {
	c := newTestCalendar(t)
	if got := c.TradingDayAtOrBefore("2026-12-09"); got != "2026-12-08" {
		t.Fatalf("got %s", got)
	}
	if got := c.TradingDayAtOrBefore("2026-12-08"); got != "2026-12-08" {
		t.Fatalf("got %s", got)
	}
}

func TestSync_FetchesAndStores(t *testing.T) {
	store := &fakeStore{days: map[string]bool{}}
	fetcher := &fakeFetcher{days: []string{"2026-12-07", "2026-12-08", "2026-12-10"}}
	c := NewCalendar(testLoc, store, fetcher)
	if err := c.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	n, err := c.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("synced %d", n)
	}
	if !store.days["2026-12-07"] || !store.days["2026-12-08"] {
		t.Fatal("days not stored")
	}
	if !c.IsTradingDay("2026-12-08") {
		t.Fatal("12-08 should be trading day after sync")
	}
	// 12-09 工作日但在已同步区间内不存在（<= maxDay 12-10）=> 非交易日
	if c.IsTradingDay("2026-12-09") {
		t.Fatal("12-09 should not be trading day")
	}
	// 超出已知范围（未来周一）=> 工作日推断
	if !c.IsTradingDay("2026-12-14") {
		t.Fatal("12-14 weekday beyond range should be assumed trading")
	}
}

type fakeFetcher struct {
	days []string
}

func (f *fakeFetcher) FetchTradingDays(ctx context.Context, beg, end string) ([]string, error) {
	return f.days, nil
}
