// Package fixture 提供不依赖外部网络的本地固定响应行情适配器。
//
// 适配器只模拟供应商的外部行为：平台合约到供应商代码的显式映射、单位转换、
// 按查询时点返回已可得的最新修订版本，以及缺价与无法映射状态。它不绑定任何
// 商业行情 API，后续接入真实供应商时实现同一 QueryQuotes 合同并替换配置即可，
// 推演核心与查询服务无需改动。
package fixture

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	marketmodel "github.com/ccnuzw/trading-platform/internal/model/market"
)

// 固定响应使用的业务常量。
const (
	dateLayout       = "2006-01-02"
	spotInstrument   = "corn"
	spotRegion       = "吉林"
	spotQuoteBasis   = "含税到厂"
	spotProviderCode = "CORN-JL-DELIVERED"
	currencyCNY      = "CNY"
	unitYuanPerTon   = "元/吨"
	unitYuanPerTonID = "yuan_per_ton"
	unitFenPerKgID   = "fen_per_kg"
)

// fixedZone 返回固定响应使用的时区：东八区。
func fixedZone() *time.Location {
	return time.FixedZone("CST", 8*60*60)
}

// futuresSymbols 是平台期货合约到供应商代码的显式映射。
func futuresSymbols() map[string]string {
	return map[string]string{
		"C2705": "DCE.C2705",
		"C2709": "DCE.C2709",
	}
}

// observation 是供应商原始响应中的一条观测记录。
type observation struct {
	rawAmount   string
	rawUnit     string
	currency    string
	observedAt  time.Time
	availableAt time.Time
	quoteID     string
	revision    string
}

// observationKey 按供应商代码、价格类型与业务日期索引观测记录。
type observationKey struct {
	symbol      string
	priceType   string
	businessDay string
}

// Adapter 是本地固定响应适配器。
type Adapter struct {
	observations map[observationKey][]observation
}

// New 构造本地固定响应适配器。
func New() *Adapter {
	return &Adapter{observations: buildObservations()}
}

// QueryQuotes 按平台查询项返回标准化报价。
func (a *Adapter) QueryQuotes(ctx context.Context, query marketmodel.ProviderQuery) (marketmodel.ProviderResult, error) {
	if err := ctx.Err(); err != nil {
		return marketmodel.ProviderResult{}, err
	}
	quotes := make([]marketmodel.ProviderQuote, 0, len(query.Items))
	for index, item := range query.Items {
		quotes = append(quotes, a.queryItem(query, index, item))
	}
	return marketmodel.ProviderResult{Quotes: quotes}, nil
}

// queryItem 处理一项查询：映射代码、定位观测、转换单位。
func (a *Adapter) queryItem(query marketmodel.ProviderQuery, index int, item marketmodel.QueryItem) marketmodel.ProviderQuote {
	base := marketmodel.ProviderQuote{QueryIndex: index}
	symbol, unmappable := mapSymbol(item)
	if unmappable != "" {
		base.Status = marketmodel.StatusUnmappable
		base.StatusReason = marketmodel.ReasonInstrumentUnmapped
		base.Message = unmappable
		return base
	}
	if item.PriceType == marketmodel.PriceTypeSpotQuote && !matchesSpotScope(item) {
		base.Status = marketmodel.StatusMissing
		base.StatusReason = marketmodel.ReasonNoQuote
		base.Message = fmt.Sprintf("来源没有 %s 地区 / %s 口径的现货报价", item.Region, item.QuoteBasis)
		return base
	}
	businessDay := resolveBusinessDate(query)
	if businessDay == "" {
		base.Status = marketmodel.StatusMissing
		base.StatusReason = marketmodel.ReasonNoQuote
		base.Message = "缺少业务日期，无法定位报价"
		return base
	}
	selected, found := a.selectObservation(symbol, item.PriceType, businessDay, query.AsOf)
	if !found {
		base.Status = marketmodel.StatusMissing
		base.StatusReason = marketmodel.ReasonNoQuote
		base.Message = fmt.Sprintf("%s 在 %s 没有 %s 报价", item.Instrument, businessDay, item.PriceType)
		return base
	}
	return convertObservation(base, symbol, selected)
}

