package workbench_agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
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
		if price.Source != simmodel.SourceAgent || price.Revision != "" {
			t.Fatalf("%s 应标记为 Agent 来源且不伪造供应商修订：%+v", name, price)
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

type programmableQuoteProvider struct {
	quote marketmodel.ProviderQuote
}

func (p programmableQuoteProvider) QueryQuotes(context.Context, marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	return marketmodel.ProviderResult{Quotes: []marketmodel.ProviderQuote{p.quote}}, nil
}

func testProviderQuote() marketmodel.ProviderQuote {
	at := time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC)
	return marketmodel.ProviderQuote{
		QueryIndex:      0,
		Status:          marketmodel.StatusAvailable,
		Amount:          "2390.00",
		Currency:        "CNY",
		Unit:            "元/吨",
		ProviderQuoteID: "quote-1",
		ObservedAt:      at,
		AvailableAt:     at,
		Revision:        "rev-1",
	}
}

func quoteQueryArgs(instrument, priceType, region, quoteBasis string) string {
	args := map[string]string{
		"data_source_id": "local",
		"instrument":     instrument,
		"price_type":     priceType,
		"business_date":  "2027-03-01",
		"as_of":          "2027-03-01T09:00:00Z",
	}
	if region != "" {
		args["region"] = region
	}
	if quoteBasis != "" {
		args["quote_basis"] = quoteBasis
	}
	raw, _ := json.Marshal(args)
	return string(raw)
}

func testQuoteService(quote marketmodel.ProviderQuote, maxAge time.Duration, clock func() time.Time) *market.Service {
	return market.NewService([]market.Source{{
		ID: "local", Name: "本地", Provider: programmableQuoteProvider{quote: quote}, MaxAge: maxAge, Timeout: time.Second,
	}}, clock)
}

// runQuoteFlow 依次执行查询行情、提交 use_quote 提案，并在需要时试算提案。
func runQuoteFlow(
	t *testing.T,
	draft simmodel.RunRequest,
	quote marketmodel.ProviderQuote,
	maxAge time.Duration,
	clock func() time.Time,
	queryArgs string,
	propose func(ref string) string,
	runTrial bool,
) *workbenchagent.Response {
	t.Helper()
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("query_market_quotes", queryArgs)}}, nil
		case 2:
			ref, ok := lastToolJSON(t, req)["quote_ref"].(string)
			if !ok {
				t.Fatal("行情查询未返回 quote_ref")
			}
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", propose(ref))}}, nil
		case 3:
			if !runTrial {
				return &llm.Response{Content: "完成"}, nil
			}
			proposalRef, ok := lastToolJSON(t, req)["proposal_ref"].(string)
			if !ok {
				t.Fatal("提案未返回 proposal_ref")
			}
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+proposalRef+`"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	svc := workbenchagent.NewServiceWithClock(
		fakeResolver{provider: provider}, testQuoteService(quote, maxAge, clock), simulation.NewService(), nil, clock,
	)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "使用行情", Draft: draft})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func trialResult(t *testing.T, data json.RawMessage) simmodel.RunResult {
	t.Helper()
	var trial struct {
		Result simmodel.RunResult `json:"result"`
	}
	if err := json.Unmarshal(data, &trial); err != nil {
		t.Fatalf("试算结果解析失败: %v", err)
	}
	return trial.Result
}

func assertStrictSchema(t *testing.T, value any, path string) {
	t.Helper()
	switch typed := value.(type) {
	case map[string]any:
		if typed["type"] == "object" && typed["properties"] != nil && typed["additionalProperties"] != false {
			t.Errorf("%s 必须设置 additionalProperties=false", path)
		}
		for key, child := range typed {
			assertStrictSchema(t, child, path+"."+key)
		}
	case []any:
		for index, child := range typed {
			assertStrictSchema(t, child, fmt.Sprintf("%s[%d]", path, index))
		}
	}
}

func TestRegisteredTools_ProposalSchemaStrictAndCoversOperations(t *testing.T) {
	var proposal *llm.Tool
	tools := workbenchagent.RegisteredTools()
	for index := range tools {
		if tools[index].Name == "propose_simulation_changes" {
			proposal = &tools[index]
		}
	}
	if proposal == nil {
		t.Fatal("缺少 propose_simulation_changes 工具")
	}
	var schema map[string]any
	if err := json.Unmarshal(proposal.Parameters, &schema); err != nil {
		t.Fatal(err)
	}
	assertStrictSchema(t, schema, "proposal")

	properties := schema["properties"].(map[string]any)
	changes := properties["changes"].(map[string]any)
	items := changes["items"].(map[string]any)
	itemProperties := items["properties"].(map[string]any)
	operation := itemProperties["operation"].(map[string]any)
	enumValues := operation["enum"].([]any)
	gotOperations := make([]string, 0, len(enumValues))
	for _, value := range enumValues {
		gotOperations = append(gotOperations, value.(string))
	}
	wantOperations := []string{"set_price", "use_quote", "replace_strategy", "add_scenario", "add_strategy"}
	if !reflect.DeepEqual(gotOperations, wantOperations) {
		t.Fatalf("提案操作枚举应为 %v，实际 %v", wantOperations, gotOperations)
	}
	scenarioProperties := itemProperties["scenario"].(map[string]any)["properties"].(map[string]any)
	futureSpot := scenarioProperties["future_spot_prices"].(map[string]any)["additionalProperties"].(map[string]any)
	anyOf := futureSpot["anyOf"].([]any)
	priceSchema := anyOf[1].(map[string]any)
	priceProperties := priceSchema["properties"].(map[string]any)
	marketStatus := priceProperties["market_status"].(map[string]any)
	statuses := marketStatus["enum"].([]any)
	if len(statuses) != 2 || statuses[0] != "available" || statuses[1] != "stale" {
		t.Fatalf("行情状态枚举应为 available/stale，实际 %v", statuses)
	}
	strategySchema := itemProperties["strategy"].(map[string]any)
	if strategySchema["additionalProperties"] != false {
		t.Fatal("新增方案参数必须拒绝额外字段")
	}
}

func TestWorkbenchAgent_ProposalDecodeRejectsUnknownFields(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"顶层额外字段", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00"}],"extra":true}`},
		{"变更额外字段", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00","extra":true}]}`},
		{"情景不能自带标识", `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"id":"forged","name":"新情景","pricing_date":"2027-03-30"}}]}`},
		{"情景额外字段", `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"新情景","pricing_date":"2027-03-30","extra":true}}]}`},
		{"情景价格额外字段", `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"新情景","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"2480.00","price_type":"spot_reference","usage":"assumption","source":"agent","extra":true}}}}]}`},
		{"方案额外字段", `{"selection":"draft","changes":[{"operation":"add_strategy","strategy":{"name":"新方案","purchase_batches":[],"target_hedge_tons":0,"extra":true}}]}`},
		{"批次额外字段", `{"selection":"draft","changes":[{"operation":"add_strategy","strategy":{"name":"新方案","purchase_batches":[{"date":"2027-03-01","tons":7000,"extra":true}],"target_hedge_tons":0}}]}`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := testProvider(call("propose_simulation_changes", tt.payload))
			svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
			response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "严格参数", Draft: sampleInput()})
			if err != nil {
				t.Fatal(err)
			}
			if len(response.Tools) != 1 || response.Tools[0].Status != "error" || response.Tools[0].ErrorType != "invalid_arguments" {
				t.Fatalf("额外字段应被拒绝：%+v", response.Tools)
			}
		})
	}
}

