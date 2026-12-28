// Package fixture_test 校验本地固定响应适配器的合约映射、单位转换、修订与状态。
package fixture_test

import (
	"context"
	"testing"
	"time"

	"github.com/ccnuzw/trading-platform/internal/market/fixture"
	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
)

// queryAt 构造带查询时点的固定响应查询。
func queryAt(t *testing.T, businessDate, asOf string, items []marketmodel.QueryItem) marketmodel.ProviderQuery {
	t.Helper()
	query := marketmodel.ProviderQuery{DataSourceID: "local-corn", BusinessDate: businessDate, Items: items}
	if asOf != "" {
		parsed, err := time.Parse(time.RFC3339, asOf)
		if err != nil {
			t.Fatalf("解析查询时点失败: %v", err)
		}
		query.AsOf = parsed
	}
	return query
}

// TestFixture_SpotUnitConversion 核对现货报价从分/千克转换到元/吨。
func TestFixture_SpotUnitConversion(t *testing.T) {
	adapter := fixture.New()
	result, err := adapter.QueryQuotes(context.Background(), queryAt(t, "2027-03-01", "2027-03-01T16:00:00+08:00",
		[]marketmodel.QueryItem{{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, Region: "吉林", QuoteBasis: "含税到厂"}}))
	if err != nil {
		t.Fatalf("查询不应失败: %v", err)
	}
	quote := result.Quotes[0]
	if quote.Status != marketmodel.StatusAvailable || quote.Amount != "2380.00" {
		t.Fatalf("现货应转换为 2380.00 元/吨，实际 %+v", quote)
	}
	if quote.Currency != "CNY" || quote.Unit != "元/吨" {
		t.Fatalf("币种单位应为 CNY 元/吨，实际 %s %s", quote.Currency, quote.Unit)
	}
	if quote.ProviderSymbol != "CORN-JL-DELIVERED" || quote.Revision != "spot-20270301-r1" {
		t.Fatalf("应保留映射代码与修订标识，实际 %+v", quote)
	}
	if quote.ObservedAt.Format(time.RFC3339) != "2027-03-01T14:30:00+08:00" {
		t.Fatalf("观测时间应为 14:30，实际 %s", quote.ObservedAt.Format(time.RFC3339))
	}
}

// TestFixture_RevisionSelection 核对按查询时点返回已可得的最新修订版本。
func TestFixture_RevisionSelection(t *testing.T) {
	adapter := fixture.New()
	item := marketmodel.QueryItem{Instrument: "C2705", PriceType: marketmodel.PriceTypeFuturesClose}
	cases := []struct {
		name       string
		asOf       string
		wantStatus string
		wantAmount string
		wantRev    string
	}{
		{"修订前返回首版", "2027-03-30T15:30:00+08:00", marketmodel.StatusAvailable, "2450.00", "close-20270330-r1"},
		{"修订后返回新版", "2027-03-30T16:30:00+08:00", marketmodel.StatusAvailable, "2460.00", "close-20270330-r2"},
		{"尚无已可得报价时缺价", "2027-03-30T14:00:00+08:00", marketmodel.StatusMissing, "", ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			result, err := adapter.QueryQuotes(context.Background(), queryAt(t, "2027-03-30", tt.asOf, []marketmodel.QueryItem{item}))
			if err != nil {
				t.Fatalf("查询不应失败: %v", err)
			}
			quote := result.Quotes[0]
			if quote.Status != tt.wantStatus || quote.Amount != tt.wantAmount || quote.Revision != tt.wantRev {
				t.Fatalf("状态/金额/修订应为 %s/%s/%s，实际 %+v", tt.wantStatus, tt.wantAmount, tt.wantRev, quote)
			}
		})
	}
}

// TestFixture_MissingAndUnmappable 核对缺价、地区不匹配与无法映射状态。
func TestFixture_MissingAndUnmappable(t *testing.T) {
	adapter := fixture.New()
	items := []marketmodel.QueryItem{
		{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, Region: "黑龙江", QuoteBasis: "含税到厂"},
		{Instrument: "C9999", PriceType: marketmodel.PriceTypeFuturesClose},
		{Instrument: "C2705", PriceType: marketmodel.PriceTypeSpotQuote, Region: "吉林"},
	}
	result, err := adapter.QueryQuotes(context.Background(), queryAt(t, "2027-03-01", "2027-03-01T16:00:00+08:00", items))
	if err != nil {
		t.Fatalf("查询不应失败: %v", err)
	}
	if result.Quotes[0].Status != marketmodel.StatusMissing || result.Quotes[0].StatusReason != marketmodel.ReasonNoQuote {
		t.Fatalf("未覆盖地区应缺价，实际 %+v", result.Quotes[0])
	}
	for _, index := range []int{1, 2} {
		quote := result.Quotes[index]
		if quote.Status != marketmodel.StatusUnmappable || quote.StatusReason != marketmodel.ReasonInstrumentUnmapped {
			t.Fatalf("第 %d 项应无法映射，实际 %+v", index, quote)
		}
	}
}

// TestFixture_DeriveBusinessDateFromAsOf 核对只给查询时点时按东八区推导业务日期。
func TestFixture_DeriveBusinessDateFromAsOf(t *testing.T) {
	adapter := fixture.New()
	item := marketmodel.QueryItem{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, Region: "吉林", QuoteBasis: "含税到厂"}
	cases := []struct {
		name       string
		asOf       string
		wantStatus string
		wantAmount string
	}{
		{"东八区时点", "2027-03-01T15:10:00+08:00", marketmodel.StatusAvailable, "2380.00"},
		{"调用方日期晚于业务日", "2027-03-02T01:00:00+10:00", marketmodel.StatusAvailable, "2380.00"},
		{"调用方日期早于业务日", "2027-02-28T23:00:00-10:00", marketmodel.StatusAvailable, "2380.00"},
		{"东八区尚无已可得报价", "2027-02-28T23:30:00-05:00", marketmodel.StatusMissing, ""},
		{"东八区下一业务日无报价", "2027-03-01T23:30:00-05:00", marketmodel.StatusMissing, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			result, err := adapter.QueryQuotes(context.Background(), queryAt(t, "", tt.asOf, []marketmodel.QueryItem{item}))
			if err != nil {
				t.Fatalf("查询不应失败: %v", err)
			}
			quote := result.Quotes[0]
			if quote.Status != tt.wantStatus || quote.Amount != tt.wantAmount {
				t.Fatalf("状态/金额应为 %s/%s，实际 %+v", tt.wantStatus, tt.wantAmount, quote)
			}
		})
	}
}
