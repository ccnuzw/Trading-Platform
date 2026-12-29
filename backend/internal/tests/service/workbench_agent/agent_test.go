package workbench_agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/ccnuzw/trading-platform/internal/agent/llm"
	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	market "github.com/ccnuzw/trading-platform/internal/service/market"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
	workbenchagent "github.com/ccnuzw/trading-platform/internal/service/workbench_agent"
)

type fakeResolver struct {
	provider llm.Provider
	err      error
}

func (r fakeResolver) ResolveAgentModel(context.Context, uint64) (llm.Provider, string, error) {
	return r.provider, "fake-model", r.err
}

type fakeLLM struct {
	responses []*llm.Response
	err       error
	requests  []llm.Request
	handler   func(llm.Request) (*llm.Response, error)
}

func (p *fakeLLM) Chat(_ context.Context, req llm.Request) (*llm.Response, error) {
	p.requests = append(p.requests, req)
	if p.handler != nil {
		return p.handler(req)
	}
	if p.err != nil {
		return nil, p.err
	}
	out := p.responses[0]
	p.responses = p.responses[1:]
	return out, nil
}
func (*fakeLLM) Stream(context.Context, llm.Request, func(llm.Delta) error) (*llm.Response, error) {
	return nil, nil
}
func (*fakeLLM) ListModels(context.Context) ([]llm.ModelInfo, error) { return nil, nil }

func sampleInput() simmodel.RunRequest {
	price := func(amount, date, kind, usage string) simmodel.PriceInput {
		return simmodel.PriceInput{Amount: amount, BusinessDate: date, PriceType: kind, Usage: usage, Source: simmodel.SourceExample}
	}
	spot := price("2470.00", "2027-03-30", simmodel.PriceTypeSpotReference, simmodel.UsageAssumption)
	futures := price("2450.00", "2027-03-30", simmodel.PriceTypeFuturesReference, simmodel.UsageAssumption)
	return simmodel.RunRequest{SchemaVersion: 1, DraftRevision: 9, CaseType: simmodel.CaseTypeCornBasisSale,
		InitialState: simmodel.InitialState{StartDate: "2027-03-01", PricingStartDate: "2027-03-01", PricingDeadline: "2027-03-30", DeliveryDeadline: "2027-04-30", SaleTons: 10000, ContractBasis: "30.00", PurchasedTons: 3000, PurchasedUnitCost: "2350.00", SpotStart: price("2380.00", "2027-03-01", simmodel.PriceTypeSpotReference, simmodel.UsageReference), FuturesStart: price("2300.00", "2027-03-01", simmodel.PriceTypeFuturesReference, simmodel.UsageReference), FuturesContractCode: "C2705", ContractMultiplier: 10},
		Scenarios:    []simmodel.Scenario{{ID: "rise", Name: "上涨", PricingDate: "2027-03-30", FutureSpotPrices: map[string]*simmodel.PriceInput{"2027-03-30": &spot}, PricingFutures: &futures}},
		Strategies:   []simmodel.Strategy{{ID: "A", Name: "立即采购", PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}}}}}
}
func call(name, args string) llm.ToolCall {
	return llm.ToolCall{ID: "call-1", Name: name, Arguments: args}
}
func testProvider(calls ...llm.ToolCall) *fakeLLM {
	return &fakeLLM{responses: []*llm.Response{{ToolCalls: calls}, {Content: "结构化结果已返回"}}}
}