func TestWorkbenchAgent_UseQuoteSuccessPreservesProviderSnapshot(t *testing.T) {
	input := sampleInput()
	quote := testProviderQuote()
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	response := runQuoteFlow(
		t, input, quote, 2*time.Hour, clock,
		quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂"),
		func(ref string) string {
			return `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + ref + `"}]}`
		}, true,
	)
	if len(response.Tools) != 3 || response.Tools[0].Status != "ok" || response.Tools[1].Status != "ok" || response.Tools[2].Status != "ok" {
		t.Fatalf("查询、提案与试算应成功：%+v", response.Tools)
	}
	result := trialResult(t, response.Tools[2].Data)
	spot := result.Snapshot.Input.InitialState.SpotStart
	if spot.Amount != "2390.00" || spot.Source != simmodel.SourceProvider ||
		spot.PriceType != simmodel.PriceTypeSpotQuote || spot.Usage != simmodel.UsageReference ||
		spot.MarketStatus != simmodel.MarketStatusAvailable {
		t.Fatalf("快照应保留可用供应商报价：%+v", spot)
	}
	if spot.DataSourceID != "local" || spot.ProviderQuoteID != "quote-1" ||
		spot.Instrument != "corn" || spot.Region != "吉林" || spot.QuoteBasis != "含税到厂" ||
		spot.AvailableAt != "2027-03-01T08:00:00Z" || spot.Revision != "rev-1" {
		t.Fatalf("快照应保留供应商元数据与可得时间：%+v", spot)
	}
	if input.InitialState.SpotStart.Amount != "2380.00" || input.InitialState.SpotStart.Source != simmodel.SourceExample {
		t.Fatalf("提案不得污染草稿：%+v", input.InitialState.SpotStart)
	}
	direct, err := simulation.NewService().Run(context.Background(), result.Snapshot.Input)
	if err != nil {
		t.Fatal(err)
	}
	if direct.SnapshotID != result.SnapshotID {
		t.Fatalf("试算快照应与直接运行一致：%s vs %s", result.SnapshotID, direct.SnapshotID)
	}
	assertSimulationResultsMatch(t, result, *direct)
	if !reflect.DeepEqual(result.StrategySummaries, direct.StrategySummaries) {
		t.Fatalf("试算汇总应与直接运行一致：%+v / %+v", result.StrategySummaries, direct.StrategySummaries)
	}
}

