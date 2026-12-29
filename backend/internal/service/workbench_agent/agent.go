// Package workbench_agent 为推演工作台提供受限工具编排。
package workbench_agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/ccnuzw/trading-platform/internal/agent/llm"
	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	market "github.com/ccnuzw/trading-platform/internal/service/market"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

const (
	maxToolCalls       = 8
	agentTimeout       = 45 * time.Second
	refLifetime        = 10 * time.Minute
	cornSpotInstrument = "corn"
)

// ModelResolver 返回当前用户已选择且可用的文本模型。
type ModelResolver interface {
	// ResolveAgentModel 解析用户的模型偏好，禁止静默切换供应商或模型。
	ResolveAgentModel(ctx context.Context, userID uint64) (llm.Provider, string, error)
}

// Request 是一次工作台 Agent 请求；上下文仅在本次请求内有效。
type Request struct {
	// UserID 是登录用户标识。
	UserID uint64 `json:"-"`
	// RequestID 是 HTTP 请求关联标识。
	RequestID string `json:"-"`
	// Question 是用户的问题。
	Question string `json:"question"`
	// DraftRevision 是当前草稿版本。
	DraftRevision int `json:"draft_revision"`
	// Draft 是工作台当前草稿快照。
	Draft simmodel.RunRequest `json:"draft"`
	// SelectedRun 是用户当前选择的运行快照；缺省时不可选择 selected_run。
	SelectedRun *selectedRunInput `json:"selected_run,omitempty"`
}

// ToolResult 是一项 Agent 调用工具产生的可展示结构化结果。
type ToolResult struct {
	// Name 是服务端注册工具名。
	Name string `json:"name"`
	// Status 是成功或失败状态。
	Status string `json:"status"`
	// Data 是工具结构化结果。
	Data json.RawMessage `json:"data,omitempty"`
	// Error 是安全的用户提示。
	Error string `json:"error,omitempty"`
	// ErrorType 是可供界面分支的失败类型。
	ErrorType string `json:"error_type,omitempty"`
	// DurationMS 是工具执行耗时。
	DurationMS int64 `json:"duration_ms"`
}

// Response 是 Agent 答复与本次执行过的结构化工具结果。
type Response struct {
	// Answer 是模型的解释文本，不作为金额或排名数据源。
	Answer string `json:"answer"`
	// Model 是实际调用的模型 ID。
	Model string `json:"model"`
	// Tools 是本次执行的结构化工具结果。
	Tools []ToolResult `json:"tools"`
}

// Service 把模型、行情与推演能力组合为请求内工具。
type Service struct {
	models     ModelResolver
	market     *market.Service
	simulation *simulation.Service
	log        *slog.Logger
	clock      func() time.Time
}

// NewService 构造工作台 Agent；日志器为空时使用标准结构化日志器。
func NewService(models ModelResolver, quotes *market.Service, runs *simulation.Service, logger *slog.Logger) *Service {
	return NewServiceWithClock(models, quotes, runs, logger, time.Now)
}

// NewServiceWithClock 构造带时钟的工作台 Agent；测试用时钟验证引用有效期边界。
func NewServiceWithClock(models ModelResolver, quotes *market.Service, runs *simulation.Service, logger *slog.Logger, clock func() time.Time) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if clock == nil {
		clock = time.Now
	}
	return &Service{models: models, market: quotes, simulation: runs, log: logger, clock: clock}
}

type selectedRunInput struct {
	RunID      string `json:"run_id"`
	SnapshotID string `json:"snapshot_id"`
	Snapshot   struct {
		Input       simmodel.RunRequest `json:"input"`
		RuleVersion string              `json:"rule_version"`
	} `json:"snapshot"`
}

type runContext struct {
	draft     simmodel.RunRequest
	selected  *simmodel.RunResult
	base      *simmodel.RunResult
	quotes    map[string]quoteReference
	proposals map[string]proposalReference
	now       func() time.Time
}
type quoteReference struct {
	value        marketmodel.Quote
	sourceID     string
	businessDate string
	expiresAt    time.Time
	used         bool
}
type proposalReference struct {
	value     proposal
	expiresAt time.Time
}
type proposal struct {
	input     simmodel.RunRequest
	changes   []string
	baseRunID string
}

