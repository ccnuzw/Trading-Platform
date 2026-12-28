// Package market 定义行情查询领域的类型、状态与供应商错误合同。
//
// 本包不依赖任何 internal 包（A1）。报价查询只处理标准化后的行情数据：
// 外部 HTTP、字段映射、单位转换和错误翻译由供应商适配器完成，查询服务负责
// 校验、时效判断、缓存回退与状态归一化（第三方数据设计第 2 节）。
package market

import (
	"errors"
	"fmt"
	"time"
)

// 行情价格类型。现货报价与期货成交价、收盘价、结算价各自保留类型。
const (
	// PriceTypeSpotQuote 是现货报价。
	PriceTypeSpotQuote = "spot_quote"
	// PriceTypeFuturesTrade 是期货成交价。
	PriceTypeFuturesTrade = "futures_trade"
	// PriceTypeFuturesClose 是期货收盘价。
	PriceTypeFuturesClose = "futures_close"
	// PriceTypeFuturesSettlement 是期货结算价。
	PriceTypeFuturesSettlement = "futures_settlement"
)

// 标准化报价状态。
const (
	// StatusAvailable 表示报价在查询时点可用且未过期。
	StatusAvailable = "available"
	// StatusStale 表示报价存在但超过来源时效标准，或来自上游失败时的最近成功缓存。
	StatusStale = "stale"
	// StatusMissing 表示来源没有该报价，或报价在查询时点尚不可得。
	StatusMissing = "missing"
	// StatusUnmappable 表示平台合约或地区口径无法映射，或币种、单位无法转换。
	StatusUnmappable = "unmappable"
)

// 报价状态原因码。reason 给程序判断，message 给用户阅读。
const (
	// ReasonInstrumentUnmapped 表示平台合约无法映射到供应商代码。
	ReasonInstrumentUnmapped = "instrument_unmapped"
	// ReasonNoQuote 表示来源没有该合约与日期的报价。
	ReasonNoQuote = "no_quote"
	// ReasonNoAvailableQuote 表示查询时点还没有已可得报价。
	ReasonNoAvailableQuote = "no_available_quote"
	// ReasonUnitUnsupported 表示供应商计价单位无法转换到元/吨。
	ReasonUnitUnsupported = "unit_unsupported"
	// ReasonCurrencyUnsupported 表示供应商币种不是人民币。
	ReasonCurrencyUnsupported = "currency_unsupported"
	// ReasonInvalidQuote 表示供应商报价数值或时间字段无法使用。
	ReasonInvalidQuote = "invalid_quote"
	// ReasonNotYetAvailable 表示报价在查询时点尚未可得。
	ReasonNotYetAvailable = "not_yet_available"
	// ReasonQuoteExpired 表示报价超过来源时效标准。
	ReasonQuoteExpired = "quote_expired"
	// ReasonUpstreamUnavailable 表示上游不可用且没有可用的缓存报价。
	ReasonUpstreamUnavailable = "upstream_unavailable"
)

// ProviderErrorKind 是供应商适配器返回的错误种类。
type ProviderErrorKind string

// 供应商错误种类。超时、限流和上游不可用按服务错误返回（架构设计第 6 节）。
const (
	// ProviderErrorTimeout 表示供应商响应超时。
	ProviderErrorTimeout ProviderErrorKind = "timeout"
	// ProviderErrorRateLimited 表示供应商限流。
	ProviderErrorRateLimited ProviderErrorKind = "rate_limited"
	// ProviderErrorUpstreamUnavailable 表示供应商 5xx 或网络不可用。
	ProviderErrorUpstreamUnavailable ProviderErrorKind = "upstream_unavailable"
	// ProviderErrorBadResponse 表示供应商响应无法解析。
	ProviderErrorBadResponse ProviderErrorKind = "bad_response"
)

