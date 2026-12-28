package market

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
)

// 标准化报价使用的币种与单位。
const (
	currencyCNY    = "CNY"
	unitYuanPerTon = "元/吨"
	dateLayout     = "2006-01-02"
)

// queryParams 是校验并解析后的查询时间参数。
type queryParams struct {
	asOf         time.Time
	hasAsOf      bool
	businessDate string
}

// QueryQuotes 按来源与查询项返回标准化报价。
//
// 超时、限流和上游不可用优先回退到最近一次成功报价；没有可用缓存时按服务错误返回。
// 报价时效按来源时效标准与显式查询时点判断（第三方数据设计第 2 节）。
func (s *Service) QueryQuotes(ctx context.Context, req marketmodel.QueryRequest) (*marketmodel.QueryResult, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	params, err := validateQueryRequest(req)
	if err != nil {
		return nil, err
	}
	source, ok := s.sources[req.DataSourceID]
	if !ok {
		return nil, badRequest("行情来源 %s 不存在或未启用", req.DataSourceID)
	}
	providerQuery := marketmodel.ProviderQuery{
		DataSourceID: source.ID,
		BusinessDate: params.businessDate,
		AsOf:         params.asOf,
		Items:        append([]marketmodel.QueryItem(nil), req.Items...),
	}
	result, err := invokeProvider(ctx, source, providerQuery)
	if err != nil {
		return s.handleProviderFailure(ctx, source, req, params, err)
	}
	return s.buildResult(source, req, params, result), nil
}

// validateQueryRequest 校验来源外的请求形状：时间条件与查询项。
func validateQueryRequest(req marketmodel.QueryRequest) (queryParams, error) {
	params, err := validateQueryTime(req.BusinessDate, req.AsOf)
	if err != nil {
		return queryParams{}, err
	}
	if err := validateQueryItems(req.Items); err != nil {
		return queryParams{}, err
	}
	return params, nil
}

// validateQueryTime 校验业务日期与查询时点，至少提供一个。
func validateQueryTime(businessDate, asOf string) (queryParams, error) {
	if businessDate == "" && asOf == "" {
		return queryParams{}, badRequest("business_date 与 as_of 至少提供一个")
	}
	params := queryParams{businessDate: businessDate}
	if businessDate != "" && !validDate(businessDate) {
		return queryParams{}, badRequest("business_date 不是合法的 YYYY-MM-DD 日期")
	}
	if asOf == "" {
		return params, nil
	}
	parsed, err := time.Parse(time.RFC3339, asOf)
	if err != nil {
		return queryParams{}, badRequest("as_of 必须是带时区偏移的 RFC 3339 时间")
	}
	params.asOf = parsed
	params.hasAsOf = true
	// 仅提供查询时点时，按与适配器一致的业务日规则解析业务日期，
	// 供缓存键、适配器查询参数与结果回显共用，避免调用方时区导致跨业务日串价。
	if params.businessDate == "" {
		params.businessDate = marketmodel.ResolveBusinessDate("", parsed)
	}
	return params, nil
}

// validateQueryItems 校验查询项数量、标识与价格类型。
func validateQueryItems(items []marketmodel.QueryItem) error {
	if len(items) == 0 {
		return badRequest("items 不能为空")
	}
	if len(items) > MaxQueryItems {
		return badRequest("单次最多查询 %d 项报价，当前为 %d 项", MaxQueryItems, len(items))
	}
	for index, item := range items {
		if item.Instrument == "" {
			return badRequest("items[%d].instrument 不能为空", index)
		}
		if !allowedPriceType(item.PriceType) {
			return badRequest("items[%d].price_type 应为 spot_quote、futures_trade、futures_close 或 futures_settlement", index)
		}
		if item.PriceType == marketmodel.PriceTypeSpotQuote && item.Region == "" {
			return badRequest("items[%d] 是现货报价，region 不能为空", index)
		}
		if item.PriceType == marketmodel.PriceTypeSpotQuote && item.QuoteBasis == "" {
			return badRequest("items[%d] 是现货报价，quote_basis 不能为空", index)
		}
	}
	return nil
}

// allowedPriceType 判断行情价格类型是否受支持。
func allowedPriceType(priceType string) bool {
	switch priceType {
	case marketmodel.PriceTypeSpotQuote,
		marketmodel.PriceTypeFuturesTrade,
		marketmodel.PriceTypeFuturesClose,
		marketmodel.PriceTypeFuturesSettlement:
		return true
	default:
		return false
	}
}