func TestRegisteredTools_HaveStrictSchemas(t *testing.T) {
	tools := workbenchagent.RegisteredTools()
	if len(tools) != 4 {
		t.Fatalf("期望四项工具，得到 %d", len(tools))
	}
	for _, tool := range tools {
		var schema map[string]any
		if err := json.Unmarshal(tool.Parameters, &schema); err != nil {
			t.Fatal(err)
		}
		if schema["additionalProperties"] != false {
			t.Fatalf("工具 %s 未拒绝额外字段", tool.Name)
		}
	}
}
func TestWorkbenchAgent_ToolArgumentsAndRequestScope(t *testing.T) {
	provider := testProvider(call("get_simulation_context", `{"selection":"draft","extra":true}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "读上下文", Draft: sampleInput()})
	if err != nil || response.Tools[0].Status != "error" {
		t.Fatalf("额外字段应被拒绝：%+v %v", response, err)
	}
	provider.responses = []*llm.Response{{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"foreign"}`)}}, {Content: "引用不可用"}}
	response, err = svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "试算", Draft: sampleInput()})
	if err != nil || response.Tools[0].Status != "error" {
		t.Fatalf("其他请求的引用必须不可用：%+v %v", response, err)
	}
}
func TestWorkbenchAgent_ProposalDoesNotChangeDraft(t *testing.T) {
	provider := &fakeLLM{responses: []*llm.Response{
		{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2400.00"}]}`)}},
		{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"placeholder"}`)}},
		{Content: "试算已完成"},
	}}
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "试算采购价变化", Draft: sampleInput()})
	if err != nil {
		t.Fatal(err)
	}
	if response.Tools[0].Status != "ok" || response.Tools[1].Status != "error" {
		t.Fatalf("必须保留提案，拒绝伪造 proposal_ref：%+v", response.Tools)
	}
}
func TestWorkbenchAgent_SetPriceProposalPreservesUsageAndAgentTrace(t *testing.T) {
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00"},{"operation":"set_price","field":"futures_start","amount":"2310.00"},{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2480.00"},{"operation":"set_price","field":"pricing_futures","scenario_id":"rise","amount":"2460.00"}]}`)}}, nil
		case 2:
			ref := lastToolJSON(t, req)["proposal_ref"].(string)
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+ref+`"}`)}}, nil
		case 3:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	input := sampleInput()
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "比较四个价格建议", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 3 || response.Tools[0].Status != "ok" || response.Tools[1].Status != "ok" || response.Tools[2].Status != "ok" {
		t.Fatalf("提案、试算和草稿读取应成功：%+v", response.Tools)
	}

	var trial struct {
		Result simmodel.RunResult `json:"result"`
	}
	if err := json.Unmarshal(response.Tools[1].Data, &trial); err != nil {
		t.Fatal(err)
	}
	got := trial.Result.Snapshot.Input
	assertAgentPrice := func(name string, price simmodel.PriceInput, usage, priceType string) {
		t.Helper()
		if price.Usage != usage || price.PriceType != priceType {
			t.Fatalf("%s 用途或类型错误：%+v", name, price)
		}
		if price.Source != simmodel.SourceManual || price.Revision != "agent:set_price" {
			t.Fatalf("%s 应保留兼容来源并可追溯为 Agent set_price：%+v", name, price)
		}
	}
	assertAgentPrice("spot_start", got.InitialState.SpotStart, simmodel.UsageReference, simmodel.PriceTypeSpotReference)
	assertAgentPrice("futures_start", got.InitialState.FuturesStart, simmodel.UsageReference, simmodel.PriceTypeFuturesReference)
	assertAgentPrice("future_spot", *got.Scenarios[0].FutureSpotPrices["2027-03-30"], simmodel.UsageAssumption, simmodel.PriceTypeSpotReference)
	assertAgentPrice("pricing_futures", *got.Scenarios[0].PricingFutures, simmodel.UsageAssumption, simmodel.PriceTypeFuturesReference)

	contextData := lastToolJSON(t, provider.requests[3])
	initialState := contextData["initial_state"].(map[string]any)
	if got := initialState["spot_start"].(map[string]any)["amount"]; got != "2380.00" {
		t.Fatalf("提案不得修改草稿 spot_start，实际 %v", got)
	}
	if got := initialState["futures_start"].(map[string]any)["amount"]; got != "2300.00" {
		t.Fatalf("提案不得修改草稿 futures_start，实际 %v", got)
	}
	scenarios := contextData["scenarios"].([]any)
	scenario := scenarios[0].(map[string]any)
	if got := scenario["future_spot_prices"].(map[string]any)["2027-03-30"].(map[string]any)["amount"]; got != "2470.00" {
		t.Fatalf("提案不得修改草稿 future_spot，实际 %v", got)
	}
	if got := scenario["pricing_futures"].(map[string]any)["amount"]; got != "2450.00" {
		t.Fatalf("提案不得修改草稿 pricing_futures，实际 %v", got)
	}
}