// ProviderError 是适配器向服务层报告的供应商错误。
//
// 适配器只描述失败种类与内部原因，服务层负责翻译成统一业务错误并决定是否回退缓存。
type ProviderError struct {
	// Kind 是失败种类，见 ProviderErrorXxx 常量。
	Kind ProviderErrorKind
	// Cause 是内部原始错误，只用于排查，不透传给用户。
	Cause error
}

// Error 实现 error 接口。
func (e *ProviderError) Error() string {
	if e.Cause == nil {
		return fmt.Sprintf("行情供应商错误: %s", e.Kind)
	}
	return fmt.Sprintf("行情供应商错误: %s: %v", e.Kind, e.Cause)
}

// Unwrap 返回被包装的原始错误，供 errors.Is / errors.As 穿透。
func (e *ProviderError) Unwrap() error {
	return e.Cause
}

// Source 是一个已配置的行情来源。
type Source struct {
	// ID 是服务端配置的来源标识，也是查询与快照引用的 data_source_id。
	ID string `json:"id"`
	// Name 是来源展示名。
	Name string `json:"name"`
	// Adapter 是适配器类型，例如 fixture。
	Adapter string `json:"adapter"`
}

// SourceList 是可用行情来源列表。
type SourceList struct {
	// Sources 是启用的行情来源，按配置顺序排列。
	Sources []Source `json:"sources"`
}

// QueryItem 是一项报价查询目标。
type QueryItem struct {
	// Instrument 是平台商品或合约标识：现货为商品标识，期货为合约代码。
	Instrument string `json:"instrument"`
	// PriceType 是行情价格类型，取 spot_quote、futures_trade、futures_close 或 futures_settlement。
	PriceType string `json:"price_type"`
	// Region 是现货报价地区，现货报价必填。
	Region string `json:"region,omitempty"`
	// QuoteBasis 是现货报价口径，例如含税到厂。
	QuoteBasis string `json:"quote_basis,omitempty"`
}

// QueryRequest 是行情查询请求。
type QueryRequest struct {
	// DataSourceID 是服务端配置的行情来源标识。
	DataSourceID string `json:"data_source_id"`
	// AsOf 是查询时点，RFC 3339；用于时效判断与历史可得性过滤。
	AsOf string `json:"as_of,omitempty"`
	// BusinessDate 是报价对应的业务日期，YYYY-MM-DD；与 AsOf 至少提供一个。
	BusinessDate string `json:"business_date,omitempty"`
	// Items 是本次要查询的报价项。
	Items []QueryItem `json:"items"`
}

// Quote 是一项标准化后的报价及其状态。
type Quote struct {
	// QueryIndex 对应请求 items 的下标。
	QueryIndex int `json:"query_index"`
	// Instrument 是平台商品或合约标识。
	Instrument string `json:"instrument"`
	// PriceType 是行情价格类型。
	PriceType string `json:"price_type"`
	// Region 是现货地区。
	Region string `json:"region,omitempty"`
	// QuoteBasis 是现货报价口径。
	QuoteBasis string `json:"quote_basis,omitempty"`
	// Status 取 available、stale、missing 或 unmappable。
	Status string `json:"status"`
	// StatusReason 是状态原因码，可用时省略。
	StatusReason string `json:"status_reason,omitempty"`
	// Message 是面向用户的说明。
	Message string `json:"message,omitempty"`
	// Amount 是标准化后的价格，元/吨，最多两位小数；缺价或无法映射时省略。
	Amount string `json:"amount,omitempty"`
	// Currency 是币种，标准化后为 CNY。
	Currency string `json:"currency,omitempty"`
	// Unit 是计价单位，标准化后为 元/吨。
	Unit string `json:"unit,omitempty"`
	// ProviderSymbol 是适配器映射到的供应商代码。
	ProviderSymbol string `json:"provider_symbol,omitempty"`
	// ProviderQuoteID 是供应商报价标识（若供应商提供）。
	ProviderQuoteID string `json:"provider_quote_id,omitempty"`
	// ObservedAt 是数据观测时间，RFC 3339。
	ObservedAt string `json:"observed_at,omitempty"`
	// AvailableAt 是数据可得时间，RFC 3339。
	AvailableAt string `json:"available_at,omitempty"`
	// ReceivedAt 是平台接收时间，RFC 3339。
	ReceivedAt string `json:"received_at,omitempty"`
	// Revision 是供应商修订标识或本次收到的版本。
	Revision string `json:"revision,omitempty"`
	// FromCache 表示该报价来自最近一次成功缓存。
	FromCache bool `json:"from_cache,omitempty"`
	// FallbackReason 是回退缓存的供应商失败种类。
	FallbackReason string `json:"fallback_reason,omitempty"`
}

