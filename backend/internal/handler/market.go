package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
	"github.com/ccnuzw/trading-platform/internal/pkg/response"
	market "github.com/ccnuzw/trading-platform/internal/service/market"
)

// maxMarketBodyBytes 是行情查询请求体的字节上限。
//
// 单次最多查询 50 项报价，请求体应在 KB 级；超限请求在绑定阶段就挡掉。
const maxMarketBodyBytes = 1 << 20

// MarketHandler 提供行情来源列表与报价查询接口。
//
// 两个接口都需要登录；来源由服务端配置解析，用户只传来源标识与查询项。
type MarketHandler struct {
	svc *market.Service
}

// NewMarketHandler 构造行情 handler。
func NewMarketHandler(svc *market.Service) *MarketHandler {
	return &MarketHandler{svc: svc}
}

// Sources 返回服务端已启用的行情来源。
func (h *MarketHandler) Sources(c *gin.Context) {
	response.OK(c, marketmodel.SourceList{Sources: h.svc.Sources()})
}

// Quotes 按来源与查询项返回标准化报价。
func (h *MarketHandler) Quotes(c *gin.Context) {
	var req marketmodel.QueryRequest
	if err := bindMarketJSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.QueryQuotes(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// bindMarketJSON 限制请求体大小后绑定 JSON。
func bindMarketJSON(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMarketBodyBytes)
	if err := c.ShouldBindJSON(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errcode.ErrBadRequest.WithMsg("请求体超过 1MB 上限，请减少查询项后重试")
		}
		return errcode.ErrBadRequest.WithMsg("请求体格式不正确，需要合法的 JSON 对象")
	}
	return nil
}
