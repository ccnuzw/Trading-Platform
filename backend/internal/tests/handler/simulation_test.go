// Package handler_test 覆盖推演接口的鉴权、参数错误、错误引用与超限。
package handler_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/trading-platform/internal/config"
	"github.com/ccnuzw/trading-platform/internal/model"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	"github.com/ccnuzw/trading-platform/internal/router"
	"github.com/ccnuzw/trading-platform/internal/service"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

// simulationEngine 按真实 router 注册推演接口，鉴权走真实中间件。
func simulationEngine() *gin.Engine {
	opts := service.AuthOptions{Secret: authTestSecret, TTL: time.Hour, Issuer: "trading-platform"}
	return router.New(router.Deps{
		Logger: slog.Default(),
		Config: &config.Config{
			Server: config.Server{Mode: "release"},
			Auth:   config.Auth{Secret: authTestSecret, Issuer: "trading-platform"},
		},
		Auth:       service.NewAuthService(nil, nil, opts),
		Simulation: simulation.NewService(),
		AuthStore:  &stateStore{role: model.RoleUser, version: 1, status: model.UserStatusActive},
	})
}

// 请求体里的公共片段：手算样例的初始状态。
const simulationStateJSON = `{
	"start_date": "2027-03-01",
	"pricing_start_date": "2027-03-01",
	"pricing_deadline": "2027-03-30",
	"delivery_deadline": "2027-04-30",
	"sale_tons": 10000,
	"contract_basis": "30.00",
	"purchased_tons": 3000,
	"purchased_unit_cost": "2350.00",
	"spot_start": {"amount":"2380.00","business_date":"2027-03-01","price_type":"spot_reference","usage":"reference","source":"example"},
	"futures_start": {"amount":"2300.00","business_date":"2027-03-01","price_type":"futures_reference","usage":"reference","source":"example"},
	"futures_contract_code": "C2705",
	"contract_multiplier": 10
}`

// simulationRunJSON 是手算样例的完整运行请求，按设计文档的字段名书写。
const simulationRunJSON = `{
	"schema_version": 1,
	"draft_revision": 7,
	"case_type": "corn_basis_sale",
	"initial_state": ` + simulationStateJSON + `,
	"scenarios": [
		{
			"id": "rise",
			"name": "上涨",
			"pricing_date": "2027-03-30",
			"future_spot_prices": {"2027-03-30": {"amount":"2470.00","business_date":"2027-03-30","price_type":"spot_reference","usage":"assumption","source":"example"}},
			"pricing_futures": {"amount":"2450.00","business_date":"2027-03-30","price_type":"futures_reference","usage":"assumption","source":"example"}
		},
		{
			"id": "fall",
			"name": "下跌",
			"pricing_date": "2027-03-30",
			"future_spot_prices": {"2027-03-30": {"amount":"2290.00","business_date":"2027-03-30","price_type":"spot_reference","usage":"assumption","source":"example"}},
			"pricing_futures": {"amount":"2150.00","business_date":"2027-03-30","price_type":"futures_reference","usage":"assumption","source":"example"}
		}
	],
	"strategies": [
		{"id":"A","name":"立即采购","purchase_batches":[{"date":"2027-03-01","tons":7000}],"target_hedge_tons":0},
		{"id":"B","name":"分批采购","purchase_batches":[{"date":"2027-03-01","tons":3500},{"date":"2027-03-30","tons":3500}],"target_hedge_tons":3500}
	],
	"baseline_strategy_id": "A",
	"switch_point": {
		"scenario_id": "rise",
		"strategy_a_id": "A",
		"strategy_b_id": "B",
		"purchase_date": "2027-03-30",
		"lower_price": "2100.00",
		"upper_price": "2500.00"
	}
}`

// simulationCandidatesJSON 是样例的候选生成请求。
const simulationCandidatesJSON = `{
	"schema_version": 1,
	"case_type": "corn_basis_sale",
	"initial_state": ` + simulationStateJSON + `,
	"purchase_dates": ["2027-03-01", "2027-03-30"],
	"split": {"early_date":"2027-03-01","late_date":"2027-03-30","early_tons_options":[3500]},
	"hedge_tons_options": [0, 3500]
}`

// simulationScenariosJSON 是样例的情景展开请求。
const simulationScenariosJSON = `{
	"schema_version": 1,
	"case_type": "corn_basis_sale",
	"initial_state": ` + simulationStateJSON + `,
	"base_scenario": {
		"id": "rise",
		"name": "上涨",
		"pricing_date": "2027-03-30",
		"future_spot_prices": {"2027-03-30": {"amount":"2470.00","business_date":"2027-03-30","price_type":"spot_reference","usage":"assumption","source":"example"}},
		"pricing_futures": {"amount":"2450.00","business_date":"2027-03-30","price_type":"futures_reference","usage":"assumption","source":"example"}
	},
	"variations": [
		{"name":"上涨100","changes":[{"field":"future_spot","date":"2027-03-30","delta":"100.00"}]},
		{"name":"下跌100","changes":[{"field":"future_spot","date":"2027-03-30","delta":"-100.00"}]}
	]
}`