func TestWorkbenchAgent_UseQuoteFuturesMatchesContract(t *testing.T) {
	input := sampleInput()
	quote := testProviderQuote()
	quote.Amount = "2310.00"
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	response := runQuoteFlow(
		t, input, quote, 2*time.Hour, clock,
		quoteQueryArgs("C2705", "futures_close", "", ""),
		func(ref string) string {
			return `{"selection":"draft","changes":[{"operation":"use_quote","field":"futures_start","quote_ref":"` + ref + `"}]}`
		}, true,
	)
	if len(response.Tools) != 3 || response.Tools[2].Status != "ok" {
		t.Fatalf("匹配合约的期货报价应可试算：%+v", response.Tools)
	}
	result := trialResult(t, response.Tools[2].Data)
	futures := result.Snapshot.Input.InitialState.FuturesStart
	if futures.Source != simmodel.SourceProvider || futures.PriceType != simmodel.PriceTypeFuturesClose ||
		futures.Instrument != "C2705" || futures.MarketStatus != simmodel.MarketStatusAvailable ||
		futures.Usage != simmodel.UsageReference {
		t.Fatalf("期货报价快照不符合预期：%+v", futures)
	}
}

func TestWorkbenchAgent_UseQuoteRejectsTargetMismatches(t *testing.T) {
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	cases := []struct {
		name      string
		queryArgs string
		field     string
		mutate    func(*simmodel.RunRequest)
	}{
		{
			name:      "现货报价不能写入期货位置",
			queryArgs: quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂"),
			field:     "futures_start",
		},
		{
			name:      "期货报价不能写入现货位置",
			queryArgs: quoteQueryArgs("C2705", "futures_close", "", ""),
			field:     "spot_start",
		},
		{
			name:      "期货合约不匹配",
			queryArgs: quoteQueryArgs("C2707", "futures_close", "", ""),
			field:     "futures_start",
		},
		{
			name:      "现货商品不匹配",
			queryArgs: quoteQueryArgs("wheat", "spot_quote", "吉林", "含税到厂"),
			field:     "spot_start",
			mutate: func(req *simmodel.RunRequest) {
				req.InitialState.SpotStart.Instrument = "corn"
				req.InitialState.SpotStart.Region = "吉林"
				req.InitialState.SpotStart.QuoteBasis = "含税到厂"
			},
		},
		{
			name:      "空元数据目标拒绝非玉米商品",
			queryArgs: quoteQueryArgs("wheat", "spot_quote", "吉林", "含税到厂"),
			field:     "spot_start",
		},
		{
			name:      "现货地区不匹配",
			queryArgs: quoteQueryArgs("corn", "spot_quote", "黑龙江", "含税到厂"),
			field:     "spot_start",
			mutate: func(req *simmodel.RunRequest) {
				req.InitialState.SpotStart.Instrument = "corn"
				req.InitialState.SpotStart.Region = "吉林"
				req.InitialState.SpotStart.QuoteBasis = "含税到厂"
			},
		},
		{
			name:      "现货口径不匹配",
			queryArgs: quoteQueryArgs("corn", "spot_quote", "吉林", "不含税到厂"),
			field:     "spot_start",
			mutate: func(req *simmodel.RunRequest) {
				req.InitialState.SpotStart.Instrument = "corn"
				req.InitialState.SpotStart.Region = "吉林"
				req.InitialState.SpotStart.QuoteBasis = "含税到厂"
			},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			input := sampleInput()
			if tt.mutate != nil {
				tt.mutate(&input)
			}
			response := runQuoteFlow(
				t, input, testProviderQuote(), 2*time.Hour, clock, tt.queryArgs,
				func(ref string) string {
					return `{"selection":"draft","changes":[{"operation":"use_quote","field":"` + tt.field + `","quote_ref":"` + ref + `"}]}`
				}, false,
			)
			if len(response.Tools) != 2 || response.Tools[0].Status != "ok" ||
				response.Tools[1].Status != "error" || response.Tools[1].ErrorType != "invalid_arguments" {
				t.Fatalf("错配报价应被拒绝：%+v", response.Tools)
			}
		})
	}
}