// QueryResult 是一次行情查询的结果。
type QueryResult struct {
	// DataSourceID 是本次查询的来源标识。
	DataSourceID string `json:"data_source_id"`
	// SourceName 是来源展示名。
	SourceName string `json:"source_name"`
	// AsOf 是规范化后的查询时点。
	AsOf string `json:"as_of,omitempty"`
	// BusinessDate 是本次查询的业务日期；仅提供 AsOf 时按东八区从 AsOf 推导。
	BusinessDate string `json:"business_date,omitempty"`
	// FallbackReason 表示本次结果因上游失败回退了缓存。
	FallbackReason string `json:"fallback_reason,omitempty"`
	// Quotes 按请求 items 顺序返回各项报价。
	Quotes []Quote `json:"quotes"`
}

// ProviderQuery 是服务层交给适配器的查询参数。
//
// AsOf 为零值表示请求没有提供查询时点；BusinessDate 为空时由适配器按
// ResolveBusinessDate 的业务日规则从 AsOf 推导。适配器只负责映射、转换与错误翻译。
type ProviderQuery struct {
	// DataSourceID 是来源标识。
	DataSourceID string
	// BusinessDate 是业务日期，可为空。
	BusinessDate string
	// AsOf 是查询时点，零值表示未提供。
	AsOf Time
	// Items 是待查询项。
	Items []QueryItem
}

// Time 是服务层与适配器共享的时间类型别名，避免适配器直接依赖服务层类型。
type Time = time.Time

// ProviderQuote 是适配器返回的一项标准化报价。
//
// Amount 必须是已转换到 CNY、元/吨的两位小数文本；Status 取 available、missing
// 或 unmappable。适配器不判断 stale，时效由服务层按来源标准计算。
type ProviderQuote struct {
	// QueryIndex 对应 ProviderQuery.Items 的下标。
	QueryIndex int
	// Status 取 available、missing 或 unmappable。
	Status string
	// StatusReason 是状态原因码。
	StatusReason string
	// Message 是面向用户的说明。
	Message string
	// Amount 是标准化后的价格，元/吨。
	Amount string
	// Currency 是标准化币种，应为 CNY。
	Currency string
	// Unit 是标准化单位，应为 元/吨。
	Unit string
	// ProviderSymbol 是供应商代码。
	ProviderSymbol string
	// ProviderQuoteID 是供应商报价标识。
	ProviderQuoteID string
	// ObservedAt 是数据观测时间，零值表示未提供。
	ObservedAt Time
	// AvailableAt 是数据可得时间，零值表示未提供。
	AvailableAt Time
	// Revision 是修订标识。
	Revision string
}

// ProviderResult 是适配器返回的查询结果。
type ProviderResult struct {
	// Quotes 与请求 items 一一对应，QueryIndex 指向下标。
	Quotes []ProviderQuote
}

// IsProviderErrorKind 判断错误是否属于可回退缓存的供应商失败。
func IsProviderErrorKind(err error, kind ProviderErrorKind) bool {
	var providerErr *ProviderError
	return errors.As(err, &providerErr) && providerErr.Kind == kind
}