func TestWorkbenchAgent_DraftRevisionMismatchRejectsBeforeModelCall(t *testing.T) {
	provider := testProvider(call("get_simulation_context", `{"selection":"draft"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	input := sampleInput()
	_, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "分析", DraftRevision: input.DraftRevision + 1, Draft: input})
	if err == nil {
		t.Fatal("草稿版本不一致应返回冲突错误")
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrConflict.Code {
		t.Fatalf("应返回冲突错误，实际 %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("草稿版本冲突不应调用模型，实际调用 %d 次", len(provider.requests))
	}
}

func TestWorkbenchAgent_SelectedRunDraftRevisionMismatchRejectsBeforeModelCall(t *testing.T) {
	provider := testProvider(call("get_simulation_context", `{"selection":"selected_run"}`))
	input := sampleInput()
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	selectedInput := input
	selectedInput.DraftRevision++
	direct, err := simulation.NewService().Run(context.Background(), selectedInput)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"question":       "分析已选运行",
		"draft_revision": input.DraftRevision,
		"draft":          input,
		"selected_run": map[string]any{
			"run_id":      direct.RunID,
			"snapshot_id": direct.SnapshotID,
			"snapshot": map[string]any{
				"input":        selectedInput,
				"rule_version": simmodel.RuleVersionCornBasisSaleV1,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 4
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	_, err = svc.Run(context.Background(), req)
	if err == nil {
		t.Fatal("已选运行快照版本不一致应返回冲突错误")
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrConflict.Code {
		t.Fatalf("应返回冲突错误，实际 %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("已选运行快照版本冲突不应调用模型，实际调用 %d 次", len(provider.requests))
	}
}

func TestWorkbenchAgent_SelectedRunUsesDraftRevisionWhenTopLevelOmitted(t *testing.T) {
	input := sampleInput()
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	direct, err := simulation.NewService().Run(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"question": "分析已选运行",
		"draft":    input,
		"selected_run": map[string]any{
			"run_id":      direct.RunID,
			"snapshot_id": direct.SnapshotID,
			"snapshot": map[string]any{
				"input":        input,
				"rule_version": direct.Snapshot.RuleVersion,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 4
	provider := testProvider(call("get_simulation_context", `{"selection":"selected_run"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("顶层 draft_revision 省略时应回退草稿版本：%v", err)
	}
	if len(response.Tools) != 1 || response.Tools[0].Status != "ok" {
		t.Fatalf("同版本 selected_run 应通过校验并可读取：%+v", response.Tools)
	}
}

func TestWorkbenchAgent_SelectedRunDraftRevisionMismatchWithTopLevelOmittedRejectsBeforeModelCall(t *testing.T) {
	provider := testProvider(call("get_simulation_context", `{"selection":"selected_run"}`))
	input := sampleInput()
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	selectedInput := input
	selectedInput.DraftRevision++
	direct, err := simulation.NewService().Run(context.Background(), selectedInput)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"question": "分析已选运行",
		"draft":    input,
		"selected_run": map[string]any{
			"run_id":      direct.RunID,
			"snapshot_id": direct.SnapshotID,
			"snapshot": map[string]any{
				"input":        selectedInput,
				"rule_version": simmodel.RuleVersionCornBasisSaleV1,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 4
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	_, err = svc.Run(context.Background(), req)
	if err == nil {
		t.Fatal("顶层 draft_revision 省略时，真实快照版本不一致仍应返回冲突错误")
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrConflict.Code {
		t.Fatalf("应返回冲突错误，实际 %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("已选运行快照版本冲突不应调用模型，实际调用 %d 次", len(provider.requests))
	}
}

func TestWorkbenchAgent_ProposalDoesNotMutateDraftSnapshot(t *testing.T) {
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2400.00"}]}`)}}, nil
		case 2:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	input := sampleInput()
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 4, Question: "先提案再看草稿", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 2 || response.Tools[0].Status != "ok" || response.Tools[1].Status != "ok" {
		t.Fatalf("工具调用失败：%+v", response.Tools)
	}
	contextData := lastToolJSON(t, provider.requests[2])
	scenarios := contextData["scenarios"].([]any)
	futurePrices := scenarios[0].(map[string]any)["future_spot_prices"].(map[string]any)
	priceData := futurePrices["2027-03-30"].(map[string]any)
	if got := priceData["amount"]; got != "2470.00" {
		t.Fatalf("提案不得污染原草稿价格，实际 %v", got)
	}
	if got := input.Scenarios[0].FutureSpotPrices["2027-03-30"].Amount; got != "2470.00" {
		t.Fatalf("调用方草稿不得被修改，实际 %s", got)
	}
}

func TestWorkbenchAgent_SelectedRunSnapshotIDMustMatchSnapshot(t *testing.T) {
	provider := testProvider(call("get_simulation_context", `{"selection":"selected_run"}`))
	input := sampleInput()
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	payload, err := json.Marshal(map[string]any{
		"question":       "分析已选运行",
		"draft_revision": input.DraftRevision,
		"draft":          input,
		"selected_run": map[string]any{
			"run_id":      "run_opaque",
			"snapshot_id": "snapshot_forged",
			"snapshot": map[string]any{
				"input":        input,
				"rule_version": simmodel.RuleVersionCornBasisSaleV1,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 4
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	_, err = svc.Run(context.Background(), req)
	if err == nil {
		t.Fatal("伪造 snapshot_id 应被拒绝")
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrBadRequest.Code {
		t.Fatalf("应返回请求错误，实际 %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("snapshot_id 校验失败不应调用模型，实际调用 %d 次", len(provider.requests))
	}
}

func assertSelectedRunContextMatches(t *testing.T, data []byte, direct *simmodel.RunResult, draftRevision int) {
	t.Helper()
	var got struct {
		RunID           string                    `json:"run_id"`
		SnapshotID      string                    `json:"snapshot_id"`
		DraftRevision   int                       `json:"draft_revision"`
		RuleVersion     string                    `json:"rule_version"`
		ScenarioResults []simmodel.ScenarioResult `json:"scenario_results"`
		InitialState    any                       `json:"initial_state"`
		Scenarios       any                       `json:"scenarios"`
		Strategies      any                       `json:"strategies"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.RunID != direct.RunID || got.SnapshotID != direct.SnapshotID || got.DraftRevision != draftRevision || got.RuleVersion != direct.Snapshot.RuleVersion {
		t.Fatalf("已选运行摘要标识不一致：%+v", got)
	}
	if got.InitialState != nil || got.Scenarios != nil || got.Strategies != nil {
		t.Fatalf("已选运行上下文不应再只返回输入：%s", data)
	}
	assertSimulationResultsMatch(t, simmodel.RunResult{ScenarioResults: got.ScenarioResults}, simmodel.RunResult{ScenarioResults: direct.ScenarioResults})
	for i := range direct.ScenarioResults {
		for j := range direct.ScenarioResults[i].Entries {
			gotEntry := got.ScenarioResults[i].Entries[j]
			wantEntry := direct.ScenarioResults[i].Entries[j]
			if gotEntry.Breakdown != nil && (gotEntry.Breakdown.HedgeLots != wantEntry.Breakdown.HedgeLots || gotEntry.Breakdown.HedgePnL != wantEntry.Breakdown.HedgePnL || gotEntry.Breakdown.TotalPurchaseCost != wantEntry.Breakdown.TotalPurchaseCost) {
				t.Fatalf("金额或套保手数不一致：%+v / %+v", gotEntry.Breakdown, wantEntry.Breakdown)
			}
		}
	}
}

func TestWorkbenchAgent_SelectedRunContextReturnsServerComputedResult(t *testing.T) {
	input := sampleInput()
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	input.Strategies = append(input.Strategies, simmodel.Strategy{ID: "B", Name: "超量套保", PurchaseBatches: []simmodel.PurchaseBatch{{Date: "2027-03-01", Tons: 7000}}, TargetHedgeTons: 11000})
	direct, err := simulation.NewService().Run(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"question":       "分析已选运行",
		"draft_revision": input.DraftRevision,
		"draft":          input,
		"selected_run": map[string]any{
			"run_id":      direct.RunID,
			"snapshot_id": direct.SnapshotID,
			"snapshot": map[string]any{
				"input":        input,
				"rule_version": direct.Snapshot.RuleVersion,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 4
	provider := testProvider(call("get_simulation_context", `{"selection":"selected_run"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if response.Tools[0].Status != "ok" {
		t.Fatalf("读取已选运行应成功：%+v", response.Tools[0])
	}
	assertSelectedRunContextMatches(t, response.Tools[0].Data, direct, input.DraftRevision)
}

func TestWorkbenchAgent_ModelFailureIsReturned(t *testing.T) {
	svc := workbenchagent.NewService(fakeResolver{err: errcode.ErrProviderModelNotSelected}, nil, simulation.NewService(), nil)
	if _, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 2, Question: "分析", Draft: sampleInput()}); err == nil {
		t.Fatal("模型未选择应返回错误")
	}
}
func TestWorkbenchAgent_UpstreamFailureIsToolResult(t *testing.T) {
	provider := testProvider(call("query_market_quotes", `{"data_source_id":"x","instrument":"corn","price_type":"spot_quote","business_date":"2027-03-01"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, market.NewService([]market.Source{{ID: "x", Name: "X", Provider: nil}}, nil), simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 2, Question: "查行情", Draft: sampleInput()})
	if err != nil || response.Tools[0].Status != "error" {
		t.Fatalf("行情失败应作为工具错误并保留答复：%+v %v", response, err)
	}
}
func TestWorkbenchAgent_ModelUpstreamFailureIsVisible(t *testing.T) {
	provider := &fakeLLM{err: errors.New("upstream")}
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	if _, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 2, Question: "运行", Draft: sampleInput()}); err == nil {
		t.Fatal("上游模型失败必须可见")
	}
}

type staticQuoteProvider struct{}

func (staticQuoteProvider) QueryQuotes(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{{
		QueryIndex: 0, Status: marketmodel.StatusAvailable, Amount: "2380.00", Currency: "CNY", Unit: "元/吨",
		ProviderQuoteID: "quote-1", ObservedAt: time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC),
		AvailableAt: time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC),
	}}}, nil
}

func lastToolJSON(t *testing.T, req llm.Request) map[string]any {
	t.Helper()
	if len(req.Messages) == 0 {
		t.Fatal("模型未收到工具结果")
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(req.Messages[len(req.Messages)-1].Content), &envelope); err != nil {
		t.Fatalf("工具信封解析失败 content=%q: %v", req.Messages[len(req.Messages)-1].Content, err)
	}
	var data map[string]any
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("工具 data 解析失败 data=%q: %v", envelope.Data, err)
	}
	return data
}

func TestWorkbenchAgent_QuoteReferenceExpiryAndRequestIsolation(t *testing.T) {
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		if calls == 1 {
			return &llm.Response{ToolCalls: []llm.ToolCall{call("query_market_quotes", `{"data_source_id":"local","instrument":"corn","price_type":"spot_quote","region":"吉林","quote_basis":"含税到厂","business_date":"2027-03-01","as_of":"2027-03-01T09:00:00Z"}`)}}, nil
		}
		if calls == 2 {
			ref := lastToolJSON(t, req)["quote_ref"].(string)
			now = now.Add(11 * time.Minute)
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"`+ref+`"}]}`)}}, nil
		}
		return &llm.Response{Content: "已保留失败结果"}, nil
	}}
	quotes := market.NewService([]market.Source{{ID: "local", Name: "本地", Provider: staticQuoteProvider{}, MaxAge: 2 * time.Hour, Timeout: time.Second}}, clock)
	svc := workbenchagent.NewServiceWithClock(fakeResolver{provider: provider}, quotes, simulation.NewService(), nil, clock)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "使用行情", Draft: sampleInput()})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 2 || response.Tools[1].ErrorType != "reference_unavailable" {
		t.Fatalf("过期 quote_ref 应明确失败：%+v", response.Tools)
	}

	provider2 := &fakeLLM{responses: []*llm.Response{{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"not-shared"}`)}}, {Content: "引用不可用"}}}
	svc2 := workbenchagent.NewServiceWithClock(fakeResolver{provider: provider2}, quotes, simulation.NewService(), nil, clock)
	response, err = svc2.Run(context.Background(), workbenchagent.Request{UserID: 2, Question: "复用其他请求引用", Draft: sampleInput()})
	if err != nil || len(response.Tools) != 1 || response.Tools[0].ErrorType != "reference_unavailable" {
		t.Fatalf("不同用户/请求不得复用引用：%+v %v", response, err)
	}
}

func TestWorkbenchAgent_ProposalReferenceExpiry(t *testing.T) {
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		if calls == 1 {
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2400.00"}]}`)}}, nil
		}
		if calls == 2 {
			ref := lastToolJSON(t, req)["proposal_ref"].(string)
			now = now.Add(11 * time.Minute)
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+ref+`"}`)}}, nil
		}
		return &llm.Response{Content: "已保留失败结果"}, nil
	}}
	svc := workbenchagent.NewServiceWithClock(fakeResolver{provider: provider}, nil, simulation.NewService(), nil, clock)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "过期试算", Draft: sampleInput()})
	if err != nil || response.Tools[1].ErrorType != "reference_unavailable" {
		t.Fatalf("过期 proposal_ref 应明确失败：%+v %v", response, err)
	}
}