func TestWorkbenchAgent_UseQuoteStaleRequiresExplicitAcceptance(t *testing.T) {
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	queryArgs := quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂")

	t.Run("默认拒绝过期报价", func(t *testing.T) {
		input := sampleInput()
		response := runQuoteFlow(t, input, testProviderQuote(), 30*time.Minute, clock, queryArgs,
			func(ref string) string {
				return `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + ref + `"}]}`
			}, false)
		if len(response.Tools) != 2 || response.Tools[1].Status != "error" || response.Tools[1].ErrorType != "invalid_arguments" {
			t.Fatalf("stale 默认应拒绝：%+v", response.Tools)
		}
		if input.InitialState.SpotStart.Amount != "2380.00" {
			t.Fatalf("拒绝的提案不得污染草稿：%+v", input.InitialState.SpotStart)
		}
	})

	t.Run("显式拒绝仍拒绝", func(t *testing.T) {
		response := runQuoteFlow(t, sampleInput(), testProviderQuote(), 30*time.Minute, clock, queryArgs,
			func(ref string) string {
				return `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + ref + `","accept_stale_as_assumption":false}]}`
			}, false)
		if len(response.Tools) != 2 || response.Tools[1].Status != "error" || response.Tools[1].ErrorType != "invalid_arguments" {
			t.Fatalf("accept_stale_as_assumption=false 仍应拒绝：%+v", response.Tools)
		}
	})

	t.Run("显式接受为假设", func(t *testing.T) {
		input := sampleInput()
		response := runQuoteFlow(t, input, testProviderQuote(), 30*time.Minute, clock, queryArgs,
			func(ref string) string {
				return `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + ref + `","accept_stale_as_assumption":true}]}`
			}, true)
		if len(response.Tools) != 3 || response.Tools[2].Status != "ok" {
			t.Fatalf("显式接受 stale 后应可试算：%+v", response.Tools)
		}
		result := trialResult(t, response.Tools[2].Data)
		spot := result.Snapshot.Input.InitialState.SpotStart
		if spot.Source != simmodel.SourceProvider || spot.Usage != simmodel.UsageAssumption ||
			spot.MarketStatus != simmodel.MarketStatusStale ||
			spot.AvailableAt != "2027-03-01T08:00:00Z" ||
			spot.Amount != "2390.00" || spot.PriceType != simmodel.PriceTypeSpotQuote {
			t.Fatalf("快照应保留 stale 状态、来源与可用时间：%+v", spot)
		}
		if input.InitialState.SpotStart.Amount != "2380.00" || input.InitialState.SpotStart.Usage != simmodel.UsageReference {
			t.Fatalf("提案不得污染草稿：%+v", input.InitialState.SpotStart)
		}
		direct, err := simulation.NewService().Run(context.Background(), result.Snapshot.Input)
		if err != nil {
			t.Fatal(err)
		}
		assertSimulationResultsMatch(t, result, *direct)
	})
}

func TestWorkbenchAgent_UseQuoteRejectsMissingAmount(t *testing.T) {
	quote := testProviderQuote()
	quote.Status = marketmodel.StatusMissing
	quote.Amount = ""
	quote.Currency = ""
	quote.Unit = ""
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	response := runQuoteFlow(
		t, sampleInput(), quote, 2*time.Hour, clock,
		quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂"),
		func(ref string) string {
			return `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + ref + `"}]}`
		}, false,
	)
	if len(response.Tools) != 2 || response.Tools[1].Status != "error" || response.Tools[1].ErrorType != "reference_unavailable" {
		t.Fatalf("缺金额报价应不可采用：%+v", response.Tools)
	}
}

func TestWorkbenchAgent_ProposalStrategyAndScenarioOperations(t *testing.T) {
	input := sampleInput()
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			payload := `{"selection":"draft","changes":[` +
				`{"operation":"replace_strategy","strategy_id":"A","purchase_batches":[{"date":"2027-03-01","tons":3500},{"date":"2027-03-30","tons":3500}],"target_hedge_tons":3500},` +
				`{"operation":"add_scenario","scenario":{"name":"Agent 上涨","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"2480.00","price_type":"spot_reference","usage":"assumption","source":"manual"}},"pricing_futures":{"amount":"2460.00","price_type":"futures_reference","usage":"reference","source":"example"}}},` +
				`{"operation":"add_scenario","scenario":{"name":"Agent 下跌","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"2290.00","price_type":"spot_reference","usage":"assumption","source":"agent"}},"pricing_futures":{"amount":"2150.00","price_type":"futures_reference","usage":"assumption","source":"agent"}}},` +
				`{"operation":"add_strategy","strategy":{"name":"Agent 分批","purchase_batches":[{"date":"2027-03-01","tons":3500},{"date":"2027-03-30","tons":3500}],"target_hedge_tons":3500}}` +
				`]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 2:
			proposalRef, ok := lastToolJSON(t, req)["proposal_ref"].(string)
			if !ok {
				t.Fatal("提案未返回 proposal_ref")
			}
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+proposalRef+`"}`)}}, nil
		case 3:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "新增情景和方案", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 3 || response.Tools[0].Status != "ok" || response.Tools[1].Status != "ok" || response.Tools[2].Status != "ok" {
		t.Fatalf("策略与情景提案应成功：%+v", response.Tools)
	}
	result := trialResult(t, response.Tools[1].Data)
	assertProposedSnapshot(t, result.Snapshot.Input)
	assertDraftContextUnchanged(t, lastToolJSON(t, provider.requests[3]))
	direct, err := simulation.NewService().Run(context.Background(), result.Snapshot.Input)
	if err != nil {
		t.Fatal(err)
	}
	assertSimulationResultsMatch(t, result, *direct)
	if !reflect.DeepEqual(result.StrategySummaries, direct.StrategySummaries) {
		t.Fatalf("试算汇总应与直接运行一致：%+v / %+v", result.StrategySummaries, direct.StrategySummaries)
	}
}