// runResponse 是运行响应的可断言部分。
type runResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		RunID             string             `json:"run_id"`
		SnapshotID        string             `json:"snapshot_id"`
		ScenarioResults   []scenarioResult   `json:"scenario_results"`
		StrategySummaries []summaryResult    `json:"strategy_summaries"`
		SwitchPointResult *switchPointResult `json:"switch_point_result"`
	} `json:"data"`
}

// scenarioResult 是一个情景结果的响应形态。
type scenarioResult struct {
	ScenarioID      string   `json:"scenario_id"`
	BestStrategyIDs []string `json:"best_strategy_ids"`
	Entries         []struct {
		StrategyID     string `json:"strategy_id"`
		Status         string `json:"status"`
		Rank           *int   `json:"rank"`
		BaselineStatus string `json:"baseline_status"`
		BaselineDelta  string `json:"baseline_delta"`
		Breakdown      *struct {
			GrossProfit string `json:"gross_profit"`
		} `json:"breakdown"`
	} `json:"entries"`
}

// summaryResult 是一个方案汇总的响应形态。
type summaryResult struct {
	StrategyID       string `json:"strategy_id"`
	MinGrossProfit   string `json:"min_gross_profit"`
	MaxGrossProfit   string `json:"max_gross_profit"`
	GrossProfitRange string `json:"gross_profit_range"`
}

// switchPointResult 是切换点结果的响应形态。
type switchPointResult struct {
	Status          string `json:"status"`
	TiePrice        string `json:"tie_price"`
	BelowStrategyID string `json:"below_strategy_id"`
	AboveStrategyID string `json:"above_strategy_id"`
}

// candidatesResponse 是候选生成响应的可断言部分。
type candidatesResponse struct {
	Code int `json:"code"`
	Data struct {
		Strategies []struct {
			ID              string `json:"id"`
			TargetHedgeTons int    `json:"target_hedge_tons"`
		} `json:"strategies"`
		Scope struct {
			GeneratedCount int `json:"generated_count"`
			CandidateCount int `json:"candidate_count"`
		} `json:"scope"`
	} `json:"data"`
}

// scenariosResponse 是情景展开响应的可断言部分。
type scenariosResponse struct {
	Code int `json:"code"`
	Data struct {
		Scenarios []struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			FutureSpotPrices map[string]struct {
				Amount string `json:"amount"`
				Source string `json:"source"`
			} `json:"future_spot_prices"`
		} `json:"scenarios"`
		AppliedChanges int `json:"applied_changes"`
	} `json:"data"`
}

// TestSimulationRoutes_RequireAuth 确认三个接口都需要登录。
func TestSimulationRoutes_RequireAuth(t *testing.T) {
	engine := simulationEngine()
	paths := []struct {
		path string
		body string
	}{
		{"/api/v1/simulations/candidates", simulationCandidatesJSON},
		{"/api/v1/simulations/scenarios", simulationScenariosJSON},
		{"/api/v1/simulations/runs", simulationRunJSON},
	}
	for _, item := range paths {
		rec := doJSON(engine, http.MethodPost, item.path, item.body, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s 未登录应 401，实际 %d：%s", item.path, rec.Code, rec.Body.String())
		}
		wantBizCode(t, rec, errcode.ErrUnauthorized.Code)
	}
}