// Run 运行最多八次服务端工具调用；任何模型文本都不能替代结构化计算结果。
func (s *Service) Run(ctx context.Context, req Request) (*Response, error) {
	if err := s.validateRequest(req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()

	provider, modelID, state, err := s.prepareRunContext(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.runConversation(ctx, req, provider, modelID, state)
}

func (s *Service) validateRequest(req Request) error {
	if req.UserID == 0 || strings.TrimSpace(req.Question) == "" {
		return errcode.ErrBadRequest.WithMsg("请提供问题和登录用户")
	}
	if len(req.Question) > 8000 {
		return errcode.ErrBadRequest.WithMsg("问题不能超过 8000 个字符")
	}
	if req.DraftRevision != 0 && req.DraftRevision != req.Draft.DraftRevision {
		return errcode.ErrConflict.WithMsg("工作台草稿版本与 Agent 请求版本不一致，请刷新后重试")
	}
	effectiveDraftRevision := req.DraftRevision
	if effectiveDraftRevision == 0 {
		effectiveDraftRevision = req.Draft.DraftRevision
	}
	if req.SelectedRun != nil && req.SelectedRun.Snapshot.Input.DraftRevision != effectiveDraftRevision {
		return errcode.ErrConflict.WithMsg("已选运行快照与 Agent 请求草稿版本不一致，请刷新后重试")
	}
	if s.models == nil {
		return errcode.ErrDependencyUnavailable
	}
	return nil
}

func (s *Service) prepareRunContext(ctx context.Context, req Request) (llm.Provider, string, *runContext, error) {
	provider, modelID, err := s.models.ResolveAgentModel(ctx, req.UserID)
	if err != nil {
		return nil, "", nil, err
	}
	if provider == nil || modelID == "" {
		return nil, "", nil, errcode.ErrLLMBadResponse
	}
	state := &runContext{draft: cloneRunRequest(req.Draft), quotes: map[string]quoteReference{}, proposals: map[string]proposalReference{}, now: s.clock}
	if req.SelectedRun == nil {
		return provider, modelID, state, nil
	}
	selected, err := selectedRun(req.SelectedRun)
	if err != nil {
		return nil, "", nil, err
	}
	state.selected = selected
	state.base = selected
	return provider, modelID, state, nil
}

func selectedRun(input *selectedRunInput) (*simmodel.RunResult, error) {
	selectedInput := cloneRunRequest(input.Snapshot.Input)
	selectedRuleVersion := input.Snapshot.RuleVersion
	if selectedRuleVersion == "" || (selectedInput.RuleVersion != "" && selectedInput.RuleVersion != selectedRuleVersion) {
		return nil, errcode.ErrBadRequest.WithMsg("已选运行规则版本与输入快照不匹配")
	}
	selectedInput.RuleVersion = selectedRuleVersion
	canonicalSnapshotID, err := simulation.SnapshotIDForInput(selectedInput)
	if err != nil {
		return nil, err
	}
	if input.RunID == "" {
		return nil, errcode.ErrBadRequest.WithMsg("已选运行缺少运行标识")
	}
	if input.SnapshotID == "" || input.SnapshotID != canonicalSnapshotID {
		return nil, errcode.ErrBadRequest.WithMsg("已选运行快照指纹与输入快照不匹配")
	}
	return &simmodel.RunResult{RunID: input.RunID, SnapshotID: canonicalSnapshotID, Snapshot: simmodel.RunSnapshot{Input: selectedInput, RuleVersion: selectedInput.RuleVersion}}, nil
}

func (s *Service) runConversation(ctx context.Context, req Request, provider llm.Provider, modelID string, state *runContext) (*Response, error) {
	tools := RegisteredTools()
	messages := []llm.Message{{Role: "system", Content: "你是玉米基差销售推演工作台助手。金额、排名、规则版本和失败原因只能引用工具返回的结构化结果；不得推测、改写或编造数值。变更只形成独立试算提案，不会修改工作台草稿。"}, {Role: "user", Content: req.Question}}
	out := &Response{Model: modelID, Tools: []ToolResult{}}
	for callNo := 0; callNo <= maxToolCalls; callNo++ {
		resp, err := provider.Chat(ctx, llm.Request{Model: modelID, Messages: messages, Tools: tools, MaxTokens: 1200})
		if err != nil {
			return out, classifyModelError(ctx, err)
		}
		if resp == nil {
			return out, errcode.ErrLLMBadResponse
		}
		if len(resp.ToolCalls) == 0 {
			out.Answer = resp.Content
			return out, nil
		}
		messages = append(messages, llm.Message{Role: "assistant", Content: resp.Content, ToolCalls: resp.ToolCalls})
		messages, err = s.executeToolCalls(ctx, req, modelID, state, out, messages, resp.ToolCalls)
		if err != nil {
			return out, err
		}
	}
	return out, errcode.ErrLLMBudgetExceeded.WithMsg("Agent 调用轮数达到上限，请缩小问题范围")
}

func (s *Service) executeToolCalls(ctx context.Context, req Request, modelID string, state *runContext, out *Response, messages []llm.Message, calls []llm.ToolCall) ([]llm.Message, error) {
	for _, call := range calls {
		if len(out.Tools) >= maxToolCalls {
			return messages, errcode.ErrLLMBudgetExceeded.WithMsg("Agent 工具调用达到 8 次上限，请缩小问题范围")
		}
		start := time.Now()
		data, toolErr := s.execute(ctx, state, call.Name, call.Arguments)
		result := ToolResult{Name: call.Name, Status: "ok", Data: data, DurationMS: time.Since(start).Milliseconds()}
		if toolErr != nil {
			result.Status = "error"
			result.Error = toolMessage(toolErr)
			result.ErrorType = toolErrorType(toolErr)
		}
		out.Tools = append(out.Tools, result)
		s.log.Info("工作台 Agent 工具执行", "request_id", req.RequestID, "model", modelID, "tool", call.Name, "duration_ms", result.DurationMS, "status", result.Status, "rule_version", resultRuleVersion(data))
		serialized, _ := json.Marshal(result)
		messages = append(messages, llm.Message{Role: "tool", ToolCallID: call.ID, Content: string(serialized)})
	}
	return messages, nil
}

// RegisteredTools 返回服务端固定工具及严格 JSON Schema。
func RegisteredTools() []llm.Tool {
	return []llm.Tool{
		{Name: "get_simulation_context", Description: "读取本次请求绑定的草稿或已选运行摘要", Parameters: json.RawMessage(`{"type":"object","properties":{"selection":{"type":"string","enum":["draft","selected_run"]}},"required":["selection"],"additionalProperties":false}`)},
		{Name: "query_market_quotes", Description: "查询服务端配置来源中的标准化行情", Parameters: json.RawMessage(`{"type":"object","properties":{"data_source_id":{"type":"string","minLength":1},"instrument":{"type":"string","minLength":1},"price_type":{"type":"string","enum":["spot_quote","futures_trade","futures_close","futures_settlement"]},"region":{"type":"string"},"quote_basis":{"type":"string"},"business_date":{"type":"string"},"as_of":{"type":"string"}},"required":["data_source_id","instrument","price_type"],"additionalProperties":false}`)},
		{Name: "propose_simulation_changes", Description: "基于草稿或已选运行提出独立输入变化", Parameters: json.RawMessage(`{"type":"object","properties":{"selection":{"type":"string","enum":["draft","selected_run"]},"changes":{"type":"array","minItems":1,"maxItems":20,"items":{"type":"object","properties":{"operation":{"type":"string","enum":["set_price","use_quote","replace_strategy","add_scenario","add_strategy"]},"field":{"type":"string","enum":["spot_start","futures_start","future_spot","pricing_futures"]},"scenario_id":{"type":"string"},"strategy_id":{"type":"string"},"date":{"type":"string"},"amount":{"type":"string"},"quote_ref":{"type":"string"},"accept_stale_as_assumption":{"type":"boolean"},"purchase_batches":{"type":"array","maxItems":20,"items":{"type":"object","properties":{"date":{"type":"string"},"tons":{"type":"integer"}},"required":["date","tons"],"additionalProperties":false}},"target_hedge_tons":{"type":"integer"},"scenario":{"type":"object","properties":{"name":{"type":"string"},"pricing_date":{"type":"string"},"future_spot_prices":{"type":"object","additionalProperties":{"anyOf":[{"type":"null"},{"type":"object","properties":{"amount":{"type":"string"},"business_date":{"type":"string"},"price_type":{"type":"string"},"usage":{"type":"string"},"source":{"type":"string"},"data_source_id":{"type":"string"},"provider_quote_id":{"type":"string"},"instrument":{"type":"string"},"region":{"type":"string"},"quote_basis":{"type":"string"},"currency":{"type":"string"},"unit":{"type":"string"},"observed_at":{"type":"string"},"available_at":{"type":"string"},"received_at":{"type":"string"},"revision":{"type":"string"},"market_status":{"type":"string","enum":["available","stale"]}},"required":["amount","price_type","usage","source"],"additionalProperties":false}]}},"pricing_futures":{"anyOf":[{"type":"null"},{"type":"object","properties":{"amount":{"type":"string"},"business_date":{"type":"string"},"price_type":{"type":"string"},"usage":{"type":"string"},"source":{"type":"string"},"data_source_id":{"type":"string"},"provider_quote_id":{"type":"string"},"instrument":{"type":"string"},"region":{"type":"string"},"quote_basis":{"type":"string"},"currency":{"type":"string"},"unit":{"type":"string"},"observed_at":{"type":"string"},"available_at":{"type":"string"},"received_at":{"type":"string"},"revision":{"type":"string"},"market_status":{"type":"string","enum":["available","stale"]}},"required":["amount","price_type","usage","source"],"additionalProperties":false}]}},"required":["name","pricing_date"],"additionalProperties":false},"strategy":{"type":"object","properties":{"name":{"type":"string"},"purchase_batches":{"type":"array","maxItems":20,"items":{"type":"object","properties":{"date":{"type":"string"},"tons":{"type":"integer"}},"required":["date","tons"],"additionalProperties":false}},"target_hedge_tons":{"type":"integer"}},"required":["name","purchase_batches","target_hedge_tons"],"additionalProperties":false}},"required":["operation"],"additionalProperties":false}}},"required":["selection","changes"],"additionalProperties":false}`)},
		{Name: "run_simulation", Description: "运行当前快照或有效提案的独立试算", Parameters: json.RawMessage(`{"type":"object","properties":{"selection":{"type":"string","enum":["draft","selected_run","trial"]},"proposal_ref":{"type":"string","minLength":1}},"required":["selection"],"additionalProperties":false}`)},
	}
}

type contextArgs struct {
	Selection string `json:"selection"`
}
type quoteArgs struct {
	DataSourceID string `json:"data_source_id"`
	Instrument   string `json:"instrument"`
	PriceType    string `json:"price_type"`
	Region       string `json:"region"`
	QuoteBasis   string `json:"quote_basis"`
	BusinessDate string `json:"business_date"`
	AsOf         string `json:"as_of"`
}
type change struct {
	Operation               string                   `json:"operation"`
	Field                   string                   `json:"field"`
	ScenarioID              string                   `json:"scenario_id"`
	StrategyID              string                   `json:"strategy_id"`
	Date                    string                   `json:"date"`
	Amount                  string                   `json:"amount"`
	QuoteRef                string                   `json:"quote_ref"`
	AcceptStaleAsAssumption *bool                    `json:"accept_stale_as_assumption"`
	PurchaseBatches         []simmodel.PurchaseBatch `json:"purchase_batches"`
	TargetHedgeTons         *int                     `json:"target_hedge_tons"`
	Scenario                *scenarioInput           `json:"scenario"`
	Strategy                *strategyInput           `json:"strategy"`
}
type scenarioInput struct {
	Name             string                          `json:"name"`
	PricingDate      string                          `json:"pricing_date"`
	FutureSpotPrices map[string]*simmodel.PriceInput `json:"future_spot_prices"`
	PricingFutures   *simmodel.PriceInput            `json:"pricing_futures"`
}
type strategyInput struct {
	Name            string                   `json:"name"`
	PurchaseBatches []simmodel.PurchaseBatch `json:"purchase_batches"`
	TargetHedgeTons *int                     `json:"target_hedge_tons"`
}
type proposeArgs struct {
	Selection string   `json:"selection"`
	Changes   []change `json:"changes"`
}
type runArgs struct {
	Selection   string `json:"selection"`
	ProposalRef string `json:"proposal_ref"`
}

func (s *Service) execute(ctx context.Context, state *runContext, name, raw string) (json.RawMessage, error) {
	switch name {
	case "get_simulation_context":
		return s.executeContextTool(ctx, state, raw)
	case "query_market_quotes":
		return s.executeQuoteTool(ctx, state, raw)
	case "propose_simulation_changes":
		return s.executeProposalTool(ctx, state, raw)
	case "run_simulation":
		return s.executeRunTool(ctx, state, raw)
	default:
		return nil, unavailable()
	}
}

func (s *Service) executeContextTool(ctx context.Context, state *runContext, raw string) (json.RawMessage, error) {
	var args contextArgs
	if err := decodeStrict(raw, &args); err != nil || args.Selection == "" {
		return nil, invalidArgs(err)
	}
	if args.Selection == "draft" {
		input := state.draft
		return encode(map[string]any{"draft_revision": input.DraftRevision, "run_id": "", "rule_version": input.RuleVersion, "initial_state": input.InitialState, "scenarios": input.Scenarios, "strategies": input.Strategies}), nil
	}
	if args.Selection != "selected_run" {
		return nil, invalidArgs(nil)
	}
	if state.selected == nil {
		return nil, unavailable()
	}
	if s.simulation == nil {
		return nil, errcode.ErrDependencyUnavailable
	}
	result, err := s.simulation.Run(ctx, state.selected.Snapshot.Input)
	if err != nil {
		return nil, err
	}
	if result.SnapshotID != state.selected.SnapshotID {
		return nil, errcode.ErrConflict.WithMsg("已选运行复算快照指纹不一致，请刷新后重试")
	}
	return encode(map[string]any{
		"draft_revision":   result.Snapshot.Input.DraftRevision,
		"run_id":           state.selected.RunID,
		"snapshot_id":      state.selected.SnapshotID,
		"rule_version":     result.Snapshot.RuleVersion,
		"scenario_results": result.ScenarioResults,
	}), nil
}

func (s *Service) executeQuoteTool(ctx context.Context, state *runContext, raw string) (json.RawMessage, error) {
	var args quoteArgs
	if err := decodeStrict(raw, &args); err != nil {
		return nil, invalidArgs(err)
	}
	if args.Instrument == "" || args.DataSourceID == "" || args.PriceType == "" || (args.BusinessDate == "" && args.AsOf == "") {
		return nil, invalidArgs(nil)
	}
	if s.market == nil {
		return nil, errcode.ErrMarketUpstreamUnavailable
	}
	result, err := s.market.QueryQuotes(ctx, marketmodel.QueryRequest{DataSourceID: args.DataSourceID, BusinessDate: args.BusinessDate, AsOf: args.AsOf, Items: []marketmodel.QueryItem{{Instrument: args.Instrument, PriceType: args.PriceType, Region: args.Region, QuoteBasis: args.QuoteBasis}}})
	if err != nil {
		return nil, err
	}
	if len(result.Quotes) != 1 {
		return nil, errcode.ErrMarketUpstreamUnavailable
	}
	ref := newRef()
	state.quotes[ref] = quoteReference{value: result.Quotes[0], sourceID: args.DataSourceID, businessDate: result.BusinessDate, expiresAt: state.now().Add(refLifetime)}
	return encode(map[string]any{"result": result, "quote_ref": ref}), nil
}

func (s *Service) executeProposalTool(ctx context.Context, state *runContext, raw string) (json.RawMessage, error) {
	var args proposeArgs
	if err := decodeStrict(raw, &args); err != nil || args.Selection == "" {
		return nil, invalidArgs(err)
	}
	base, baseRunID := cloneRunRequest(state.draft), ""
	if args.Selection == "selected_run" {
		if state.selected == nil {
			return nil, unavailable()
		}
		base, baseRunID = cloneRunRequest(state.selected.Snapshot.Input), state.selected.RunID
	} else if args.Selection != "draft" {
		return nil, invalidArgs(nil)
	}
	if len(args.Changes) == 0 || len(args.Changes) > 20 {
		return nil, invalidArgs(nil)
	}
	changes := make([]string, 0, len(args.Changes))
	pendingQuotes := map[string]bool{}
	for _, item := range args.Changes {
		if err := applyChange(&base, item, state.quotes, pendingQuotes, state.now); err != nil {
			return nil, err
		}
		changes = append(changes, changeLabel(item))
	}
	if s.simulation == nil {
		return nil, errcode.ErrDependencyUnavailable
	}
	validated, err := s.simulation.Run(ctx, cloneRunRequest(base))
	if err != nil {
		return nil, err
	}
	for quoteID := range pendingQuotes {
		quoteRef := state.quotes[quoteID]
		quoteRef.used = true
		state.quotes[quoteID] = quoteRef
	}
	validation := summarizeProposalValidation(validated)
	ref := newRef()
	state.proposals[ref] = proposalReference{value: proposal{input: validated.Snapshot.Input, changes: changes, baseRunID: baseRunID}, expiresAt: state.now().Add(refLifetime)}
	return encode(map[string]any{
		"proposal_ref": ref, "changes": changes, "base_run_id": baseRunID,
		"draft_revision": base.DraftRevision, "validation": validation, "issues": validation.Issues,
	}), nil
}

func (s *Service) executeRunTool(ctx context.Context, state *runContext, raw string) (json.RawMessage, error) {
	var args runArgs
	if err := decodeStrict(raw, &args); err != nil || args.Selection == "" {
		return nil, invalidArgs(err)
	}
	input, changes, baseRunID, err := selectRunInput(state, args)
	if err != nil {
		return nil, err
	}
	if s.simulation == nil {
		return nil, errcode.ErrDependencyUnavailable
	}
	result, err := s.simulation.Run(ctx, input)
	if err != nil {
		return nil, err
	}
	if args.Selection == "selected_run" && state.selected != nil && result.SnapshotID != state.selected.SnapshotID {
		return nil, errcode.ErrConflict.WithMsg("已选运行复算快照指纹不一致，请刷新后重试")
	}
	return encode(map[string]any{"run_id": result.RunID, "snapshot_id": result.SnapshotID, "base_run_id": baseRunID, "draft_revision": result.Snapshot.Input.DraftRevision, "changes": changes, "rule_version": result.Snapshot.RuleVersion, "result": result}), nil
}

func selectRunInput(state *runContext, args runArgs) (simmodel.RunRequest, []string, string, error) {
	input, changes, baseRunID := state.draft, []string{}, ""
	switch args.Selection {
	case "draft":
		if args.ProposalRef != "" {
			return input, nil, "", invalidArgs(nil)
		}
	case "selected_run":
		if state.selected == nil || args.ProposalRef != "" {
			return input, nil, "", unavailable()
		}
		input, baseRunID = state.selected.Snapshot.Input, state.selected.RunID
	case "trial":
		ref, ok := state.proposals[args.ProposalRef]
		if !ok || state.now().After(ref.expiresAt) {
			return input, nil, "", unavailable()
		}
		input, changes, baseRunID = ref.value.input, ref.value.changes, ref.value.baseRunID
	default:
		return input, nil, "", invalidArgs(nil)
	}
	return input, changes, baseRunID, nil
}

func cloneRunRequest(input simmodel.RunRequest) simmodel.RunRequest {
	out := input
	out.Scenarios = make([]simmodel.Scenario, len(input.Scenarios))
	for index, scenario := range input.Scenarios {
		out.Scenarios[index] = scenario
		if scenario.FutureSpotPrices != nil {
			out.Scenarios[index].FutureSpotPrices = make(map[string]*simmodel.PriceInput, len(scenario.FutureSpotPrices))
			for date, price := range scenario.FutureSpotPrices {
				if price == nil {
					out.Scenarios[index].FutureSpotPrices[date] = nil
					continue
				}
				copied := *price
				out.Scenarios[index].FutureSpotPrices[date] = &copied
			}
		}
		if scenario.PricingFutures != nil {
			copied := *scenario.PricingFutures
			out.Scenarios[index].PricingFutures = &copied
		}
	}
	out.Strategies = append([]simmodel.Strategy(nil), input.Strategies...)
	for index := range out.Strategies {
		out.Strategies[index].PurchaseBatches = append([]simmodel.PurchaseBatch(nil), input.Strategies[index].PurchaseBatches...)
	}
	if input.SwitchPoint != nil {
		copied := *input.SwitchPoint
		out.SwitchPoint = &copied
	}
	return out
}

func validAgentDate(value string) bool {
	if len(value) != len("2006-01-02") {
		return false
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

func decodeStrict(raw string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON")
	}
	return nil
}
func invalidArgs(error) error { return errcode.ErrBadRequest.WithMsg("Agent 工具参数无效") }
func unavailable() error {
	return errcode.ErrNotFound.WithMsg("引用在本次请求中不存在、已过期或无权访问")
}
func encode(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func newRef() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("ref-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
func toolErrorType(err error) string {
	var businessErr *errcode.Error
	if errors.As(err, &businessErr) {
		switch businessErr.Code {
		case errcode.ErrBadRequest.Code:
			return "invalid_arguments"
		case errcode.ErrNotFound.Code:
			return "reference_unavailable"
		case errcode.ErrConflict.Code:
			return "conflict"
		case errcode.ErrMarketTimeout.Code, errcode.ErrLLMTimeout.Code:
			return "timeout"
		case errcode.ErrMarketUpstreamUnavailable.Code, errcode.ErrLLMUnavailable.Code:
			return "upstream_unavailable"
		case errcode.ErrSimulationBudgetExceeded.Code, errcode.ErrLLMBudgetExceeded.Code:
			return "budget_exceeded"
		}
	}
	return "upstream_unavailable"
}

func toolMessage(err error) string {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e.Msg
	}
	return "工具暂时不可用，请检查行情来源或直接运行工作台推演"
}
func classifyModelError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return errcode.ErrLLMTimeout
	}
	return errcode.From(err)
}
func resultRuleVersion(data json.RawMessage) string {
	var v struct {
		RuleVersion string `json:"rule_version"`
	}
	_ = json.Unmarshal(data, &v)
	return v.RuleVersion
}

type proposalValidation struct {
	Status string           `json:"status"`
	Issues []simmodel.Issue `json:"issues"`
}

func summarizeProposalValidation(result *simmodel.RunResult) proposalValidation {
	validation := proposalValidation{Status: simmodel.StatusValid, Issues: []simmodel.Issue{}}
	hasMissing := false
	for _, scenario := range result.ScenarioResults {
		for _, entry := range scenario.Entries {
			switch entry.Status {
			case simmodel.StatusConstraintViolation:
				validation.Status = simmodel.StatusConstraintViolation
			case simmodel.StatusMissingOrInvalidInput:
				hasMissing = true
			}
			validation.Issues = append(validation.Issues, entry.Issues...)
		}
	}
	if validation.Status != simmodel.StatusConstraintViolation && hasMissing {
		validation.Status = simmodel.StatusMissingOrInvalidInput
	}
	return validation
}

func changeLabel(item change) string {
	parts := []string{item.Operation}
	for _, value := range []string{item.Field, item.ScenarioID, item.StrategyID, item.Date, item.Amount} {
		if value != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " ")
}

func applyChange(input *simmodel.RunRequest, item change, quotes map[string]quoteReference, pending map[string]bool, now func() time.Time) error {
	switch item.Operation {
	case "set_price", "use_quote":
		return applyPriceChange(input, item, quotes, pending, now)
	case "replace_strategy":
		return replaceStrategy(input, item)
	case "add_scenario":
		return addScenario(input, item)
	case "add_strategy":
		return addStrategy(input, item)
	default:
		return invalidArgs(nil)
	}
}

func applyPriceChange(input *simmodel.RunRequest, item change, quotes map[string]quoteReference, pending map[string]bool, now func() time.Time) error {
	if item.Field != "spot_start" && item.Field != "futures_start" && item.Field != "future_spot" && item.Field != "pricing_futures" {
		return invalidArgs(nil)
	}
	if item.StrategyID != "" || item.PurchaseBatches != nil || item.TargetHedgeTons != nil || item.Scenario != nil || item.Strategy != nil {
		return invalidArgs(nil)
	}
	if item.Field == "future_spot" {
		if !validAgentDate(item.Date) || item.Date < input.InitialState.StartDate || item.Date > input.InitialState.DeliveryDeadline {
			return invalidArgs(nil)
		}
	}
	price, err := changePrice(*input, item, quotes, pending, now)
	if err != nil {
		return err
	}
	if item.Field == "spot_start" || item.Field == "futures_start" {
		return applyInitialPrice(input, item, price)
	}
	return applyScenarioPrice(input, item, price)
}

func changePrice(input simmodel.RunRequest, item change, quotes map[string]quoteReference, pending map[string]bool, now func() time.Time) (simmodel.PriceInput, error) {
	usage := simmodel.UsageAssumption
	if item.Field == "spot_start" || item.Field == "futures_start" {
		usage = simmodel.UsageReference
	}
	switch item.Operation {
	case "set_price":
		return agentSetPrice(item, usage)
	case "use_quote":
		return quotePrice(input, item, quotes, pending, now)
	default:
		return simmodel.PriceInput{}, invalidArgs(nil)
	}
}

func agentSetPrice(item change, usage string) (simmodel.PriceInput, error) {
	if item.Amount == "" || item.QuoteRef != "" || item.AcceptStaleAsAssumption != nil || !validAgentPriceAmount(item.Amount) {
		return simmodel.PriceInput{}, invalidArgs(nil)
	}
	priceType := simmodel.PriceTypeSpotReference
	if strings.Contains(item.Field, "futures") {
		priceType = simmodel.PriceTypeFuturesReference
	}
	return simmodel.PriceInput{Amount: item.Amount, PriceType: priceType, Usage: usage, Source: simmodel.SourceAgent}, nil
}

func quotePrice(input simmodel.RunRequest, item change, quotes map[string]quoteReference, pending map[string]bool, now func() time.Time) (simmodel.PriceInput, error) {
	if item.QuoteRef == "" || item.Amount != "" {
		return simmodel.PriceInput{}, invalidArgs(nil)
	}
	ref, ok := quotes[item.QuoteRef]
	if !ok || ref.used || pending[item.QuoteRef] || now().After(ref.expiresAt) {
		return simmodel.PriceInput{}, unavailable()
	}
	quote := ref.value
	if quote.Amount == "" || (quote.Status != marketmodel.StatusAvailable && quote.Status != marketmodel.StatusStale) {
		return simmodel.PriceInput{}, unavailable()
	}
	usage, err := quoteUsage(item, quote.Status)
	if err != nil {
		return simmodel.PriceInput{}, err
	}
	if err := validateQuoteTarget(input, item, ref); err != nil {
		return simmodel.PriceInput{}, err
	}
	pending[item.QuoteRef] = true
	return simmodel.PriceInput{
		Amount: quote.Amount, PriceType: quote.PriceType, Usage: usage, Source: simmodel.SourceProvider,
		MarketStatus: quote.Status, DataSourceID: ref.sourceID, ProviderQuoteID: quote.ProviderQuoteID,
		Instrument: quote.Instrument, Region: quote.Region, QuoteBasis: quote.QuoteBasis,
		Currency: quote.Currency, Unit: quote.Unit, ObservedAt: quote.ObservedAt,
		AvailableAt: quote.AvailableAt, ReceivedAt: quote.ReceivedAt, Revision: quote.Revision,
	}, nil
}

func quoteUsage(item change, status string) (string, error) {
	if status == marketmodel.StatusStale {
		if item.AcceptStaleAsAssumption == nil || !*item.AcceptStaleAsAssumption {
			return "", invalidArgs(nil)
		}
		return simmodel.UsageAssumption, nil
	}
	if item.AcceptStaleAsAssumption != nil && *item.AcceptStaleAsAssumption {
		return "", invalidArgs(nil)
	}
	if item.Field == "spot_start" || item.Field == "futures_start" {
		return simmodel.UsageReference, nil
	}
	return simmodel.UsageAssumption, nil
}

func validateQuoteTarget(input simmodel.RunRequest, item change, ref quoteReference) error {
	if expectedDate, ok := quoteTargetDate(input, item); ok && ref.businessDate != "" && expectedDate != "" && ref.businessDate != expectedDate {
		return invalidArgs(nil)
	}
	if item.Field == "spot_start" || item.Field == "future_spot" {
		return validateSpotQuoteTarget(input, item, ref.value)
	}
	return validateFuturesQuoteTarget(input, ref.value)
}

func validateSpotQuoteTarget(input simmodel.RunRequest, item change, quote marketmodel.Quote) error {
	if quote.PriceType != marketmodel.PriceTypeSpotQuote || quote.Instrument != cornSpotInstrument {
		return invalidArgs(nil)
	}
	target, ok := existingTargetPrice(input, item)
	if !ok {
		return nil
	}
	for _, pair := range [][2]string{{target.Instrument, quote.Instrument}, {target.Region, quote.Region}, {target.QuoteBasis, quote.QuoteBasis}} {
		if pair[0] != "" && pair[0] != pair[1] {
			return invalidArgs(nil)
		}
	}
	return nil
}

func validateFuturesQuoteTarget(input simmodel.RunRequest, quote marketmodel.Quote) error {
	if quote.PriceType != marketmodel.PriceTypeFuturesTrade &&
		quote.PriceType != marketmodel.PriceTypeFuturesClose &&
		quote.PriceType != marketmodel.PriceTypeFuturesSettlement {
		return invalidArgs(nil)
	}
	if quote.Instrument != input.InitialState.FuturesContractCode {
		return invalidArgs(nil)
	}
	return nil
}

func quoteTargetDate(input simmodel.RunRequest, item change) (string, bool) {
	switch item.Field {
	case "spot_start", "futures_start":
		return input.InitialState.StartDate, true
	}
	for _, scenario := range input.Scenarios {
		if scenario.ID != item.ScenarioID {
			continue
		}
		if item.Field == "pricing_futures" {
			return scenario.PricingDate, true
		}
		if item.Field == "future_spot" {
			return item.Date, true
		}
	}
	return "", false
}

func existingTargetPrice(input simmodel.RunRequest, item change) (simmodel.PriceInput, bool) {
	switch item.Field {
	case "spot_start":
		return input.InitialState.SpotStart, true
	case "futures_start":
		return input.InitialState.FuturesStart, true
	}
	for _, scenario := range input.Scenarios {
		if scenario.ID != item.ScenarioID {
			continue
		}
		if item.Field == "pricing_futures" && scenario.PricingFutures != nil {
			return *scenario.PricingFutures, true
		}
		if item.Field == "future_spot" && scenario.FutureSpotPrices != nil && scenario.FutureSpotPrices[item.Date] != nil {
			return *scenario.FutureSpotPrices[item.Date], true
		}
	}
	return simmodel.PriceInput{}, false
}

func replaceStrategy(input *simmodel.RunRequest, item change) error {
	if item.StrategyID == "" || item.TargetHedgeTons == nil || item.PurchaseBatches == nil || item.Field != "" || item.ScenarioID != "" || item.Date != "" || item.Amount != "" || item.QuoteRef != "" || item.AcceptStaleAsAssumption != nil || item.Scenario != nil || item.Strategy != nil {
		return invalidArgs(nil)
	}
	for i := range input.Strategies {
		if input.Strategies[i].ID == item.StrategyID {
			input.Strategies[i].PurchaseBatches = append([]simmodel.PurchaseBatch(nil), item.PurchaseBatches...)
			input.Strategies[i].TargetHedgeTons = *item.TargetHedgeTons
			return nil
		}
	}
	return unavailable()
}

func addScenario(input *simmodel.RunRequest, item change) error {
	if item.Scenario == nil || item.Field != "" || item.ScenarioID != "" || item.StrategyID != "" || item.Date != "" || item.Amount != "" || item.QuoteRef != "" || item.AcceptStaleAsAssumption != nil || item.PurchaseBatches != nil || item.TargetHedgeTons != nil || item.Strategy != nil {
		return invalidArgs(nil)
	}
	if strings.TrimSpace(item.Scenario.Name) == "" {
		return invalidArgs(nil)
	}
	scenario := simmodel.Scenario{
		ID:          newAgentScenarioID(input),
		Name:        item.Scenario.Name,
		PricingDate: item.Scenario.PricingDate,
	}
	if item.Scenario.FutureSpotPrices != nil {
		scenario.FutureSpotPrices = make(map[string]*simmodel.PriceInput, len(item.Scenario.FutureSpotPrices))
		for date, price := range item.Scenario.FutureSpotPrices {
			if price == nil {
				scenario.FutureSpotPrices[date] = nil
				continue
			}
			normalized, err := normalizeAgentScenarioPrice(*price, date, true)
			if err != nil {
				return err
			}
			scenario.FutureSpotPrices[date] = &normalized
		}
	}
	if item.Scenario.PricingFutures != nil {
		normalized, err := normalizeAgentScenarioPrice(*item.Scenario.PricingFutures, item.Scenario.PricingDate, false)
		if err != nil {
			return err
		}
		scenario.PricingFutures = &normalized
	}
	input.Scenarios = append(input.Scenarios, scenario)
	return nil
}

func addStrategy(input *simmodel.RunRequest, item change) error {
	if item.Strategy == nil || item.Field != "" || item.ScenarioID != "" || item.StrategyID != "" || item.Date != "" || item.Amount != "" || item.QuoteRef != "" || item.AcceptStaleAsAssumption != nil || item.PurchaseBatches != nil || item.TargetHedgeTons != nil || item.Scenario != nil {
		return invalidArgs(nil)
	}
	if strings.TrimSpace(item.Strategy.Name) == "" || item.Strategy.PurchaseBatches == nil || item.Strategy.TargetHedgeTons == nil {
		return invalidArgs(nil)
	}
	input.Strategies = append(input.Strategies, simmodel.Strategy{
		ID:              newAgentStrategyID(input),
		Name:            item.Strategy.Name,
		PurchaseBatches: append([]simmodel.PurchaseBatch(nil), item.Strategy.PurchaseBatches...),
		TargetHedgeTons: *item.Strategy.TargetHedgeTons,
	})
	return nil
}

func newAgentScenarioID(input *simmodel.RunRequest) string {
	for {
		id := "agent-scenario-" + newRef()
		exists := false
		for _, scenario := range input.Scenarios {
			if scenario.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			return id
		}
	}
}

func newAgentStrategyID(input *simmodel.RunRequest) string {
	for {
		id := "agent-strategy-" + newRef()
		exists := false
		for _, strategy := range input.Strategies {
			if strategy.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			return id
		}
	}
}

func normalizeAgentScenarioPrice(price simmodel.PriceInput, businessDate string, spot bool) (simmodel.PriceInput, error) {
	if price.Source == simmodel.SourceProvider || price.DataSourceID != "" || price.ProviderQuoteID != "" ||
		price.ObservedAt != "" || price.AvailableAt != "" || price.ReceivedAt != "" ||
		price.Revision != "" || price.MarketStatus != "" {
		return simmodel.PriceInput{}, invalidArgs(nil)
	}
	if !validAgentPriceAmount(price.Amount) {
		return simmodel.PriceInput{}, invalidArgs(nil)
	}
	priceType := simmodel.PriceTypeFuturesReference
	if spot {
		priceType = simmodel.PriceTypeSpotReference
	}
	return simmodel.PriceInput{
		Amount:       price.Amount,
		BusinessDate: businessDate,
		PriceType:    priceType,
		Usage:        simmodel.UsageAssumption,
		Source:       simmodel.SourceAgent,
	}, nil
}

func validAgentPriceAmount(value string) bool {
	if value == "" || strings.HasPrefix(value, "-") {
		return false
	}
	intPart, fracPart, hasDot := strings.Cut(value, ".")
	if intPart == "" || (hasDot && (fracPart == "" || len(fracPart) > 2)) {
		return false
	}
	if !agentDigitsOnly(intPart) || !agentDigitsOnly(fracPart) {
		return false
	}
	return strings.Trim(intPart, "0") != "" || strings.Trim(fracPart, "0") != ""
}

func agentDigitsOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func applyInitialPrice(input *simmodel.RunRequest, item change, price simmodel.PriceInput) error {
	if item.ScenarioID != "" || item.Date != "" {
		return invalidArgs(nil)
	}
	price.BusinessDate = input.InitialState.StartDate
	if item.Field == "spot_start" {
		input.InitialState.SpotStart = price
		return nil
	}
	input.InitialState.FuturesStart = price
	return nil
}

func applyScenarioPrice(input *simmodel.RunRequest, item change, price simmodel.PriceInput) error {
	if item.ScenarioID == "" {
		return invalidArgs(nil)
	}
	for i := range input.Scenarios {
		scenario := &input.Scenarios[i]
		if scenario.ID != item.ScenarioID {
			continue
		}
		if item.Field == "pricing_futures" {
			if item.Date != "" {
				return invalidArgs(nil)
			}
			price.BusinessDate = scenario.PricingDate
			scenario.PricingFutures = &price
			return nil
		}
		if item.Date == "" {
			return invalidArgs(nil)
		}
		if scenario.FutureSpotPrices == nil {
			scenario.FutureSpotPrices = map[string]*simmodel.PriceInput{}
		}
		scenario.FutureSpotPrices[item.Date] = &price
		return nil
	}
	return unavailable()
}