func TestWorkbenchAgent_ModelTimeoutPreservesSuccessfulTools(t *testing.T) {
	calls := 0
	provider := &fakeLLM{handler: func(llm.Request) (*llm.Response, error) {
		calls++
		if calls == 1 {
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		}
		return nil, context.DeadlineExceeded
	}}
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "超时", Draft: sampleInput()})
	if err == nil || response == nil || len(response.Tools) != 1 || response.Tools[0].Status != "ok" {
		t.Fatalf("模型超时应保留成功工具结果：%+v %v", response, err)
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrLLMTimeout.Code {
		t.Fatalf("应返回模型超时码：%v", err)
	}
}

func TestWorkbenchAgent_ToolCallBudgetPreservesEarlierResults(t *testing.T) {
	calls := make([]llm.ToolCall, 0, 9)
	for i := 0; i < 9; i++ {
		calls = append(calls, call("get_simulation_context", `{"selection":"draft"}`))
	}
	provider := &fakeLLM{responses: []*llm.Response{{ToolCalls: calls}}}
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "预算", Draft: sampleInput()})
	if err == nil || response == nil || len(response.Tools) != 8 {
		t.Fatalf("超过工具调用预算应保留前八个结果：%+v %v", response, err)
	}
	for _, result := range response.Tools {
		if result.Status != "ok" {
			t.Fatalf("此前成功结果不应丢失：%+v", response.Tools)
		}
	}
	var businessErr *errcode.Error
	if !errors.As(err, &businessErr) || businessErr.Code != errcode.ErrLLMBudgetExceeded.Code {
		t.Fatalf("应返回预算超限码：%v", err)
	}
}

