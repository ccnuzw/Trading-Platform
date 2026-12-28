// Package market_test 覆盖行情查询服务的校验、状态归一化、时效、缓存回退与错误翻译。
package market_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	market "github.com/ccnuzw/trading-platform/internal/service/market"
)

// stubProvider 是可编程的供应商适配器替身。
type stubProvider struct {
	queries []marketmodel.ProviderQuery
	handler func(ctx context.Context, query marketmodel.ProviderQuery) (marketmodel.ProviderResult, error)
}

// QueryQuotes 记录查询参数并调用测试提供的处理函数。
func (p *stubProvider) QueryQuotes(ctx context.Context, query marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	p.queries = append(p.queries, query)
	return p.handler(ctx, query)
}

// mustTime 解析 RFC 3339 时间。
func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("解析时间 %s 失败: %v", value, err)
	}
	return parsed
}

// testClock 是测试固定时钟。
func testClock(t *testing.T) func() time.Time {
	t.Helper()
	fixed := mustTime(t, "2027-03-01T16:10:00+08:00")
	return func() time.Time { return fixed }
}

// newService 构造只有一个来源的行情服务。
func newService(provider market.Provider, maxAge, timeout time.Duration, clock func() time.Time) *market.Service {
	return market.NewService([]market.Source{{
		ID:       "local-corn",
		Name:     "本地固定响应",
		Adapter:  "fixture",
		MaxAge:   maxAge,
		Timeout:  timeout,
		Provider: provider,
	}}, clock)
}

// spotQuery 构造一项现货报价查询请求。
func spotQuery(asOf string) marketmodel.QueryRequest {
	return marketmodel.QueryRequest{
		DataSourceID: "local-corn",
		AsOf:         asOf,
		BusinessDate: "2027-03-01",
		Items: []marketmodel.QueryItem{{
			Instrument: "corn",
			PriceType:  marketmodel.PriceTypeSpotQuote,
			Region:     "吉林",
			QuoteBasis: "含税到厂",
		}},
	}
}

// availableQuote 构造适配器返回的可用现货报价。
func availableQuote() marketmodel.ProviderQuote {
	return marketmodel.ProviderQuote{
		QueryIndex:      0,
		Status:          marketmodel.StatusAvailable,
		Amount:          "2380.00",
		Currency:        "CNY",
		Unit:            "元/吨",
		ProviderSymbol:  "CORN-JL-DELIVERED",
		ProviderQuoteID: "q-1",
		ObservedAt:      time.Date(2027, 3, 1, 14, 30, 0, 0, time.FixedZone("CST", 8*60*60)),
		AvailableAt:     time.Date(2027, 3, 1, 14, 35, 0, 0, time.FixedZone("CST", 8*60*60)),
		Revision:        "spot-20270301-r1",
	}
}

// wantErrCode 断言错误是带指定业务码的错误。
func wantErrCode(t *testing.T, err error, code int) {
	t.Helper()
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != code {
		t.Fatalf("应返回业务错误 %d，实际 %v", code, err)
	}
}

// TestService_Sources 核对来源列表顺序与字段。
func TestService_Sources(t *testing.T) {
	svc := market.NewService([]market.Source{
		{ID: "b", Name: "来源B", Adapter: "fixture", Provider: &stubProvider{}},
		{ID: "a", Name: "来源A", Adapter: "fixture", Provider: &stubProvider{}},
		{ID: "", Name: "无效", Adapter: "fixture", Provider: &stubProvider{}},
	}, nil)
	sources := svc.Sources()
	if len(sources) != 2 || sources[0].ID != "b" || sources[1].ID != "a" {
		t.Fatalf("来源应按配置顺序返回 b、a，实际 %+v", sources)
	}
}

