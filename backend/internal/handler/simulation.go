package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	"github.com/ccnuzw/trading-platform/internal/pkg/response"
	simulation "github.com/ccnuzw/trading-platform/internal/service/simulation"
)

// maxSimulationBodyBytes 是推演请求体的字节上限。
//
// 先限字节数再解析 JSON：一次运行最多带上百个候选与情景，请求体仍应在百 KB 级，
// 超限请求在绑定阶段就挡掉，不进 service（架构设计第 5 节「生成与去重」）。
const maxSimulationBodyBytes = 1 << 20

// SimulationHandler 提供推演领域的候选生成、情景展开与运行接口。
//
// 三个接口都需要登录：路由挂在鉴权分组下，用户身份由中间件保证。首期推演不落库、
// 不读写用户数据，所以 service 不需要用户 ID，只接收请求上下文与输入。
type SimulationHandler struct {
	svc *simulation.Service
}

// NewSimulationHandler 构造推演 handler。
func NewSimulationHandler(svc *simulation.Service) *SimulationHandler {
	return &SimulationHandler{svc: svc}
}

// Candidates 按采购日期、分批与套保档位展开候选方案。
func (h *SimulationHandler) Candidates(c *gin.Context) {
	var req simmodel.CandidateRequest
	if err := bindSimulationJSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.GenerateCandidates(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Scenarios 按显式增减量展开情景。
func (h *SimulationHandler) Scenarios(c *gin.Context) {
	var req simmodel.ScenarioExpandRequest
	if err := bindSimulationJSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.ExpandScenarios(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Run 评估全部情景与候选方案并返回比较结果。
func (h *SimulationHandler) Run(c *gin.Context) {
	var req simmodel.RunRequest
	if err := bindSimulationJSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.Run(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// bindSimulationJSON 限制请求体大小后绑定 JSON。
//
// 格式错误与超限都属于请求失败，且只回一条可读提示：字段级的问题留给 service 的
// 业务校验，那里能给出「哪个字段不合法」的准确定位。
func bindSimulationJSON(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSimulationBodyBytes)
	if err := c.ShouldBindJSON(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errcode.ErrBadRequest.WithMsg("请求体超过 1MB 上限，请缩小输入后重试")
		}
		return errcode.ErrBadRequest.WithMsg("请求体格式不正确，需要合法的 JSON 对象")
	}
	return nil
}