// mapSymbol 把平台标识显式映射到供应商代码；无法映射时返回原因。
func mapSymbol(item marketmodel.QueryItem) (string, string) {
	if item.PriceType == marketmodel.PriceTypeSpotQuote {
		if item.Instrument != spotInstrument {
			return "", fmt.Sprintf("平台商品 %s 不是现货玉米，无法映射到现货报价", item.Instrument)
		}
		return spotProviderCode, ""
	}
	symbol, ok := futuresSymbols()[item.Instrument]
	if !ok {
		return "", fmt.Sprintf("平台合约 %s 未配置到供应商代码的映射", item.Instrument)
	}
	return symbol, ""
}

// matchesSpotScope 判断现货地区与报价口径是否在本地固定响应覆盖范围内。
func matchesSpotScope(item marketmodel.QueryItem) bool {
	if item.Region != spotRegion {
		return false
	}
	return item.QuoteBasis == "" || item.QuoteBasis == spotQuoteBasis
}

// resolveBusinessDate 返回请求的业务日期；未提供时按东八区从查询时点推导。
func resolveBusinessDate(query marketmodel.ProviderQuery) string {
	if query.BusinessDate != "" {
		return query.BusinessDate
	}
	if query.AsOf.IsZero() {
		return ""
	}
	return query.AsOf.In(fixedZone()).Format(dateLayout)
}

// selectObservation 选出业务日期匹配且查询时点已可得的最新一条观测。
func (a *Adapter) selectObservation(symbol, priceType, businessDay string, asOf time.Time) (observation, bool) {
	key := observationKey{symbol: symbol, priceType: priceType, businessDay: businessDay}
	var selected observation
	found := false
	for _, item := range a.observations[key] {
		if !asOf.IsZero() && item.availableAt.After(asOf) {
			continue
		}
		selected = item
		found = true
	}
	return selected, found
}

// convertObservation 把供应商原始观测转换为平台标准化报价。
func convertObservation(base marketmodel.ProviderQuote, symbol string, item observation) marketmodel.ProviderQuote {
	base.ProviderSymbol = symbol
	base.ProviderQuoteID = item.quoteID
	base.Revision = item.revision
	base.ObservedAt = item.observedAt
	base.AvailableAt = item.availableAt
	if item.currency != currencyCNY {
		base.Status = marketmodel.StatusUnmappable
		base.StatusReason = marketmodel.ReasonCurrencyUnsupported
		base.Message = fmt.Sprintf("供应商币种 %s 无法转换为 %s", item.currency, currencyCNY)
		return base
	}
	amount, ok := convertToYuanPerTon(item.rawAmount, item.rawUnit)
	if !ok {
		base.Status = marketmodel.StatusUnmappable
		base.StatusReason = marketmodel.ReasonUnitUnsupported
		base.Message = fmt.Sprintf("供应商计价单位 %s 无法转换为 %s", item.rawUnit, unitYuanPerTon)
		return base
	}
	base.Status = marketmodel.StatusAvailable
	base.Amount = amount
	base.Currency = currencyCNY
	base.Unit = unitYuanPerTon
	return base
}

// convertToYuanPerTon 把供应商原始金额与单位转换为元/吨的两位小数文本。
func convertToYuanPerTon(raw, unit string) (string, bool) {
	hundredths, ok := parseHundredths(raw)
	if !ok || hundredths <= 0 {
		return "", false
	}
	switch unit {
	case unitYuanPerTonID:
	case unitFenPerKgID:
		if hundredths > (1<<62)/10 {
			return "", false
		}
		hundredths *= 10
	default:
		return "", false
	}
	return formatHundredths(hundredths), true
}

