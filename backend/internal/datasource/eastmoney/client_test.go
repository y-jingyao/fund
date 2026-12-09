package eastmoney

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/shopspring/decimal"
)

var dec1 = decimal.NewFromInt(1)

func TestParseFundCodeSearch(t *testing.T) {
	body, err := os.ReadFile("testdata/fundcode_search.js")
	if err != nil {
		t.Skip("fixture not available")
	}
	funds, err := ParseFundCodeSearch(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(funds) < 1000 {
		t.Fatalf("expected many funds, got %d", len(funds))
	}
	byCode := map[string]FundBasic{}
	for _, f := range funds {
		byCode[f.Code] = f
	}
	f, ok := byCode["003096"]
	if !ok {
		t.Fatal("003096 not found in fund list")
	}
	if f.Name != "中欧医疗健康混合C" {
		t.Fatalf("unexpected name: %s", f.Name)
	}
	if f.FundType == "" {
		t.Fatal("fund type empty")
	}
}

func TestParsePingZhongData(t *testing.T) {
	body, err := os.ReadFile("testdata/pingzhongdata_003096.js")
	if err != nil {
		t.Skip("fixture not available")
	}
	d, err := ParsePingZhongData(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if d.Code != "003096" || d.Name != "中欧医疗健康混合C" {
		t.Fatalf("code/name mismatch: %s %s", d.Code, d.Name)
	}
	if len(d.Navs) == 0 {
		t.Fatal("no navs parsed")
	}
	// 首条净值为成立日 2016-09-29，净值 1.0
	first := d.Navs[0]
	if first.Date != "2016-09-29" {
		t.Fatalf("first nav date = %s", first.Date)
	}
	if !first.UnitNav.Equal(dec1) {
		t.Fatalf("first unit nav = %s", first.UnitNav)
	}
	// 净值日期严格递增
	for i := 1; i < len(d.Navs); i++ {
		if d.Navs[i].Date <= d.Navs[i-1].Date {
			t.Fatalf("nav dates not increasing at %d: %s <= %s", i, d.Navs[i].Date, d.Navs[i-1].Date)
		}
	}
	if len(d.Managers) == 0 {
		t.Fatal("no managers parsed")
	}
}

func TestParseFundProfile(t *testing.T) {
	body, err := os.ReadFile("testdata/jbgk_003096.html")
	if err != nil {
		t.Skip("fixture not available")
	}
	p, err := ParseFundProfile(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Company != "中欧基金" {
		t.Fatalf("company = %q", p.Company)
	}
	if p.EstablishDate != "2016-09-29" {
		t.Fatalf("establish date = %q", p.EstablishDate)
	}
	if p.FundType == "" {
		t.Fatal("fund type empty")
	}
}

func TestParseDividends(t *testing.T) {
	body, err := os.ReadFile("testdata/fhsp_050026.html")
	if err != nil {
		t.Skip("fixture not available")
	}
	divs, err := ParseDividends(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(divs) != 2 {
		t.Fatalf("expected 2 dividends, got %d", len(divs))
	}
	// 2015-01-20 每10份0.09 => 每份0.009
	found := false
	for _, d := range divs {
		if d.RecordDate == "2015-01-20" {
			found = true
			if d.PerShare.String() != "0.009" {
				t.Fatalf("per share = %s", d.PerShare)
			}
			if d.PaymentDate != "2015-01-22" {
				t.Fatalf("payment = %s", d.PaymentDate)
			}
		}
	}
	if !found {
		t.Fatal("2015-01-20 dividend not found")
	}
}

func TestLSJZParsing(t *testing.T) {
	// 直接验证 lsjz JSON 响应结构可解析（冗余源格式）
	body, err := os.ReadFile("testdata/lsjz_003096_p1.json")
	if err != nil {
		t.Skip("fixture not available")
	}
	var resp lsjzResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("parse lsjz: %v", err)
	}
	if len(resp.Data.LSJZList) == 0 {
		t.Fatal("empty lsjz list")
	}
	row := resp.Data.LSJZList[0]
	if row.FSRQ != "2026-12-08" || row.DWJZ != "1.7702" {
		t.Fatalf("unexpected row: %+v", row)
	}
}

func TestParseTradingDays(t *testing.T) {
	body := []byte(`{"rc":0,"data":{"klines":["2026-11-02","2026-11-03","2026-11-04"]}}`)
	days, err := ParseTradingDays(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(days) != 3 || days[0] != "2026-11-02" {
		t.Fatalf("days = %v", days)
	}
}

func TestDetectShareClass(t *testing.T) {
	cases := map[string]string{
		"中欧医疗健康混合C":   "C",
		"招商中证白酒指数C":   "C",
		"中海可转债债券B":     "B",
		"XX混合A":            "A",
		"博时医疗保健行业混合A": "A",
		"XX混合C类":          "C",
		"XX混合(C)":          "C",
		"XX混合（C类）":        "C",
		"XX指数增强-C":        "C",
		"华夏成长混合":         "",
		"华夏成长混合(后端)":     "",
	}
	for name, want := range cases {
		if got := DetectShareClass(name); got != want {
			t.Errorf("DetectShareClass(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestIsSpecialRule(t *testing.T) {
	if IsSpecialRule("货币型") {
		t.Error("money fund should NOT be special rule")
	}
	if !IsSpecialRule("QDII") {
		t.Error("QDII should be special rule")
	}
	if IsSpecialRule("混合型-偏股") {
		t.Error("normal hybrid should not be special rule")
	}
}