// validDate 判断 s 是否是合法的 YYYY-MM-DD 业务日期。
func validDate(s string) bool {
	if len(s) != len(dateLayout) {
		return false
	}
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// invokeProvider 在来源超时约束下调用适配器。
func invokeProvider(ctx context.Context, source Source, query marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	providerCtx := ctx
	var cancel context.CancelFunc
	if source.Timeout > 0 {
		providerCtx, cancel = context.WithTimeout(ctx, source.Timeout)
		defer cancel()
	}
	return source.Provider.QueryQuotes(providerCtx, query)
}

// handleProviderFailure 把适配器失败转换为缓存回退或业务错误。
func (s *Service) handleProviderFailure(ctx context.Context, source Source, req marketmodel.QueryRequest, params queryParams, err error) (*marketmodel.QueryResult, error) {
	if ctx.Err() != nil {
		return nil, errcode.ErrMarketCanceled.WithCause(ctx.Err())
	}
	if kind, ok := providerFailureKind(err); ok {
		if result, hit := s.fallbackResult(source, req, params, kind); hit {
			return result, nil
		}
	}
	return nil, translateProviderError(err)
}

// providerFailureKind 识别可回退缓存的供应商失败种类。
func providerFailureKind(err error) (marketmodel.ProviderErrorKind, bool) {
	var providerErr *marketmodel.ProviderError
	if errors.As(err, &providerErr) {
		switch providerErr.Kind {
		case marketmodel.ProviderErrorTimeout,
			marketmodel.ProviderErrorRateLimited,
			marketmodel.ProviderErrorUpstreamUnavailable,
			marketmodel.ProviderErrorBadResponse:
			return providerErr.Kind, true
		default:
			return "", false
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return marketmodel.ProviderErrorTimeout, true
	}
	return "", false
}

// translateProviderError 把适配器错误翻译为统一业务错误。
func translateProviderError(err error) error {
	var providerErr *marketmodel.ProviderError
	if errors.As(err, &providerErr) {
		switch providerErr.Kind {
		case marketmodel.ProviderErrorTimeout:
			return errcode.ErrMarketTimeout.WithCause(err)
		case marketmodel.ProviderErrorRateLimited:
			return errcode.ErrMarketRateLimited.WithCause(err)
		default:
			return errcode.ErrMarketUpstreamUnavailable.WithCause(err)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errcode.ErrMarketTimeout.WithCause(err)
	}
	if errors.Is(err, context.Canceled) {
		return errcode.ErrMarketCanceled.WithCause(err)
	}
	return errcode.ErrMarketUpstreamUnavailable.WithCause(err)
}

// fallbackReason 把供应商失败种类转成回退原因码。
func fallbackReason(kind marketmodel.ProviderErrorKind) string {
	if kind == marketmodel.ProviderErrorBadResponse {
		return string(marketmodel.ProviderErrorUpstreamUnavailable)
	}
	return string(kind)
}

// fallbackResult 用最近成功缓存组装上游失败时的降级结果。
func (s *Service) fallbackResult(source Source, req marketmodel.QueryRequest, params queryParams, kind marketmodel.ProviderErrorKind) (*marketmodel.QueryResult, bool) {
	quotes := make([]marketmodel.Quote, 0, len(req.Items))
	hit := false
	asOf := params.asOf
	if !params.hasAsOf {
		asOf = s.clock()
	}
	for index, item := range req.Items {
		cached, ok := s.getCached(s.cacheKey(source.ID, params, item), asOf)
		if !ok {
			quotes = append(quotes, statusQuote(baseQuote(index, item), marketmodel.StatusMissing,
				marketmodel.ReasonUpstreamUnavailable, "上游不可用且没有可用的缓存报价"))
			continue
		}
		hit = true
		fallback := cached
		fallback.QueryIndex = index
		fallback.Status = marketmodel.StatusStale
		fallback.StatusReason = marketmodel.ReasonQuoteExpired
		fallback.Message = "上游不可用，返回最近一次成功报价"
		fallback.FromCache = true
		fallback.FallbackReason = fallbackReason(kind)
		quotes = append(quotes, fallback)
	}
	if !hit {
		return nil, false
	}
	return &marketmodel.QueryResult{
		DataSourceID:   source.ID,
		SourceName:     source.Name,
		AsOf:           formatAsOf(params),
		BusinessDate:   params.businessDate,
		FallbackReason: fallbackReason(kind),
		Quotes:         quotes,
	}, true
}

// buildResult 把适配器结果归一化为对外报价，并更新最近成功缓存。
func (s *Service) buildResult(source Source, req marketmodel.QueryRequest, params queryParams, result marketmodel.ProviderResult) *marketmodel.QueryResult {
	now := s.clock()
	byIndex := make(map[int]marketmodel.ProviderQuote, len(result.Quotes))
	for _, quote := range result.Quotes {
		if _, exists := byIndex[quote.QueryIndex]; !exists {
			byIndex[quote.QueryIndex] = quote
		}
	}
	quotes := make([]marketmodel.Quote, 0, len(req.Items))
	for index, item := range req.Items {
		providerQuote, ok := byIndex[index]
		if !ok {
			quotes = append(quotes, statusQuote(baseQuote(index, item), marketmodel.StatusMissing,
				marketmodel.ReasonNoQuote, "上游未返回该报价"))
			continue
		}
		quote := normalizeQuote(source, index, item, providerQuote, params, now)
		if quote.Amount != "" && (quote.Status == marketmodel.StatusAvailable || quote.Status == marketmodel.StatusStale) {
			s.setCached(s.cacheKey(source.ID, params, item), quote)
		}
		quotes = append(quotes, quote)
	}
	return &marketmodel.QueryResult{
		DataSourceID: source.ID,
		SourceName:   source.Name,
		AsOf:         formatAsOf(params),
		BusinessDate: params.businessDate,
		Quotes:       quotes,
	}
}

// normalizeQuote 校验适配器返回的标准化报价并判断时效与历史可得性。
func normalizeQuote(source Source, index int, item marketmodel.QueryItem, pq marketmodel.ProviderQuote, params queryParams, now time.Time) marketmodel.Quote {
	quote := baseQuote(index, item)
	quote.ProviderSymbol = pq.ProviderSymbol
	quote.ProviderQuoteID = pq.ProviderQuoteID
	quote.Revision = pq.Revision
	quote.ObservedAt = formatTime(pq.ObservedAt)
	quote.AvailableAt = formatTime(pq.AvailableAt)
	if pq.Status == marketmodel.StatusMissing || pq.Status == marketmodel.StatusUnmappable {
		return statusQuote(quote, pq.Status, pq.StatusReason, pq.Message)
	}
	if pq.Status != "" && pq.Status != marketmodel.StatusAvailable {
		return statusQuote(quote, marketmodel.StatusMissing, marketmodel.ReasonNoQuote, "供应商返回了无法识别的报价状态")
	}
	if pq.Currency != currencyCNY {
		return statusQuote(quote, marketmodel.StatusUnmappable, marketmodel.ReasonCurrencyUnsupported,
			fmt.Sprintf("供应商币种 %s 无法转换为 %s", pq.Currency, currencyCNY))
	}
	if pq.Unit != unitYuanPerTon {
		return statusQuote(quote, marketmodel.StatusUnmappable, marketmodel.ReasonUnitUnsupported,
			fmt.Sprintf("供应商计价单位 %s 无法转换为 %s", pq.Unit, unitYuanPerTon))
	}
	if !validQuoteAmount(pq.Amount) {
		return statusQuote(quote, marketmodel.StatusUnmappable, marketmodel.ReasonInvalidQuote, "供应商报价数值无效或非正")
	}
	if pq.ObservedAt.IsZero() {
		return statusQuote(quote, marketmodel.StatusUnmappable, marketmodel.ReasonInvalidQuote, "供应商报价缺少观测时间")
	}
	reference := referenceTime(pq)
	if params.hasAsOf && reference.After(params.asOf) {
		return statusQuote(quote, marketmodel.StatusMissing, marketmodel.ReasonNotYetAvailable, "查询时点该报价尚不可得")
	}
	asOf := params.asOf
	if !params.hasAsOf {
		asOf = now
	}
	if reference.After(asOf) {
		return statusQuote(quote, marketmodel.StatusMissing, marketmodel.ReasonNotYetAvailable, "查询时点该报价尚不可得")
	}

	quote.Amount = pq.Amount
	quote.Currency = pq.Currency
	quote.Unit = pq.Unit
	quote.ReceivedAt = now.Format(time.RFC3339)
	quote.Status = marketmodel.StatusAvailable
	if isStale(source, pq, params, now) {
		quote.Status = marketmodel.StatusStale
		quote.StatusReason = marketmodel.ReasonQuoteExpired
		quote.Message = fmt.Sprintf("报价已超过来源时效标准 %s", source.MaxAge)
	}
	return quote
}

// baseQuote 填入一项报价的查询键。
func baseQuote(index int, item marketmodel.QueryItem) marketmodel.Quote {
	return marketmodel.Quote{
		QueryIndex: index,
		Instrument: item.Instrument,
		PriceType:  item.PriceType,
		Region:     item.Region,
		QuoteBasis: item.QuoteBasis,
	}
}

// statusQuote 设置状态并清空金额字段：缺价或无法映射不填零、不显示价格。
func statusQuote(quote marketmodel.Quote, status, reason, message string) marketmodel.Quote {
	quote.Status = status
	quote.StatusReason = reason
	quote.Message = message
	quote.Amount = ""
	quote.Currency = ""
	quote.Unit = ""
	return quote
}

// referenceTime 返回判断可得性与时效的参考时间：优先可得时间，缺失时退回观测时间。
func referenceTime(pq marketmodel.ProviderQuote) time.Time {
	if !pq.AvailableAt.IsZero() {
		return pq.AvailableAt
	}
	return pq.ObservedAt
}

// isStale 按来源时效标准与显式查询时点判断报价是否过期。
func isStale(source Source, pq marketmodel.ProviderQuote, params queryParams, now time.Time) bool {
	asOf := now
	if params.hasAsOf {
		asOf = params.asOf
	}
	return asOf.Sub(referenceTime(pq)) > source.MaxAge
}

// validQuoteAmount 判断报价是否是正的最多两位小数文本。
func validQuoteAmount(value string) bool {
	if value == "" {
		return false
	}
	intPart, fracPart, hasDot := strings.Cut(value, ".")
	if intPart == "" || (hasDot && (fracPart == "" || len(fracPart) > 2)) {
		return false
	}
	if !digitsOnly(intPart) || !digitsOnly(fracPart) {
		return false
	}
	return strings.Trim(intPart, "0") != "" || strings.Trim(fracPart, "0") != ""
}

// digitsOnly 判断字符串只由数字组成。
func digitsOnly(s string) bool {
	for index := 0; index < len(s); index++ {
		if s[index] < '0' || s[index] > '9' {
			return false
		}
	}
	return true
}

// formatTime 把时间格式化为 RFC 3339；零值返回空串。
func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

// formatAsOf 返回规范化后的查询时点。
func formatAsOf(params queryParams) string {
	if !params.hasAsOf {
		return ""
	}
	return params.asOf.Format(time.RFC3339)
}

// cacheKey 构造缓存键：包含数据源、已解析的业务日期与报价口径。
func (s *Service) cacheKey(sourceID string, params queryParams, item marketmodel.QueryItem) string {
	return strings.Join([]string{
		sourceID, params.businessDate, item.Instrument, item.PriceType, item.Region, item.QuoteBasis,
	}, "|")
}

// getCached 读取最近成功报价。
func (s *Service) getCached(key string, asOf time.Time) (marketmodel.Quote, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	revisions := s.cache[key]
	for index := len(revisions) - 1; index >= 0; index-- {
		quote := revisions[index]
		availableAt, err := time.Parse(time.RFC3339, quote.AvailableAt)
		if err != nil {
			availableAt, err = time.Parse(time.RFC3339, quote.ObservedAt)
		}
		if err == nil && !availableAt.After(asOf) {
			return quote, true
		}
	}
	return marketmodel.Quote{}, false
}

// setCached 写入最近成功报价版本；键数与每键版本数都有上限。
func (s *Service) setCached(key string, quote marketmodel.Quote) {
	s.mu.Lock()
	defer s.mu.Unlock()
	revisions, exists := s.cache[key]
	if !exists && len(s.cache) >= MaxCacheEntries {
		s.cache = make(map[string][]marketmodel.Quote)
		revisions = nil
	}
	if len(revisions) > 0 {
		last := revisions[len(revisions)-1]
		if last.Revision == quote.Revision && last.AvailableAt == quote.AvailableAt && last.ObservedAt == quote.ObservedAt {
			revisions[len(revisions)-1] = quote
			s.cache[key] = revisions
			return
		}
	}
	revisions = append(revisions, quote)
	if len(revisions) > MaxCachedRevisions {
		revisions = revisions[len(revisions)-MaxCachedRevisions:]
	}
	s.cache[key] = revisions
}

// badRequest 生成带可读说明的请求错误。
func badRequest(format string, args ...any) error {
	return errcode.ErrBadRequest.WithMsg(fmt.Sprintf(format, args...))
}
