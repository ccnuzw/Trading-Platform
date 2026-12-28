package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	"github.com/ccnuzw/trading-platform/internal/pkg/reqctx"
	"github.com/ccnuzw/trading-platform/internal/pkg/response"
	workbenchagent "github.com/ccnuzw/trading-platform/internal/service/workbench_agent"
)

// WorkbenchAgentHandler 提供需要登录的工作台 Agent 接口。
type WorkbenchAgentHandler struct{ svc *workbenchagent.Service }

// NewWorkbenchAgentHandler 构造工作台 Agent handler。
func NewWorkbenchAgentHandler(svc *workbenchagent.Service) *WorkbenchAgentHandler {
	return &WorkbenchAgentHandler{svc: svc}
}

// Run 执行一次工作台 Agent 请求。
func (h *WorkbenchAgentHandler) Run(c *gin.Context) {
	var req workbenchagent.Request
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("Agent 请求格式不正确或超过 1MB"))
		return
	}
	req.UserID = c.GetUint64(reqctx.UserID)
	req.RequestID = c.GetString(reqctx.RequestID)
	result, err := h.svc.Run(c.Request.Context(), req)
	if err != nil {
		if result != nil && len(result.Tools) > 0 {
			response.Fail(c, err, result)
			return
		}
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}