func assertProposedSnapshot(t *testing.T, got simmodel.RunRequest) {
	t.Helper()
	assertProposedStrategies(t, got.Strategies)
	assertProposedScenarios(t, got.Scenarios)
}

func assertProposedStrategies(t *testing.T, strategies []simmodel.Strategy) {
	t.Helper()
	if len(strategies) != 2 {
		t.Fatalf("应替换原方案并新增一个方案，实际 %+v", strategies)
	}
	replaced := strategies[0]
	if replaced.ID != "A" || replaced.Name != "立即采购" || replaced.TargetHedgeTons != 3500 || len(replaced.PurchaseBatches) != 2 {
		t.Fatalf("替换方案应保留标识与名称并更新批次与套保：%+v", replaced)
	}
	added := strategies[1]
	if !strings.HasPrefix(added.ID, "agent-strategy-") || added.ID == "A" ||
		added.Name != "Agent 分批" || added.TargetHedgeTons != 3500 || len(added.PurchaseBatches) != 2 {
		t.Fatalf("新增方案应由服务端生成标识并保留参数：%+v", added)
	}
}

func assertProposedScenarios(t *testing.T, scenarios []simmodel.Scenario) {
	t.Helper()
	if len(scenarios) != 3 {
		t.Fatalf("应保留原情景并新增两个情景，实际 %d", len(scenarios))
	}
	if scenarios[0].ID != "rise" {
		t.Fatalf("原情景不应被修改：%+v", scenarios[0])
	}
	seen := map[string]bool{}
	for index := 1; index < len(scenarios); index++ {
		assertAgentScenario(t, scenarios[index], seen)
	}
}

func assertAgentScenario(t *testing.T, scenario simmodel.Scenario, seen map[string]bool) {
	t.Helper()
	if !strings.HasPrefix(scenario.ID, "agent-scenario-") || seen[scenario.ID] {
		t.Fatalf("新增情景应由服务端生成唯一标识：%+v", scenario)
	}
	seen[scenario.ID] = true
	if scenario.PricingDate != "2027-03-30" {
		t.Fatalf("新增情景点价日错误：%+v", scenario)
	}
	spot := scenario.FutureSpotPrices["2027-03-30"]
	if spot == nil || spot.Source != simmodel.SourceAgent || spot.Usage != simmodel.UsageAssumption ||
		spot.PriceType != simmodel.PriceTypeSpotReference || spot.BusinessDate != "2027-03-30" {
		t.Fatalf("新增情景未来价应标为 Agent 假设：%+v", spot)
	}
	if spot.DataSourceID != "" || spot.ProviderQuoteID != "" || spot.Revision != "" || spot.MarketStatus != "" {
		t.Fatalf("新增情景非报价价格不得携带供应商元数据：%+v", spot)
	}
	futures := scenario.PricingFutures
	if futures == nil || futures.Source != simmodel.SourceAgent || futures.Usage != simmodel.UsageAssumption ||
		futures.PriceType != simmodel.PriceTypeFuturesReference || futures.BusinessDate != "2027-03-30" {
		t.Fatalf("新增情景点价期货价应标为 Agent 假设：%+v", futures)
	}
}

func assertDraftContextUnchanged(t *testing.T, contextData map[string]any) {
	t.Helper()
	if scenarios := contextData["scenarios"].([]any); len(scenarios) != 1 {
		t.Fatalf("提案不得修改草稿情景：%+v", scenarios)
	}
	if strategies := contextData["strategies"].([]any); len(strategies) != 1 {
		t.Fatalf("提案不得修改草稿方案：%+v", strategies)
	}
}