// parseHundredths 把正十进制文本解析成整数百分位。
func parseHundredths(raw string) (int64, bool) {
	text := strings.TrimSpace(raw)
	if text == "" || strings.HasPrefix(text, "-") {
		return 0, false
	}
	intPart, fracPart, hasDot := strings.Cut(text, ".")
	if intPart == "" || (hasDot && fracPart == "") || len(fracPart) > 2 {
		return 0, false
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || whole < 0 {
		return 0, false
	}
	frac, ok := parseFraction(fracPart)
	if !ok {
		return 0, false
	}
	return whole*100 + frac, true
}

// parseFraction 把零到两位小数转成百分位数值。
func parseFraction(text string) (int64, bool) {
	if text == "" {
		return 0, true
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return 0, false
		}
	}
	switch len(text) {
	case 1:
		return int64(text[0]-'0') * 10, true
	case 2:
		return int64(text[0]-'0')*10 + int64(text[1]-'0'), true
	default:
		return 0, false
	}
}

// formatHundredths 把整数百分位格式化成两位小数文本。
func formatHundredths(value int64) string {
	whole := value / 100
	frac := value % 100
	return fmt.Sprintf("%d.%02d", whole, frac)
}

// buildObservations 构造本地固定响应数据集。
//
// 2027-03-30 的 C2705 收盘价有两次可得版本：查询时点早于修订可得时间时返回
// 首次版本，晚于修订可得时间时返回修订版本，用于验证修订与历史可得性过滤。
func buildObservations() map[observationKey][]observation {
	data := make(map[observationKey][]observation)
	add := func(symbol, priceType, day, raw, unit string, hour, minute int, quoteID, revision string) {
		key := observationKey{symbol: symbol, priceType: priceType, businessDay: day}
		dayStart, err := time.ParseInLocation(dateLayout, day, fixedZone())
		if err != nil {
			return
		}
		observed := dayStart.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
		available := observed.Add(5 * time.Minute)
		data[key] = append(data[key], observation{
			rawAmount:   raw,
			rawUnit:     unit,
			currency:    currencyCNY,
			observedAt:  observed,
			availableAt: available,
			quoteID:     quoteID,
			revision:    revision,
		})
	}
	add(spotProviderCode, marketmodel.PriceTypeSpotQuote, "2027-03-01", "238.00", unitFenPerKgID, 14, 30, "q-spot-20270301-1", "spot-20270301-r1")
	add(spotProviderCode, marketmodel.PriceTypeSpotQuote, "2027-03-30", "247.00", unitFenPerKgID, 14, 30, "q-spot-20270330-1", "spot-20270330-r1")
	add("DCE.C2705", marketmodel.PriceTypeFuturesClose, "2027-03-01", "2300.00", unitYuanPerTonID, 15, 0, "q-close-20270301-1", "close-20270301-r1")
	add("DCE.C2705", marketmodel.PriceTypeFuturesSettlement, "2027-03-01", "2310.00", unitYuanPerTonID, 15, 30, "q-settle-20270301-1", "settle-20270301-r1")
	add("DCE.C2705", marketmodel.PriceTypeFuturesClose, "2027-03-30", "2450.00", unitYuanPerTonID, 15, 0, "q-close-20270330-1", "close-20270330-r1")
	add("DCE.C2705", marketmodel.PriceTypeFuturesClose, "2027-03-30", "2460.00", unitYuanPerTonID, 16, 0, "q-close-20270330-2", "close-20270330-r2")
	add("DCE.C2705", marketmodel.PriceTypeFuturesSettlement, "2027-03-30", "2465.00", unitYuanPerTonID, 15, 30, "q-settle-20270330-1", "settle-20270330-r1")
	add("DCE.C2709", marketmodel.PriceTypeFuturesClose, "2027-03-01", "2400.00", unitYuanPerTonID, 15, 0, "q-close-20270301-c2709", "close-20270301-c2709-r1")
	return data
}
