// Package handler_test 覆盖行情接口的鉴权、成功响应、参数错误与供应商错误映射。
package handler_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/trading-platform/internal/config"
	"github.com/ccnuzw/trading-platform/internal/market/fixture"
	"github.com/ccnuzw/trading-platform/internal/model"
	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	"github.com/ccnuzw/trading-platform/internal/router"
	"github.com/ccnuzw/trading-platform/internal/service"
	market "github.com/ccnuzw/trading-platform/internal/service/market"
)

// errorProvider 是固定返回指定错误的行情适配器替身。
type errorProvider struct {
	err error
}

// QueryQuotes 返回预设错误。
func (p *errorProvider) QueryQuotes(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	return marketmodel.ProviderResult{}, p.err
}

// marketFixedClock 是行情接口测试使用的固定时钟。
func marketFixedClock() time.Time {
	return time.Date(2027, 3, 1, 16, 10, 0, 0, time.FixedZone("CST", 8*60*60))
}

// marketEngine 按真实 router 注册行情接口，来源使用指定的适配器。
func marketEngine(provider market.Provider) *gin.Engine {
	svc := market.NewService([]market.Source{{
		ID:       "local-corn",
		Name:     "本地固定响应",
		Adapter:  "fixture",
		MaxAge:   24 * time.Hour,
		Timeout:  time.Second,
		Provider: provider,
	}}, marketFixedClock)
	opts := service.AuthOptions{Secret: authTestSecret, TTL: time.Hour, Issuer: "trading-platform"}
	return router.New(router.Deps{
		Logger: slog.Default(),
		Config: &config.Config{
			Server: config.Server{Mode: "release"},
			Auth:   config.Auth{Secret: authTestSecret, Issuer: "trading-platform"},
		},
		Auth:      service.NewAuthService(nil, nil, opts),
		Market:    svc,
		AuthStore: &stateStore{role: model.RoleUser, version: 1, status: model.UserStatusActive},
	})
}

// marketSourcesResponse 是来源列表响应的可断言部分。
type marketSourcesResponse struct {
	Code int `json:"code"`
	Data struct {
		Sources []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Adapter string `json:"adapter"`
		} `json:"sources"`
	} `json:"data"`
}

// marketQuotesResponse 是报价查询响应的可断言部分。
type marketQuotesResponse struct {
	Code int `json:"code"`
	Data struct {
		DataSourceID   string `json:"data_source_id"`
		SourceName     string `json:"source_name"`
		AsOf           string `json:"as_of"`
		BusinessDate   string `json:"business_date"`
		FallbackReason string `json:"fallback_reason"`
		Quotes         []struct {
			QueryIndex    int    `json:"query_index"`
			Instrument    string `json:"instrument"`
			Status        string `json:"status"`
			StatusReason  string `json:"status_reason"`
			Amount        string `json:"amount"`
			Currency      string `json:"currency"`
			Unit          string `json:"unit"`
			Revision      string `json:"revision"`
			ReceivedAt    string `json:"received_at"`
			ProviderQuote string `json:"provider_quote_id"`
		} `json:"quotes"`
	} `json:"data"`
}

// marketQuotesBody 是行情查询请求体。
const marketQuotesBody = `{
	"data_source_id": "local-corn",
	"as_of": "2027-03-01T16:00:00+08:00",
	"business_date": "2027-03-01",
	"items": [
		{"instrument":"corn","price_type":"spot_quote","region":"吉林","quote_basis":"含税到厂"},
		{"instrument":"C2705","price_type":"futures_close"},
		{"instrument":"C9999","price_type":"futures_close"}
	]
}`