// TestService_QueryQuotes_AvailableMetadata 核对可用报价的标准化、接收时间与元数据保留。
func TestService_QueryQuotes_AvailableMetadata(t *testing.T) {
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{availableQuote()}}, nil
	}}
	svc := newService(provider, 24*time.Hour, time.Second, testClock(t))
	result, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
	if err != nil {
		t.Fatalf("查询不应失败: %v", err)
	}
	if result.DataSourceID != "local-corn" || result.SourceName != "本地固定响应" {
		t.Fatalf("结果应保留来源，实际 %+v", result)
	}
	if result.AsOf != "2027-03-01T16:00:00+08:00" || result.BusinessDate != "2027-03-01" {
		t.Fatalf("应回显查询时间与业务日期，实际 %+v", result)
	}
	quote := result.Quotes[0]
	if quote.Status != marketmodel.StatusAvailable || quote.Amount != "2380.00" {
		t.Fatalf("报价应为 available 2380.00，实际 %+v", quote)
	}
	if quote.ReceivedAt != "2027-03-01T16:10:00+08:00" {
		t.Fatalf("接收时间应取服务时钟，实际 %s", quote.ReceivedAt)
	}
	if quote.Revision != "spot-20270301-r1" || quote.ProviderQuoteID != "q-1" {
		t.Fatalf("应保留修订与报价标识，实际 %+v", quote)
	}
	if provider.queries[0].AsOf.IsZero() || provider.queries[0].BusinessDate != "2027-03-01" {
		t.Fatalf("适配器应收到解析后的查询时间，实际 %+v", provider.queries[0])
	}
}

// TestService_QueryQuotes_AsOfOnlyBusinessDateUsesBusinessZone 核对仅给查询时点时按东八区推导并回显业务日期。
func TestService_QueryQuotes_AsOfOnlyBusinessDateUsesBusinessZone(t *testing.T) {
	cases := []struct {
		name string
		asOf string
		want string
	}{
		{"东八区时点", "2027-03-01T15:10:00+08:00", "2027-03-01"},
		{"调用方日期晚于业务日", "2027-03-02T01:00:00+10:00", "2027-03-01"},
		{"调用方日期早于业务日", "2027-02-28T23:00:00-10:00", "2027-03-01"},
		{"调用方跨午夜到下一业务日", "2027-03-01T23:30:00-05:00", "2027-03-02"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
				return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{availableQuote()}}, nil
			}}
			svc := newService(provider, 24*time.Hour, time.Second, testClock(t))
			req := spotQuery(tt.asOf)
			req.BusinessDate = ""
			result, err := svc.QueryQuotes(context.Background(), req)
			if err != nil {
				t.Fatalf("查询不应失败: %v", err)
			}
			if result.BusinessDate != tt.want {
				t.Fatalf("结果业务日期应为 %s，实际 %q", tt.want, result.BusinessDate)
			}
			if result.AsOf != tt.asOf {
				t.Fatalf("结果查询时点应回显 %s，实际 %q", tt.asOf, result.AsOf)
			}
			if got := provider.queries[0].BusinessDate; got != tt.want {
				t.Fatalf("适配器收到的业务日期应为 %s，实际 %q", tt.want, got)
			}
		})
	}
}