func TestWorkbenchAgent_AddScenarioRejectsProviderSourceAndMetadata(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{
			name:    "伪造供应商来源",
			payload: `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"伪造供应商","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"2480.00","price_type":"spot_quote","usage":"assumption","source":"provider","data_source_id":"local"}}}}]}`,
		},
		{
			name:    "非供应商来源携带供应商元数据",
			payload: `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"伪造元数据","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"2480.00","price_type":"spot_reference","usage":"assumption","source":"manual","data_source_id":"local"}}}}]}`,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := testProvider(call("propose_simulation_changes", tt.payload))
			svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
			input := sampleInput()
			response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "新增情景", Draft: input})
			if err != nil {
				t.Fatal(err)
			}
			if len(response.Tools) != 1 || response.Tools[0].Status != "error" || response.Tools[0].ErrorType != "invalid_arguments" {
				t.Fatalf("伪造供应商来源应被拒绝：%+v", response.Tools)
			}
			if len(input.Scenarios) != 1 || input.Scenarios[0].ID != "rise" {
				t.Fatalf("失败提案不得污染草稿：%+v", input.Scenarios)
			}
		})
	}
}

func TestWorkbenchAgent_ProposalFailureLaterReferenceIsAtomic(t *testing.T) {
	calls := 0
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2400.00"},{"operation":"use_quote","field":"spot_start","quote_ref":"missing"}]}`)}}, nil
		case 2:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		case 3:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"2450.00"}]}`)}}, nil
		case 4:
			proposalRef, ok := lastToolJSON(t, req)["proposal_ref"].(string)
			if !ok {
				t.Fatal("有效提案未返回 proposal_ref")
			}
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+proposalRef+`"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	input := sampleInput()
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "原子提案", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 4 || response.Tools[0].Status != "error" ||
		response.Tools[0].ErrorType != "reference_unavailable" ||
		response.Tools[1].Status != "ok" || response.Tools[2].Status != "ok" || response.Tools[3].Status != "ok" {
		t.Fatalf("后项失败应整项拒绝且后续提案独立：%+v", response.Tools)
	}
	contextData := lastToolJSON(t, provider.requests[2])
	scenario := contextData["scenarios"].([]any)[0].(map[string]any)
	if got := scenario["future_spot_prices"].(map[string]any)["2027-03-30"].(map[string]any)["amount"]; got != "2470.00" {
		t.Fatalf("失败提案不得污染草稿：%v", got)
	}
	result := trialResult(t, response.Tools[3].Data)
	spot := result.Snapshot.Input.Scenarios[0].FutureSpotPrices["2027-03-30"]
	if spot == nil || spot.Amount != "2450.00" || result.Snapshot.Input.InitialState.SpotStart.Amount != "2380.00" {
		t.Fatalf("失败提案的前项变更不得泄漏到后续提案：%+v", result.Snapshot.Input)
	}
}

func TestWorkbenchAgent_ProposalFailureRunValidationIsAtomic(t *testing.T) {
	calls := 0
	provider := &fakeLLM{handler: func(llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00"},{"operation":"add_scenario","scenario":{"name":"坏情景","pricing_date":"2027/03/30"}}]}`)}}, nil
		case 2:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("get_simulation_context", `{"selection":"draft"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	input := sampleInput()
	svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "运行校验失败", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 2 || response.Tools[0].Status != "error" ||
		response.Tools[0].ErrorType != "invalid_arguments" || response.Tools[1].Status != "ok" {
		t.Fatalf("完整运行校验失败应拒绝整项提案：%+v", response.Tools)
	}
	var contextData map[string]any
	if err := json.Unmarshal(response.Tools[1].Data, &contextData); err != nil {
		t.Fatal(err)
	}
	initialState := contextData["initial_state"].(map[string]any)
	if got := initialState["spot_start"].(map[string]any)["amount"]; got != "2380.00" {
		t.Fatalf("失败提案不得污染草稿：%v", got)
	}
}

func TestWorkbenchAgent_InvalidProposalShapesRejected(t *testing.T) {
	cases := []struct {
		name      string
		payload   string
		errorType string
	}{
		{"未知操作", `{"selection":"draft","changes":[{"operation":"delete_scenario"}]}`, "invalid_arguments"},
		{"set_price 缺少金额", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start"}]}`, "invalid_arguments"},
		{"set_price 金额非法", `{"selection":"draft","changes":[{"operation":"set_price","field":"future_spot","scenario_id":"rise","date":"2027-03-30","amount":"abc"}]}`, "invalid_arguments"},
		{"set_price 不接受 stale 开关", `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00","accept_stale_as_assumption":true}]}`, "invalid_arguments"},
		{"替换不存在的方案", `{"selection":"draft","changes":[{"operation":"replace_strategy","strategy_id":"missing","purchase_batches":[],"target_hedge_tons":0}]}`, "reference_unavailable"},
		{"替换方案缺少套保吨数", `{"selection":"draft","changes":[{"operation":"replace_strategy","strategy_id":"A","purchase_batches":[]}]}`, "invalid_arguments"},
		{"新增情景缺少名称", `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"","pricing_date":"2027-03-30"}}]}`, "invalid_arguments"},
		{"新增情景金额非法", `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"新情景","pricing_date":"2027-03-30","future_spot_prices":{"2027-03-30":{"amount":"0","price_type":"spot_reference","usage":"assumption","source":"agent"}}}}]}`, "invalid_arguments"},
		{"新增方案缺少套保吨数", `{"selection":"draft","changes":[{"operation":"add_strategy","strategy":{"name":"新方案","purchase_batches":[]}}]}`, "invalid_arguments"},
		{"新增方案缺少批次", `{"selection":"draft","changes":[{"operation":"add_strategy","strategy":{"name":"新方案","target_hedge_tons":0}}]}`, "invalid_arguments"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := testProvider(call("propose_simulation_changes", tt.payload))
			svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
			response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "非法提案", Draft: sampleInput()})
			if err != nil {
				t.Fatal(err)
			}
			if len(response.Tools) != 1 || response.Tools[0].Status != "error" || response.Tools[0].ErrorType != tt.errorType {
				t.Fatalf("应拒绝非法提案 %s：%+v", tt.errorType, response.Tools)
			}
		})
	}
}