// TestSimulationHandler_Run 核对运行接口的成功响应与关键金额。
func TestSimulationHandler_Run(t *testing.T) {
	engine := simulationEngine()
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulations/runs", simulationRunJSON,
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusOK {
		t.Fatalf("运行接口应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body runResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != 0 || body.Data.RunID == "" || body.Data.SnapshotID == "" {
		t.Fatalf("响应应带成功码、运行标识与快照指纹：%+v", body)
	}
	if len(body.Data.ScenarioResults) != 2 {
		t.Fatalf("应返回 2 个情景结果，实际 %d", len(body.Data.ScenarioResults))
	}
	assertRisingScenario(t, body.Data.ScenarioResults[0])
	assertFallingScenario(t, body.Data.ScenarioResults[1])
	assertRunSummaries(t, body)
	assertRunSwitchPoint(t, body.Data.SwitchPointResult)
}

// assertRisingScenario 核对上涨情景的排名、毛利与对照差。
func assertRisingScenario(t *testing.T, rising scenarioResult) {
	t.Helper()
	if len(rising.BestStrategyIDs) != 1 || rising.BestStrategyIDs[0] != "A" {
		t.Fatalf("上涨情景最优应为 A，实际 %v", rising.BestStrategyIDs)
	}
	if len(rising.Entries) != 2 {
		t.Fatalf("上涨情景应返回 2 个组合，实际 %d", len(rising.Entries))
	}
	first := rising.Entries[0]
	if first.StrategyID != "A" || first.Rank == nil || *first.Rank != 1 {
		t.Fatalf("上涨情景首位应为 A 且排名第 1：%+v", first)
	}
	if first.Breakdown == nil || first.Breakdown.GrossProfit != "1090000.00" {
		t.Fatalf("方案 A 在上涨情景的毛利应为 1090000.00，实际 %+v", first.Breakdown)
	}
	if rising.Entries[1].BaselineDelta != "-840000.00" {
		t.Fatalf("方案 B 在上涨情景的对照差应为 -840000.00，实际 %s", rising.Entries[1].BaselineDelta)
	}
}

// assertFallingScenario 核对下跌情景的最优方案。
func assertFallingScenario(t *testing.T, falling scenarioResult) {
	t.Helper()
	if len(falling.BestStrategyIDs) != 1 || falling.BestStrategyIDs[0] != "B" {
		t.Fatalf("下跌情景最优应为 B，实际 %v", falling.BestStrategyIDs)
	}
}

// assertRunSummaries 核对跨情景毛利范围。
func assertRunSummaries(t *testing.T, body runResponse) {
	t.Helper()
	if len(body.Data.StrategySummaries) != 2 {
		t.Fatalf("应返回 2 个方案汇总，实际 %d", len(body.Data.StrategySummaries))
	}
	if body.Data.StrategySummaries[0].GrossProfitRange != "3000000.00" {
		t.Fatalf("方案 A 的毛利差额应为 3000000.00，实际 %s", body.Data.StrategySummaries[0].GrossProfitRange)
	}
}

// assertRunSwitchPoint 核对切换点结果。
func assertRunSwitchPoint(t *testing.T, point *switchPointResult) {
	t.Helper()
	if point == nil || point.Status != "crossing" || point.TiePrice != "2230.00" {
		t.Fatalf("切换点应为 2230.00 的 crossing，实际 %+v", point)
	}
	if point.BelowStrategyID != "B" || point.AboveStrategyID != "A" {
		t.Fatalf("切换点两侧应为低价 B、高价 A，实际 %+v", point)
	}
}

// TestSimulationHandler_Candidates 核对候选生成接口的成功响应。
func TestSimulationHandler_Candidates(t *testing.T) {
	engine := simulationEngine()
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulations/candidates", simulationCandidatesJSON,
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusOK {
		t.Fatalf("候选接口应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body candidatesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if len(body.Data.Strategies) != 6 {
		t.Fatalf("样例应生成 6 个候选，实际 %d", len(body.Data.Strategies))
	}
	if body.Data.Scope.GeneratedCount != 6 || body.Data.Scope.CandidateCount != 6 {
		t.Fatalf("生成范围应记下 6/6，实际 %+v", body.Data.Scope)
	}
	if body.Data.Strategies[5].TargetHedgeTons != 3500 {
		t.Fatalf("最后一个候选的套保档位应为 3500，实际 %d", body.Data.Strategies[5].TargetHedgeTons)
	}
}

// TestSimulationHandler_Scenarios 核对情景展开接口的成功响应。
func TestSimulationHandler_Scenarios(t *testing.T) {
	engine := simulationEngine()
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulations/scenarios", simulationScenariosJSON,
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusOK {
		t.Fatalf("情景接口应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body scenariosResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if len(body.Data.Scenarios) != 2 || body.Data.AppliedChanges != 2 {
		t.Fatalf("应展开 2 个情景、应用 2 项变化，实际 %d/%d", len(body.Data.Scenarios), body.Data.AppliedChanges)
	}
	price := body.Data.Scenarios[0].FutureSpotPrices["2027-03-30"]
	if price.Amount != "2570.00" || price.Source != "manual" {
		t.Fatalf("展开后的价格应为 2570.00 的人工假设，实际 %+v", price)
	}
}

// badRequestCase 是一条测试用例。
type badRequestCase struct {
	name     string
	path     string
	body     string
	wantHTTP int
	wantCode int
}

// badRequestCases 返回本组测试用例。
func badRequestCases() []badRequestCase {
	return []badRequestCase{
		{
			name:     "请求体不是合法 JSON",
			path:     "/api/v1/simulations/runs",
			body:     `{"schema_version":`,
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "空请求体",
			path:     "/api/v1/simulations/runs",
			body:     "",
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "缺少初始状态",
			path:     "/api/v1/simulations/runs",
			body:     `{"schema_version":1,"case_type":"corn_basis_sale","strategies":[{"id":"A","purchase_batches":[],"target_hedge_tons":0}]}`,
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "对照方案引用不存在",
			path:     "/api/v1/simulations/runs",
			body:     strings.Replace(simulationRunJSON, `"baseline_strategy_id": "A"`, `"baseline_strategy_id": "missing"`, 1),
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "切换点方案引用不存在",
			path:     "/api/v1/simulations/runs",
			body:     strings.Replace(simulationRunJSON, `"strategy_b_id": "B"`, `"strategy_b_id": "missing"`, 1),
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "规则版本不可用",
			path:     "/api/v1/simulations/runs",
			body:     strings.Replace(simulationRunJSON, `"schema_version": 1,`, `"schema_version": 1, "rule_version": "corn_basis_sale_v9",`, 1),
			wantHTTP: http.StatusConflict,
			wantCode: errcode.ErrSimulationRuleVersionUnsupported.Code,
		},
		{
			name:     "输入格式版本不可用",
			path:     "/api/v1/simulations/runs",
			body:     strings.Replace(simulationRunJSON, `"schema_version": 1,`, `"schema_version": 9,`, 1),
			wantHTTP: http.StatusConflict,
			wantCode: errcode.ErrSimulationSchemaVersionUnsupported.Code,
		},
		{
			name:     "候选档位超出销售吨数",
			path:     "/api/v1/simulations/candidates",
			body:     strings.Replace(simulationCandidatesJSON, `"hedge_tons_options": [0, 3500]`, `"hedge_tons_options": [0, 99999]`, 1),
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
		{
			name:     "情景变化项日期与点价日不一致",
			path:     "/api/v1/simulations/scenarios",
			body:     strings.Replace(simulationScenariosJSON, `{"field":"future_spot","date":"2027-03-30","delta":"100.00"}`, `{"field":"pricing_futures","date":"2027-03-15","delta":"100.00"}`, 1),
			wantHTTP: http.StatusBadRequest,
			wantCode: errcode.ErrBadRequest.Code,
		},
	}
}

// TestSimulationHandler_BadRequests 覆盖参数错误、错误引用与超限的 HTTP 行为。
func TestSimulationHandler_BadRequests(t *testing.T) {
	engine := simulationEngine()
	token := signAs(t, 1, model.RoleUser)
	for _, tt := range badRequestCases() {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(engine, http.MethodPost, tt.path, tt.body, bearer(token))
			if rec.Code != tt.wantHTTP {
				t.Fatalf("应返回 %d，实际 %d：%s", tt.wantHTTP, rec.Code, rec.Body.String())
			}
			wantBizCode(t, rec, tt.wantCode)
		})
	}
}

// TestSimulationHandler_BudgetExceeded 覆盖情景 × 候选组合数超限的 HTTP 行为。
func TestSimulationHandler_BudgetExceeded(t *testing.T) {
	engine := simulationEngine()
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulations/runs", overBudgetRunJSON(),
		bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限应返回 400，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrSimulationBudgetExceeded.Code)
}

// overBudgetRunJSON 构造情景 × 方案组合数超过上限的运行请求：101 × 21 = 2,121 个组合。
func overBudgetRunJSON() string {
	var b strings.Builder
	b.WriteString(`{"schema_version":1,"case_type":"corn_basis_sale","initial_state":` + simulationStateJSON + `,"scenarios":[`)
	for index := 0; index < 101; index++ {
		if index > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":"s%d","name":"情景%d","pricing_date":"2027-03-30",`+
			`"future_spot_prices":{"2027-03-30":{"amount":"2470.00","business_date":"2027-03-30","price_type":"spot_reference","usage":"assumption","source":"example"}},`+
			`"pricing_futures":{"amount":"2450.00","business_date":"2027-03-30","price_type":"futures_reference","usage":"assumption","source":"example"}}`,
			index, index)
	}
	b.WriteString(`],"strategies":[`)
	for index := 0; index < 21; index++ {
		if index > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":"p%d","name":"方案%d","purchase_batches":[{"date":"2027-03-01","tons":7000}],"target_hedge_tons":%d}`,
			index, index, index*100)
	}
	b.WriteString(`]}`)
	return b.String()
}

// TestSimulationHandler_BodyTooLarge 覆盖请求体字节上限。
func TestSimulationHandler_BodyTooLarge(t *testing.T) {
	engine := simulationEngine()
	body := `{"schema_version":1,"case_type":"corn_basis_sale","pad":"` + strings.Repeat("a", 2<<20) + `"}`
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulations/runs", body, bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超大请求体应返回 400，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrBadRequest.Code)
	if !strings.Contains(rec.Body.String(), "1MB") {
		t.Fatalf("超限提示应写明上限：%s", rec.Body.String())
	}
}