// TestService_QueryQuotes_CacheFallbackStaysWithinBusinessDate 核对缓存回退按东八区业务日隔离，不跨业务日串价。
func TestService_QueryQuotes_CacheFallbackStaysWithinBusinessDate(t *testing.T) {
	quote := availableQuote()
	quote.Amount = "2470.00"
	quote.ProviderQuoteID = "q-2"
	quote.Revision = "spot-20270302-r1"
	quote.ObservedAt = mustTime(t, "2027-03-02T09:00:00+08:00")
	quote.AvailableAt = mustTime(t, "2027-03-02T09:05:00+08:00")
	failing := false
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		if failing {
			return marketmodel.ProviderResult{}, &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorTimeout}
		}
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{quote}}, nil
	}}
	clock := func() time.Time { return mustTime(t, "2027-03-02T12:30:00+08:00") }
	svc := newService(provider, 24*time.Hour, time.Second, clock)

	// 调用方时区日期为 2027-03-01，东八区业务日为 2027-03-02。
	asOfOnly := spotQuery("2027-03-01T23:30:00-05:00")
	asOfOnly.BusinessDate = ""
	first, err := svc.QueryQuotes(context.Background(), asOfOnly)
	if err != nil {
		t.Fatalf("首次查询不应失败: %v", err)
	}
	if first.BusinessDate != "2027-03-02" || first.Quotes[0].Amount != "2470.00" {
		t.Fatalf("应按东八区业务日 2027-03-02 返回报价，实际 %+v", first)
	}

	failing = true
	prevDay := spotQuery("")
	prevDay.BusinessDate = "2027-03-01"
	if _, err := svc.QueryQuotes(context.Background(), prevDay); err == nil {
		t.Fatalf("前一业务日不应命中 2027-03-02 缓存")
	} else {
		wantErrCode(t, err, errcode.ErrMarketTimeout.Code)
	}

	sameDay := spotQuery("2027-03-02T12:30:00+08:00")
	sameDay.BusinessDate = ""
	fallback, err := svc.QueryQuotes(context.Background(), sameDay)
	if err != nil {
		t.Fatalf("同一业务日应命中缓存: %v", err)
	}
	if fallback.BusinessDate != "2027-03-02" || fallback.Quotes[0].Status != marketmodel.StatusStale ||
		!fallback.Quotes[0].FromCache || fallback.Quotes[0].Amount != "2470.00" {
		t.Fatalf("同一业务日应返回缓存报价，实际 %+v", fallback)
	}
}

// TestService_QueryQuotes_StaleAndNotYetAvailable 核对时效过期与查询时点尚不可得。
func TestService_QueryQuotes_StaleAndNotYetAvailable(t *testing.T) {
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{availableQuote()}}, nil
	}}
	svc := newService(provider, 24*time.Hour, time.Second, testClock(t))

	staleResult, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-02T15:00:00+08:00"))
	if err != nil {
		t.Fatalf("过期报价不应返回错误: %v", err)
	}
	stale := staleResult.Quotes[0]
	if stale.Status != marketmodel.StatusStale || stale.StatusReason != marketmodel.ReasonQuoteExpired {
		t.Fatalf("超过 24 小时应标记 stale，实际 %+v", stale)
	}
	if stale.Amount != "2380.00" {
		t.Fatalf("过期报价仍保留金额供用户选用，实际 %+v", stale)
	}

	earlyResult, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T14:00:00+08:00"))
	if err != nil {
		t.Fatalf("查询时点早于可得时间不应返回服务错误: %v", err)
	}
	early := earlyResult.Quotes[0]
	if early.Status != marketmodel.StatusMissing || early.StatusReason != marketmodel.ReasonNotYetAvailable {
		t.Fatalf("查询时点尚不可得应标记 missing，实际 %+v", early)
	}
	if early.Amount != "" {
		t.Fatalf("不可得报价不应返回金额，实际 %+v", early)
	}
}

// TestService_QueryQuotes_BusinessDateUsesCurrentTimeForStaleness verifies business-date-only requests still apply the source age limit.
func TestService_QueryQuotes_BusinessDateUsesCurrentTimeForStaleness(t *testing.T) {
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{availableQuote()}}, nil
	}}
	svc := newService(provider, time.Hour, time.Second, testClock(t))
	result, err := svc.QueryQuotes(context.Background(), spotQuery(""))
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Quotes[0].Status; got != marketmodel.StatusStale {
		t.Fatalf("business_date-only request must mark old quote stale, got %s", got)
	}
}