func assertSimulationResultsMatch(t *testing.T, got, want simmodel.RunResult) {
	t.Helper()
	if len(got.ScenarioResults) != len(want.ScenarioResults) {
		t.Fatal("情景数量不一致")
	}
	for i := range want.ScenarioResults {
		gotScenario, wantScenario := got.ScenarioResults[i], want.ScenarioResults[i]
		if !reflect.DeepEqual(gotScenario.BestStrategyIDs, wantScenario.BestStrategyIDs) {
			t.Fatalf("best strategy 不一致：%+v / %+v", gotScenario, wantScenario)
		}
		if len(gotScenario.Entries) != len(wantScenario.Entries) {
			t.Fatal("方案结果数量不一致")
		}
		for j := range wantScenario.Entries {
			assertSimulationEntryMatch(t, gotScenario.Entries[j], wantScenario.Entries[j])
		}
	}
}

func assertSimulationEntryMatch(t *testing.T, got, want simmodel.StrategyEntry) {
	t.Helper()
	if got.Status != want.Status || (got.Rank == nil) != (want.Rank == nil) || (got.Breakdown == nil) != (want.Breakdown == nil) {
		t.Fatalf("状态或排名不一致：%+v / %+v", got, want)
	}
	if got.Rank != nil && *got.Rank != *want.Rank {
		t.Fatalf("rank 不一致：%+v / %+v", got, want)
	}
	if got.Breakdown != nil && (got.Breakdown.GrossProfit != want.Breakdown.GrossProfit || got.BaselineDelta != want.BaselineDelta) {
		t.Fatalf("gross_profit/baseline_delta 不一致：%+v / %+v", got, want)
	}
	if !reflect.DeepEqual(got.Issues, want.Issues) {
		t.Fatalf("failure reason 不一致：%+v / %+v", got.Issues, want.Issues)
	}
}

