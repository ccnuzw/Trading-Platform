// Package market 是行情查询领域的应用服务层：校验查询、调用供应商适配器、
// 判断时效、维护最近成功缓存并归一化报价状态。
//
// 查询服务不依赖 HTTP 框架与数据库；适配器通过本包声明的窄接口注入，
// 依赖在 initialize/app.go 统一组装（架构设计第 6 节）。
package market

import (
	"context"
	"sync"
	"time"

	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
)

// 查询服务的默认边界。
const (
	// DefaultMaxAge 是来源未配置时效标准时的默认最大报价年龄。
	DefaultMaxAge = 24 * time.Hour
	// DefaultTimeout 是来源未配置超时时的默认单次上游调用超时。
	DefaultTimeout = 2 * time.Second
	// MaxQueryItems 是单次行情查询允许的报价项数量上限。
	MaxQueryItems = 50
	// MaxCacheEntries 是最近成功报价缓存的最大查询键数量。
	MaxCacheEntries = 500
	// MaxCachedRevisions 是每个查询键保留的最近报价版本数。
	MaxCachedRevisions = 8
)

// Provider 是供应商适配器需要实现的查询合同。
//
// 由使用方（本服务）声明，适配器负责外部 HTTP、字段映射、单位转换与错误翻译。
type Provider interface {
	// QueryQuotes 按查询参数返回标准化报价；超时、限流与上游不可用返回 ProviderError。
	QueryQuotes(ctx context.Context, query marketmodel.ProviderQuery) (marketmodel.ProviderResult, error)
}

// Source 是一个已启用的行情来源配置与适配器。
type Source struct {
	// ID 是来源标识。
	ID string
	// Name 是来源展示名。
	Name string
	// Adapter 是适配器类型名。
	Adapter string
	// MaxAge 是报价时效标准；非正时使用 DefaultMaxAge。
	MaxAge time.Duration
	// Timeout 是单次上游调用超时；非正时使用 DefaultTimeout。
	Timeout time.Duration
	// Provider 是供应商适配器。
	Provider Provider
}

// Service 提供行情来源列表与报价查询。
type Service struct {
	sources map[string]Source
	order   []string
	clock   func() time.Time
	mu      sync.Mutex
	cache   map[string][]marketmodel.Quote
}

// NewService 构造行情查询服务；clock 为 nil 时使用系统时钟。
func NewService(sources []Source, clock func() time.Time) *Service {
	if clock == nil {
		clock = time.Now
	}
	svc := &Service{
		sources: make(map[string]Source, len(sources)),
		order:   make([]string, 0, len(sources)),
		clock:   clock,
		cache:   make(map[string][]marketmodel.Quote),
	}
	for _, source := range sources {
		if source.ID == "" || source.Provider == nil {
			continue
		}
		if source.MaxAge <= 0 {
			source.MaxAge = DefaultMaxAge
		}
		if source.Timeout <= 0 {
			source.Timeout = DefaultTimeout
		}
		if _, exists := svc.sources[source.ID]; !exists {
			svc.order = append(svc.order, source.ID)
		}
		svc.sources[source.ID] = source
	}
	return svc
}

// Sources 返回启用的行情来源，按配置顺序排列。
func (s *Service) Sources() []marketmodel.Source {
	out := make([]marketmodel.Source, 0, len(s.order))
	for _, id := range s.order {
		source := s.sources[id]
		out = append(out, marketmodel.Source{ID: source.ID, Name: source.Name, Adapter: source.Adapter})
	}
	return out
}

// checkContext 响应请求取消与超时。
func checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return errcode.ErrMarketCanceled.WithCause(err)
	}
	return nil
}