// TestService_QueryQuotes_PassThroughStatuses 核对缺价、无法映射与无效报价的归一化。
func TestService_QueryQuotes_PassThroughStatuses(t *testing.T) {
	cases := []struct {
		name       string
		quote      marketmodel.ProviderQuote
		wantStatus string
		wantReason string
	}{
		{
			name:       "上游缺价",
			quote:      marketmodel.ProviderQuote{QueryIndex: 0, Status: marketmodel.StatusMissing, StatusReason: marketmodel.ReasonNoQuote, Message: "没有报价"},
			wantStatus: marketmodel.StatusMissing,
			wantReason: marketmodel.ReasonNoQuote,
		},
		{
			name:       "合约无法映射",
			quote:      marketmodel.ProviderQuote{QueryIndex: 0, Status: marketmodel.StatusUnmappable, StatusReason: marketmodel.ReasonInstrumentUnmapped},
			wantStatus: marketmodel.StatusUnmappable,
			wantReason: marketmodel.ReasonInstrumentUnmapped,
		},
		{
			name:       "币种不支持",
			quote:      withQuote(func(q *marketmodel.ProviderQuote) { q.Currency = "USD" }),
			wantStatus: marketmodel.StatusUnmappable,
			wantReason: marketmodel.ReasonCurrencyUnsupported,
		},
		{
			name:       "单位不支持",
			quote:      withQuote(func(q *marketmodel.ProviderQuote) { q.Unit = "分/千克" }),
			wantStatus: marketmodel.StatusUnmappable,
			wantReason: marketmodel.ReasonUnitUnsupported,
		},
		{
			name:       "金额非正",
			quote:      withQuote(func(q *marketmodel.ProviderQuote) { q.Amount = "0" }),
			wantStatus: marketmodel.StatusUnmappable,
			wantReason: marketmodel.ReasonInvalidQuote,
		},
		{
			name:       "缺少观测时间",
			quote:      withQuote(func(q *marketmodel.ProviderQuote) { q.ObservedAt = time.Time{} }),
			wantStatus: marketmodel.StatusUnmappable,
			wantReason: marketmodel.ReasonInvalidQuote,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
				return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{tt.quote}}, nil
			}}
			svc := newService(provider, 24*time.Hour, time.Second, testClock(t))
			result, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
			if err != nil {
				t.Fatalf("查询不应失败: %v", err)
			}
			quote := result.Quotes[0]
			if quote.Status != tt.wantStatus || quote.StatusReason != tt.wantReason {
				t.Fatalf("应为 %s/%s，实际 %+v", tt.wantStatus, tt.wantReason, quote)
			}
			if quote.Amount != "" {
				t.Fatalf("不可用报价不应带金额，实际 %+v", quote)
			}
		})
	}
}

// withQuote 基于可用报价副本修改字段。
func withQuote(change func(*marketmodel.ProviderQuote)) marketmodel.ProviderQuote {
	quote := availableQuote()
	change(&quote)
	return quote
}