func TestWorkbenchAgent_RunMatchesWorkbenchSnapshot(t *testing.T) {
	input := sampleInput()
	direct, err := simulation.NewService().Run(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	provider := testProvider(call("run_simulation", `{"selection":"draft"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "按当前参数重算", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		RunID       string             `json:"run_id"`
		SnapshotID  string             `json:"snapshot_id"`
		RuleVersion string             `json:"rule_version"`
		Result      simmodel.RunResult `json:"result"`
	}
	if err := json.Unmarshal(response.Tools[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.RunID == direct.RunID || data.SnapshotID != direct.SnapshotID || data.RuleVersion != direct.Snapshot.RuleVersion {
		t.Fatalf("新 run_id、snapshot_id/rule_version 未按运行与快照语义返回：%+v / %+v", data, direct)
	}
	assertSimulationResultsMatch(t, data.Result, *direct)
}

// TestWorkbenchAgent_SelectedRunRerunKeepsSnapshot 验收已选运行复算生成新 run_id 并保留快照关联。
func TestWorkbenchAgent_SelectedRunRerunKeepsSnapshot(t *testing.T) {
	input := sampleInput()
	direct, err := simulation.NewService().Run(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	provider := testProvider(call("run_simulation", `{"selection":"selected_run"}`))
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	payload, err := json.Marshal(map[string]any{
		"question":       "按已选运行重算",
		"draft_revision": input.DraftRevision,
		"draft":          input,
		"selected_run": map[string]any{
			"run_id":      direct.RunID,
			"snapshot_id": direct.SnapshotID,
			"snapshot": map[string]any{
				"input":        direct.Snapshot.Input,
				"rule_version": direct.Snapshot.RuleVersion,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var req workbenchagent.Request
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatal(err)
	}
	req.UserID = 1
	response, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 1 || response.Tools[0].Status != "ok" {
		t.Fatalf("selected_run 重算应成功：%+v", response.Tools)
	}
	var result struct {
		RunID       string             `json:"run_id"`
		SnapshotID  string             `json:"snapshot_id"`
		BaseRunID   string             `json:"base_run_id"`
		RuleVersion string             `json:"rule_version"`
		Result      simmodel.RunResult `json:"result"`
	}
	if err := json.Unmarshal(response.Tools[0].Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.RunID == "" || result.RunID == direct.RunID {
		t.Fatalf("重算必须生成新的 run_id，旧=%q 新=%q", direct.RunID, result.RunID)
	}
	if result.SnapshotID != direct.SnapshotID || result.BaseRunID != direct.RunID {
		t.Fatalf("重算必须保持快照指纹并关联原运行：got=%+v old=%+v", result, direct)
	}
	if result.Result.RunID != result.RunID || result.Result.SnapshotID != result.SnapshotID || result.RuleVersion != direct.Snapshot.RuleVersion {
		t.Fatalf("工具封装与重算结果身份/规则不一致：got=%+v", result)
	}
	if !reflect.DeepEqual(result.Result.ScenarioResults, direct.ScenarioResults) ||
		!reflect.DeepEqual(result.Result.StrategySummaries, direct.StrategySummaries) ||
		!reflect.DeepEqual(result.Result.SwitchPointResult, direct.SwitchPointResult) {
		t.Fatalf("selected_run 重算的金额、状态、排序、汇总或切换点有差异：got=%+v want=%+v", result.Result, direct)
	}
}
