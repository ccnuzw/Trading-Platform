package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/trading-platform/internal/agent/llm"
	"github.com/ccnuzw/trading-platform/internal/handler"
	"github.com/ccnuzw/trading-platform/internal/middleware"
	"github.com/ccnuzw/trading-platform/internal/model"
	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
	workbenchagent "github.com/ccnuzw/trading-platform/internal/service/workbench_agent"
)

type handlerAgentResolver struct{ provider llm.Provider }

func (r handlerAgentResolver) ResolveAgentModel(context.Context, uint64) (llm.Provider, string, error) {
	return r.provider, "fake-model", nil
}

type handlerAgentProvider struct{ calls int }

func (p *handlerAgentProvider) Chat(context.Context, llm.Request) (*llm.Response, error) {
	p.calls++
	if p.calls == 1 {
		return &llm.Response{ToolCalls: []llm.ToolCall{{ID: "call-1", Name: "get_simulation_context", Arguments: `{"selection":"draft"}`}}}, nil
	}
	return nil, context.DeadlineExceeded
}

func (*handlerAgentProvider) Stream(context.Context, llm.Request, func(llm.Delta) error) (*llm.Response, error) {
	return nil, nil
}

func (*handlerAgentProvider) ListModels(context.Context) ([]llm.ModelInfo, error) { return nil, nil }

func workbenchAgentEngine(provider llm.Provider) *gin.Engine {
	svc := workbenchagent.NewService(handlerAgentResolver{provider: provider}, nil, simulation.NewService(), discardLogger())
	h := handler.NewWorkbenchAgentHandler(svc)
	engine := newEngine(func(e *gin.Engine) {
		v1 := e.Group("/api/v1")
		authed := v1.Group("", middleware.Auth(authTestSecret, "trading-platform", &stateStore{role: model.RoleUser, version: 1, status: model.UserStatusActive}))
		authed.POST("/simulation/agent", h.Run)
	})
	return engine
}

func TestWorkbenchAgentHandler_SelectedRunRevisionMismatchRejectsBeforeModelCall(t *testing.T) {
	provider := &handlerAgentProvider{}
	engine := workbenchAgentEngine(provider)

	var input simmodel.RunRequest
	if err := json.Unmarshal([]byte(simulationRunJSON), &input); err != nil {
		t.Fatal(err)
	}
	input.RuleVersion = simmodel.RuleVersionCornBasisSaleV1
	selectedInput := input
	selectedInput.DraftRevision++
	direct, err := simulation.NewService().Run(context.Background(), selectedInput)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{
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
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulation/agent", string(body), bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("已选运行快照版本冲突应返回 409，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if response.Code != errcode.ErrConflict.Code {
		t.Fatalf("应返回冲突业务码 %d，实际 %d", errcode.ErrConflict.Code, response.Code)
	}
	if provider.calls != 0 {
		t.Fatalf("已选运行快照版本冲突不应调用模型，实际调用 %d 次", provider.calls)
	}
}

func TestWorkbenchAgentHandler_ErrorPreservesCompletedTools(t *testing.T) {
	provider := &handlerAgentProvider{}
	engine := workbenchAgentEngine(provider)
	body := `{"question":"分析当前草稿","draft_revision":7,"draft":` + simulationRunJSON + `}`
	rec := doJSON(engine, http.MethodPost, "/api/v1/simulation/agent", body, bearer(signAs(t, 1, model.RoleUser)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("模型超时应返回 503，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Code int `json:"code"`
		Data struct {
			Tools []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"tools"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if response.Code != errcode.ErrLLMTimeout.Code {
		t.Fatalf("应返回模型超时业务码 %d，实际 %d", errcode.ErrLLMTimeout.Code, response.Code)
	}
	if len(response.Data.Tools) != 1 || response.Data.Tools[0].Name != "get_simulation_context" || response.Data.Tools[0].Status != "ok" {
		t.Fatalf("错误响应应保留此前成功工具结果：%+v", response.Data.Tools)
	}
}