// TestService_QueryQuotes_Validation 核对请求校验错误。
func TestService_QueryQuotes_Validation(t *testing.T) {
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		return marketmodel.ProviderResult{}, nil
	}}
	svc := newService(provider, time.Hour, time.Second, testClock(t))
	manyItems := make([]marketmodel.QueryItem, market.MaxQueryItems+1)
	for index := range manyItems {
		manyItems[index] = marketmodel.QueryItem{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, Region: "吉林"}
	}
	cases := []struct {
		name string
		req  marketmodel.QueryRequest
	}{
		{"来源不存在", marketmodel.QueryRequest{DataSourceID: "missing", BusinessDate: "2027-03-01", Items: spotQuery("").Items}},
		{"缺少查询项", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01"}},
		{"查询项超限", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01", Items: manyItems}},
		{"缺少合约标识", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01", Items: []marketmodel.QueryItem{{PriceType: marketmodel.PriceTypeFuturesClose}}}},
		{"价格类型不支持", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01", Items: []marketmodel.QueryItem{{Instrument: "C2705", PriceType: "bad"}}}},
		{"现货缺少地区", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01", Items: []marketmodel.QueryItem{{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, QuoteBasis: "含税到厂"}}}},
		{"现货缺少报价口径", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027-03-01", Items: []marketmodel.QueryItem{{Instrument: "corn", PriceType: marketmodel.PriceTypeSpotQuote, Region: "吉林"}}}},
		{"缺少时间条件", marketmodel.QueryRequest{DataSourceID: "local-corn", Items: spotQuery("").Items}},
		{"业务日期格式错误", marketmodel.QueryRequest{DataSourceID: "local-corn", BusinessDate: "2027/03/01", Items: spotQuery("").Items}},
		{"查询时点格式错误", marketmodel.QueryRequest{DataSourceID: "local-corn", AsOf: "2027-03-01 16:00:00", Items: spotQuery("").Items}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.QueryQuotes(context.Background(), tt.req)
			wantErrCode(t, err, errcode.ErrBadRequest.Code)
		})
	}
	if len(provider.queries) != 0 {
		t.Fatalf("校验失败时不应调用适配器，实际调用 %d 次", len(provider.queries))
	}
}

// TestService_QueryQuotes_ProviderErrors 核对超时、限流与上游不可用的错误翻译。
func TestService_QueryQuotes_ProviderErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
	}{
		{"超时", &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorTimeout}, errcode.ErrMarketTimeout.Code},
		{"限流", &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorRateLimited}, errcode.ErrMarketRateLimited.Code},
		{"上游不可用", &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorUpstreamUnavailable}, errcode.ErrMarketUpstreamUnavailable.Code},
		{"响应无法解析", &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorBadResponse}, errcode.ErrMarketUpstreamUnavailable.Code},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
				return marketmodel.ProviderResult{}, tt.err
			}}
			svc := newService(provider, time.Hour, time.Second, testClock(t))
			_, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
			wantErrCode(t, err, tt.wantCode)
		})
	}
}

// TestService_QueryQuotes_TimeoutAndCanceled 核对上下文超时与调用方取消。
func TestService_QueryQuotes_TimeoutAndCanceled(t *testing.T) {
	blocking := &stubProvider{handler: func(ctx context.Context, _ marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		<-ctx.Done()
		return marketmodel.ProviderResult{}, ctx.Err()
	}}
	svc := newService(blocking, time.Hour, 10*time.Millisecond, testClock(t))
	_, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
	wantErrCode(t, err, errcode.ErrMarketTimeout.Code)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.QueryQuotes(ctx, spotQuery("2027-03-01T16:00:00+08:00"))
	wantErrCode(t, err, errcode.ErrMarketCanceled.Code)
}

// TestService_QueryQuotes_CacheFallback 核对上游失败时返回最近成功报价并保留原始时间。
func TestService_QueryQuotes_CacheFallback(t *testing.T) {
	fixed := mustTime(t, "2027-03-01T16:10:00+08:00")
	clock := func() time.Time { return fixed }
	failing := false
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		if failing {
			return marketmodel.ProviderResult{}, &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorTimeout}
		}
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{availableQuote()}}, nil
	}}
	svc := newService(provider, 24*time.Hour, time.Second, clock)
	if _, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00")); err != nil {
		t.Fatalf("首次查询不应失败: %v", err)
	}

	failing = true
	req := spotQuery("2027-03-01T17:00:00+08:00")
	req.Items = append(req.Items, marketmodel.QueryItem{Instrument: "C2705", PriceType: marketmodel.PriceTypeFuturesClose})
	result, err := svc.QueryQuotes(context.Background(), req)
	if err != nil {
		t.Fatalf("有缓存时不应返回错误: %v", err)
	}
	if result.FallbackReason != "timeout" {
		t.Fatalf("结果应标明回退原因 timeout，实际 %+v", result)
	}
	cached := result.Quotes[0]
	if cached.Status != marketmodel.StatusStale || !cached.FromCache || cached.FallbackReason != "timeout" {
		t.Fatalf("应返回缓存的过期报价，实际 %+v", cached)
	}
	if cached.Amount != "2380.00" || cached.ReceivedAt != "2027-03-01T16:10:00+08:00" {
		t.Fatalf("缓存应保留金额与原始接收时间，实际 %+v", cached)
	}
	uncached := result.Quotes[1]
	if uncached.Status != marketmodel.StatusMissing || uncached.StatusReason != marketmodel.ReasonUpstreamUnavailable {
		t.Fatalf("无缓存项应标记上游不可用，实际 %+v", uncached)
	}

	noCacheSvc := newService(provider, 24*time.Hour, time.Second, clock)
	_, err = noCacheSvc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
	wantErrCode(t, err, errcode.ErrMarketTimeout.Code)
}