// TestMarketRoutes_RequireAuth 确认行情接口都需要登录。
func TestMarketRoutes_RequireAuth(t *testing.T) {
	engine := marketEngine(fixture.New())
	rec := doJSON(engine, http.MethodGet, "/api/v1/market/sources", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("来源接口未登录应 401，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrUnauthorized.Code)

	rec = doJSON(engine, http.MethodPost, "/api/v1/market/quotes", marketQuotesBody, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("查询接口未登录应 401，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrUnauthorized.Code)
}

// TestMarketHandler_Sources 核对来源列表接口的成功响应。
func TestMarketHandler_Sources(t *testing.T) {
	engine := marketEngine(fixture.New())
	rec := doJSON(engine, http.MethodGet, "/api/v1/market/sources", "",
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusOK {
		t.Fatalf("来源接口应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body marketSourcesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if len(body.Data.Sources) != 1 || body.Data.Sources[0].ID != "local-corn" {
		t.Fatalf("应返回 local-corn 来源，实际 %+v", body.Data.Sources)
	}
}

// TestMarketHandler_Quotes 核对报价查询接口的成功响应与状态字段。
func TestMarketHandler_Quotes(t *testing.T) {
	engine := marketEngine(fixture.New())
	rec := doJSON(engine, http.MethodPost, "/api/v1/market/quotes", marketQuotesBody,
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusOK {
		t.Fatalf("查询接口应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body marketQuotesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Data.DataSourceID != "local-corn" || len(body.Data.Quotes) != 3 {
		t.Fatalf("应返回 3 项报价，实际 %+v", body.Data)
	}
	spot := body.Data.Quotes[0]
	if spot.Status != "available" || spot.Amount != "2380.00" || spot.Unit != "元/吨" || spot.Currency != "CNY" {
		t.Fatalf("现货报价应转换为 2380.00 元/吨，实际 %+v", spot)
	}
	if spot.ReceivedAt != "2027-03-01T16:10:00+08:00" || spot.Revision != "spot-20270301-r1" {
		t.Fatalf("应带接收时间与修订标识，实际 %+v", spot)
	}
	if body.Data.Quotes[1].Amount != "2300.00" {
		t.Fatalf("期货收盘价应为 2300.00，实际 %+v", body.Data.Quotes[1])
	}
	unmappable := body.Data.Quotes[2]
	if unmappable.Status != "unmappable" || unmappable.StatusReason != "instrument_unmapped" || unmappable.Amount != "" {
		t.Fatalf("未知合约应无法映射且无金额，实际 %+v", unmappable)
	}
}

// TestMarketHandler_BadRequests 核对参数错误的 HTTP 行为。
func TestMarketHandler_BadRequests(t *testing.T) {
	engine := marketEngine(fixture.New())
	token := signAs(t, 1, model.RoleUser)
	bodies := []string{
		`{"data_source_id":`,
		`{"data_source_id":"missing","business_date":"2027-03-01","items":[{"instrument":"C2705","price_type":"futures_close"}]}`,
		`{"data_source_id":"local-corn","business_date":"2027-03-01","items":[]}`,
	}
	for _, body := range bodies {
		rec := doJSON(engine, http.MethodPost, "/api/v1/market/quotes", body, bearer(token))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("请求体 %s 应 400，实际 %d：%s", body, rec.Code, rec.Body.String())
		}
		wantBizCode(t, rec, errcode.ErrBadRequest.Code)
	}
}

// TestMarketHandler_ProviderErrors 核对供应商错误按服务错误返回。
func TestMarketHandler_ProviderErrors(t *testing.T) {
	cases := []struct {
		name     string
		kind     marketmodel.ProviderErrorKind
		wantHTTP int
		wantCode int
	}{
		{"超时", marketmodel.ProviderErrorTimeout, http.StatusServiceUnavailable, errcode.ErrMarketTimeout.Code},
		{"限流", marketmodel.ProviderErrorRateLimited, http.StatusServiceUnavailable, errcode.ErrMarketRateLimited.Code},
		{"上游不可用", marketmodel.ProviderErrorUpstreamUnavailable, http.StatusServiceUnavailable, errcode.ErrMarketUpstreamUnavailable.Code},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			engine := marketEngine(&errorProvider{err: &marketmodel.ProviderError{Kind: tt.kind}})
			rec := doJSON(engine, http.MethodPost, "/api/v1/market/quotes", marketQuotesBody,
				bearer(signAs(t, 1, model.RoleUser)))
			if rec.Code != tt.wantHTTP {
				t.Fatalf("应返回 %d，实际 %d：%s", tt.wantHTTP, rec.Code, rec.Body.String())
			}
			wantBizCode(t, rec, tt.wantCode)
		})
	}
}