func TestWorkbenchAgent_QuoteReferenceDuplicateInProposalRejected(t *testing.T) {
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	queryArgs := quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂")
	calls := 0
	var quoteRef string
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("query_market_quotes", queryArgs)}}, nil
		case 2:
			quoteRef = lastToolJSON(t, req)["quote_ref"].(string)
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + quoteRef + `"},{"operation":"use_quote","field":"future_spot","scenario_id":"rise","date":"2027-03-30","quote_ref":"` + quoteRef + `"}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 3:
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + quoteRef + `"}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 4:
			proposalRef := lastToolJSON(t, req)["proposal_ref"].(string)
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+proposalRef+`"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	input := sampleInput()
	svc := workbenchagent.NewServiceWithClock(
		fakeResolver{provider: provider}, testQuoteService(testProviderQuote(), 2*time.Hour, clock), simulation.NewService(), nil, clock,
	)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "重复引用", Draft: input})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 4 || response.Tools[1].Status != "error" ||
		response.Tools[1].ErrorType != "reference_unavailable" ||
		response.Tools[2].Status != "ok" || response.Tools[3].Status != "ok" {
		t.Fatalf("重复引用应拒绝且失败提案不消费引用：%+v", response.Tools)
	}
	result := trialResult(t, response.Tools[3].Data)
	if result.Snapshot.Input.InitialState.SpotStart.Source != simmodel.SourceProvider ||
		result.Snapshot.Input.InitialState.SpotStart.Amount != "2390.00" {
		t.Fatalf("重试提案应可正常采用报价：%+v", result.Snapshot.Input.InitialState.SpotStart)
	}
	if input.InitialState.SpotStart.Amount != "2380.00" {
		t.Fatalf("提案不得污染草稿：%+v", input.InitialState.SpotStart)
	}
}

func TestWorkbenchAgent_QuoteReferenceReuseAcrossProposalsRejected(t *testing.T) {
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	queryArgs := quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂")
	calls := 0
	var quoteRef string
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("query_market_quotes", queryArgs)}}, nil
		case 2:
			quoteRef = lastToolJSON(t, req)["quote_ref"].(string)
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + quoteRef + `"}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 3:
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"future_spot","scenario_id":"rise","date":"2027-03-30","quote_ref":"` + quoteRef + `"}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	svc := workbenchagent.NewServiceWithClock(
		fakeResolver{provider: provider}, testQuoteService(testProviderQuote(), 2*time.Hour, clock), simulation.NewService(), nil, clock,
	)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "再次使用引用", Draft: sampleInput()})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 3 || response.Tools[1].Status != "ok" ||
		response.Tools[2].Status != "error" || response.Tools[2].ErrorType != "reference_unavailable" {
		t.Fatalf("成功提案后引用应已消费：%+v", response.Tools)
	}
}