// TestService_QueryQuotes_RevisionRefreshesCache 核对修订报价进入新结果并刷新缓存。
func TestService_QueryQuotes_RevisionRefreshesCache(t *testing.T) {
	revision := "r1"
	failing := false
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		if failing {
			return marketmodel.ProviderResult{}, &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorUpstreamUnavailable}
		}
		quote := availableQuote()
		quote.Revision = revision
		if revision == "r2" {
			quote.Amount = "2390.00"
		}
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{quote}}, nil
	}}
	svc := newService(provider, 24*time.Hour, time.Second, testClock(t))
	first, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
	if err != nil || first.Quotes[0].Revision != "r1" {
		t.Fatalf("首版应为 r1，实际 %+v %v", first, err)
	}
	revision = "r2"
	second, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:05:00+08:00"))
	if err != nil || second.Quotes[0].Revision != "r2" || second.Quotes[0].Amount != "2390.00" {
		t.Fatalf("修订后应返回 r2 2390.00，实际 %+v %v", second, err)
	}
	failing = true
	fallback, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:10:00+08:00"))
	if err != nil || fallback.Quotes[0].Revision != "r2" || fallback.Quotes[0].Amount != "2390.00" {
		t.Fatalf("缓存应更新为 r2，实际 %+v %v", fallback, err)
	}
}

// TestService_QueryQuotes_CacheFallbackHonorsHistoricalAvailability ensures a future revision is never returned for an earlier as_of.
func TestService_QueryQuotes_CacheFallbackHonorsHistoricalAvailability(t *testing.T) {
	revision := "r1"
	failing := false
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		if failing {
			return marketmodel.ProviderResult{}, &marketmodel.ProviderError{Kind: marketmodel.ProviderErrorTimeout}
		}
		quote := availableQuote()
		quote.Revision = revision
		if revision == "r2" {
			quote.Amount = "2390.00"
			quote.AvailableAt = mustTime(t, "2027-03-01T16:00:00+08:00")
			quote.ObservedAt = mustTime(t, "2027-03-01T15:55:00+08:00")
		}
		return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{quote}}, nil
	}}
	svc := newService(provider, 24*time.Hour, time.Second, testClock(t))
	if _, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T15:00:00+08:00")); err != nil {
		t.Fatal(err)
	}
	revision = "r2"
	if _, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:05:00+08:00")); err != nil {
		t.Fatal(err)
	}
	failing = true
	result, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T15:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Quotes[0].Revision; got != "r1" {
		t.Fatalf("historical fallback returned future revision %q", got)
	}
	if got := result.Quotes[0].Amount; got != "2380.00" {
		t.Fatalf("historical fallback should select r1 amount, got %s", got)
	}
}

// TestService_QueryQuotes_MissingProviderItem 核对适配器未返回某项时标记缺价。
func TestService_QueryQuotes_MissingProviderItem(t *testing.T) {
	provider := &stubProvider{handler: func(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
		return marketmodel.ProviderResult{}, nil
	}}
	svc := newService(provider, time.Hour, time.Second, testClock(t))
	result, err := svc.QueryQuotes(context.Background(), spotQuery("2027-03-01T16:00:00+08:00"))
	if err != nil {
		t.Fatalf("查询不应失败: %v", err)
	}
	quote := result.Quotes[0]
	if quote.Status != marketmodel.StatusMissing || quote.StatusReason != marketmodel.ReasonNoQuote {
		t.Fatalf("未返回项应标记缺价，实际 %+v", quote)
	}
	if fmt.Sprint(provider.queries[0].Items) == "" {
		t.Fatalf("适配器应收到查询项")
	}
}