func TestWorkbenchAgent_QuoteReferenceNotConsumedOnProposalFailure(t *testing.T) {
	clock := func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	queryArgs := quoteQueryArgs("corn", "spot_quote", "吉林", "含税到厂")
	calls := 0
	var quoteRef string
	provider := &fakeLLM{handler: func(req llm.Request) (*llm.Response, error) {
		calls++
		switch calls {
		case 1:
			return &llm.Response{ToolCalls: []llm.ToolCall{call("query_market_quotes", queryArgs)}}, nil
		case 2:
			quoteRef = lastToolJSON(t, req)["quote_ref"].(string)
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + quoteRef + `"},{"operation":"add_scenario","scenario":{"name":"坏情景","pricing_date":"2027/03/30"}}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 3:
			payload := `{"selection":"draft","changes":[{"operation":"use_quote","field":"spot_start","quote_ref":"` + quoteRef + `"}]}`
			return &llm.Response{ToolCalls: []llm.ToolCall{call("propose_simulation_changes", payload)}}, nil
		case 4:
			proposalRef := lastToolJSON(t, req)["proposal_ref"].(string)
			return &llm.Response{ToolCalls: []llm.ToolCall{call("run_simulation", `{"selection":"trial","proposal_ref":"`+proposalRef+`"}`)}}, nil
		default:
			return &llm.Response{Content: "完成"}, nil
		}
	}}
	svc := workbenchagent.NewServiceWithClock(
		fakeResolver{provider: provider}, testQuoteService(testProviderQuote(), 2*time.Hour, clock), simulation.NewService(), nil, clock,
	)
	response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "失败不消费", Draft: sampleInput()})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Tools) != 4 || response.Tools[1].Status != "error" ||
		response.Tools[2].Status != "ok" || response.Tools[3].Status != "ok" {
		t.Fatalf("整批失败后引用应仍可使用：%+v", response.Tools)
	}
}

func TestWorkbenchAgent_ProposalResultReportsValidation(t *testing.T) {
	cases := []struct {
		name       string
		payload    string
		wantStatus string
		wantReason string
	}{
		{
			name:       "非法方案约束在提案结果可见",
			payload:    `{"selection":"draft","changes":[{"operation":"replace_strategy","strategy_id":"A","purchase_batches":[{"date":"2027-03-01","tons":6000}],"target_hedge_tons":0}]}`,
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPurchaseTotalMismatch,
		},
		{
			name:       "非法情景点价日约束在提案结果可见",
			payload:    `{"selection":"draft","changes":[{"operation":"add_scenario","scenario":{"name":"越界点价","pricing_date":"2027-04-15"}}]}`,
			wantStatus: simmodel.StatusConstraintViolation,
			wantReason: simmodel.ReasonPricingDateOutOfWindow,
		},
		{
			name:       "缺价是正常提案状态而非整次错误",
			payload:    `{"selection":"draft","changes":[{"operation":"replace_strategy","strategy_id":"A","purchase_batches":[{"date":"2027-03-15","tons":7000}],"target_hedge_tons":0}]}`,
			wantStatus: simmodel.StatusMissingOrInvalidInput,
			wantReason: simmodel.ReasonMissingPrice,
		},
		{
			name:       "有效提案校验通过",
			payload:    `{"selection":"draft","changes":[{"operation":"set_price","field":"spot_start","amount":"2390.00"}]}`,
			wantStatus: simmodel.StatusValid,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			provider := testProvider(call("propose_simulation_changes", tt.payload))
			svc := workbenchagent.NewService(fakeResolver{provider: provider}, nil, simulation.NewService(), nil)
			response, err := svc.Run(context.Background(), workbenchagent.Request{UserID: 1, Question: "校验结果", Draft: sampleInput()})
			if err != nil {
				t.Fatal(err)
			}
			if len(response.Tools) != 1 || response.Tools[0].Status != "ok" {
				t.Fatalf("提案应返回结构化校验结果：%+v", response.Tools)
			}
			assertProposalValidation(t, response.Tools[0].Data, tt.wantStatus, tt.wantReason)
		})
	}
}

func assertProposalValidation(t *testing.T, data json.RawMessage, wantStatus, wantReason string) {
	t.Helper()
	var payload struct {
		Validation struct {
			Status string           `json:"status"`
			Issues []simmodel.Issue `json:"issues"`
		} `json:"validation"`
		Issues []simmodel.Issue `json:"issues"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Validation.Status != wantStatus {
		t.Fatalf("校验状态应为 %s，实际 %+v", wantStatus, payload.Validation)
	}
	if wantReason == "" {
		if len(payload.Validation.Issues) != 0 || len(payload.Issues) != 0 {
			t.Fatalf("有效提案不应带问题明细：%+v", payload)
		}
		return
	}
	if !containsIssueReason(payload.Validation.Issues, wantReason) {
		t.Fatalf("提案结果应包含问题 %s：%+v", wantReason, payload.Validation.Issues)
	}
	if len(payload.Issues) == 0 {
		t.Fatalf("提案结果顶层 issues 应同步可见：%+v", payload)
	}
}

func containsIssueReason(issues []simmodel.Issue, reason string) bool {
	for _, issue := range issues {
		if issue.Reason == reason {
			return true
		}
	}
	return false
}
