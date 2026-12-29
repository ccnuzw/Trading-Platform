package simulation

import (
	"fmt"
	"sort"
	"time"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
	"github.com/ccnuzw/trading-platform/internal/pkg/errcode"
)

// dateLayout 是业务日期格式。格式固定且补零，所以日期可以直接按字符串比较大小。
const dateLayout = "2006-01-02"

// badRequest 生成带字段定位的请求错误。
//
// 统一失败外壳只有 code、msg、request_id，所以字段名与限制提示编码在 msg 里（架构设计第 5 节）。
func badRequest(format string, args ...any) error {
	return errcode.ErrBadRequest.WithMsg(fmt.Sprintf(format, args...))
}

// budgetExceeded 生成规模超限错误；msg 里写明实际数量与允许范围，用户才知道怎么缩小输入。
func budgetExceeded(format string, args ...any) error {
	return errcode.ErrSimulationBudgetExceeded.WithMsg(fmt.Sprintf(format, args...))
}

// validDate 判断 s 是否是合法的 YYYY-MM-DD 业务日期。
func validDate(s string) bool {
	if len(s) != len(dateLayout) {
		return false
	}
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// validateHeader 校验输入格式版本与案例类型；版本不可用属于整次拒绝。
func validateHeader(schemaVersion int, caseType string) error {
	if schemaVersion != simmodel.SchemaVersion {
		return errcode.ErrSimulationSchemaVersionUnsupported.WithMsg(fmt.Sprintf(
			"输入格式版本 %d 不可用，当前支持 %d", schemaVersion, simmodel.SchemaVersion))
	}
	if caseType != simmodel.CaseTypeCornBasisSale {
		return badRequest("不支持的案例类型 %s，首期仅支持 %s", caseType, simmodel.CaseTypeCornBasisSale)
	}
	return nil
}

// resolveRuleVersion 解析规则版本；省略时补当前版本，不可用时整次拒绝。
//
// 规则版本决定计算行为，不能悄悄按当前版本执行别人的旧快照（第 4 节「状态与版本」）。
func resolveRuleVersion(requested string) (string, error) {
	if requested == "" || requested == currentRuleVersion {
		return currentRuleVersion, nil
	}
	if requested == simmodel.RuleVersionCornBasisSaleV1 {
		return requested, nil
	}
	return "", errcode.ErrSimulationRuleVersionUnsupported.WithMsg(fmt.Sprintf(
		"规则版本 %s 不可用，当前支持 %s", requested, currentRuleVersion))
}

// validateInitialState 校验初始状态；任何一项不成立都整次拒绝。
func validateInitialState(state simmodel.InitialState) error {
	if err := validateStateDates(state); err != nil {
		return err
	}
	if err := validatePurchaseCutoff(state); err != nil {
		return err
	}
	if err := validateStateNumbers(state); err != nil {
		return err
	}
	if err := validateSubstitutePricingRule(state.SubstitutePricingRule); err != nil {
		return err
	}
	return validateStatePrices(state)
}

// validateSubstitutePricingRule 校验逾期代点价规则；空值表示采用首期默认规则并在规范化时写入快照。
func validateSubstitutePricingRule(rule simmodel.SubstitutePricingRule) error {
	if rule.Type == "" {
		if rule.Description != "" {
			return badRequest("initial_state.substitute_pricing_rule.type 为空时不能填写 description")
		}
		return nil
	}
	switch rule.Type {
	case simmodel.SubstitutePricingDeadlineCloseOrNextTradingDay:
		if rule.Description != "" {
			return badRequest("默认代点价规则不需要 description")
		}
		return nil
	case simmodel.SubstitutePricingContractRule:
		if rule.Description == "" {
			return badRequest("合同自定义代点价规则必须填写 initial_state.substitute_pricing_rule.description")
		}
		return nil
	default:
		return badRequest("initial_state.substitute_pricing_rule.type 应为 %s 或 %s",
			simmodel.SubstitutePricingDeadlineCloseOrNextTradingDay, simmodel.SubstitutePricingContractRule)
	}
}

// validatePurchaseCutoff 校验或补齐已采快照截止时点，避免计算依赖运行时日期。
func validatePurchaseCutoff(state simmodel.InitialState) error {
	if state.PurchaseCutoffAt == "" {
		return nil
	}
	cutoff, err := time.Parse(time.RFC3339, state.PurchaseCutoffAt)
	if err != nil {
		return badRequest("initial_state.purchase_cutoff_at 必须是带时区偏移的 RFC 3339 时间")
	}
	start, err := time.ParseInLocation(dateLayout, state.StartDate, shanghaiLocation())
	if err != nil {
		return badRequest("初始状态 start_date 不是合法日期")
	}
	if !cutoff.Equal(start) {
		return badRequest("initial_state.purchase_cutoff_at 必须是 start_date 当日 00:00:00 Asia/Shanghai")
	}
	return nil
}

func shanghaiLocation() *time.Location {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		// Go 的时区数据库通常随运行时提供；固定 +08:00 保证脱离系统 tzdata 也可复现。
		return time.FixedZone("Asia/Shanghai", 8*60*60)
	}
	return location
}

// normalizeInitialState 固定截止时点并返回可写入快照的初始状态。
func normalizeInitialState(state simmodel.InitialState) simmodel.InitialState {
	if state.SubstitutePricingRule.Type == "" {
		state.SubstitutePricingRule.Type = simmodel.SubstitutePricingDeadlineCloseOrNextTradingDay
	}
	if state.PurchaseCutoffAt == "" {
		start, err := time.ParseInLocation(dateLayout, state.StartDate, shanghaiLocation())
		if err == nil {
			state.PurchaseCutoffAt = start.Format(time.RFC3339)
		}
		return state
	}
	if cutoff, err := time.Parse(time.RFC3339, state.PurchaseCutoffAt); err == nil {
		state.PurchaseCutoffAt = cutoff.In(shanghaiLocation()).Format(time.RFC3339)
	}
	return state
}

// validateStateDates 校验初始状态的日期格式与先后顺序。
func validateStateDates(state simmodel.InitialState) error {
	dates := []struct {
		field string
		value string
	}{
		{"start_date", state.StartDate},
		{"pricing_start_date", state.PricingStartDate},
		{"pricing_deadline", state.PricingDeadline},
		{"delivery_deadline", state.DeliveryDeadline},
	}
	for _, item := range dates {
		if !validDate(item.value) {
			return badRequest("初始状态 %s 不是合法的 YYYY-MM-DD 日期", item.field)
		}
	}
	// 窗口与截止日有序是后续所有日期比较的前提，顺序不对时先拦住。
	if state.PricingStartDate > state.PricingDeadline {
		return badRequest("初始状态 pricing_start_date 不能晚于 pricing_deadline")
	}
	if state.PricingDeadline > state.DeliveryDeadline {
		return badRequest("初始状态 pricing_deadline 不能晚于 delivery_deadline")
	}
	if state.StartDate > state.PricingDeadline {
		return badRequest("初始状态 start_date 不能晚于 pricing_deadline")
	}
	return nil
}

// validateStateNumbers 校验初始状态的数量、成本与合约参数。
func validateStateNumbers(state simmodel.InitialState) error {
	if state.SaleTons <= 0 {
		return badRequest("初始状态 sale_tons 必须为正整数")
	}
	if state.PurchasedTons < 0 || state.PurchasedTons > state.SaleTons {
		return badRequest("初始状态 purchased_tons 必须在 0 与 sale_tons 之间")
	}
	if _, err := parseCents(state.ContractBasis); err != nil {
		return badRequest("初始状态 contract_basis 必须是最多两位小数的十进制数")
	}
	if state.ContractMultiplier <= 0 {
		return badRequest("初始状态 contract_multiplier 必须为正整数")
	}
	if state.FuturesContractCode == "" {
		return badRequest("初始状态 futures_contract_code 不能为空")
	}
	return validatePurchasedCost(state)
}

// validatePurchasedCost 校验已采购加权成本：有已采量时必填，为 0 时可省略。
func validatePurchasedCost(state simmodel.InitialState) error {
	if state.PurchasedUnitCost == "" {
		if state.PurchasedTons > 0 {
			return badRequest("已采购吨数大于 0 时 initial_state.purchased_unit_cost 不能为空")
		}
		return nil
	}
	// 已采量为 0 时填了成本也要求是正数：脏值留着会让界面显示和计算对不上。
	cost, err := parseCents(state.PurchasedUnitCost)
	if err != nil || cost <= 0 {
		return badRequest("initial_state.purchased_unit_cost 必须为正数，最多两位小数")
	}
	return nil
}

// validateStatePrices 校验起点价格；起点价格属于初始状态，金额无效要整次拒绝。
func validateStatePrices(state simmodel.InitialState) error {
	if err := validatePriceInput(state.SpotStart, simmodel.FieldSpotStart, state.StartDate, true); err != nil {
		return err
	}
	if err := validatePriceInput(state.FuturesStart, simmodel.FieldFuturesStart, state.StartDate, false); err != nil {
		return err
	}
	if amount, err := parseCents(state.SpotStart.Amount); err != nil || amount <= 0 {
		return badRequest("%s 的金额必须为正数，最多两位小数", simmodel.FieldSpotStart)
	}
	if amount, err := parseCents(state.FuturesStart.Amount); err != nil || amount <= 0 {
		return badRequest("%s 的金额必须为正数，最多两位小数", simmodel.FieldFuturesStart)
	}
	return nil
}

// validatePriceInput 校验一项价格的类型、用途、来源、业务日期与供应商元数据。
//
// 金额本身不在这里解析：情景里的某项价格无效只应让用到它的组合不可算，
// 不该把整次运行打回（第 5 节「无法计算」）。
func validatePriceInput(price simmodel.PriceInput, label, expectedDate string, spot bool) error {
	if price.Usage != simmodel.UsageReference && price.Usage != simmodel.UsageAssumption {
		return badRequest("%s 的价格用途应为 reference 或 assumption", label)
	}
	if price.Source != simmodel.SourceExample && price.Source != simmodel.SourceManual &&
		price.Source != simmodel.SourceAgent && price.Source != simmodel.SourceProvider {
		return badRequest("%s 的价格来源应为 example、manual、agent 或 provider", label)
	}
	if err := validatePriceType(price, label, spot); err != nil {
		return err
	}
	if price.Source == simmodel.SourceProvider {
		if err := validateProviderPrice(price, label, spot); err != nil {
			return err
		}
	} else if price.MarketStatus != "" {
		return badRequest("%s 的 market_status 仅供应商价格可填写", label)
	}
	if price.BusinessDate == "" {
		return nil
	}
	if !validDate(price.BusinessDate) {
		return badRequest("%s 的 business_date 不是合法的 YYYY-MM-DD 日期", label)
	}
	if price.BusinessDate != expectedDate {
		return badRequest("%s 的 business_date 应为 %s", label, expectedDate)
	}
	return nil
}

// validatePriceType 校验价格类型与来源是否匹配所在位置。
//
// 人工与示例使用参考价类型；供应商报价保留现货报价、期货成交价、收盘价或结算价类型。
func validatePriceType(price simmodel.PriceInput, label string, spot bool) error {
	if price.Source == simmodel.SourceProvider {
		return validateProviderPriceType(price.PriceType, label, spot)
	}
	return validateReferencePriceType(price.PriceType, label, spot)
}

// validateProviderPriceType 校验供应商报价类型是否与所在位置匹配。
func validateProviderPriceType(priceType, label string, spot bool) error {
	if spot {
		if priceType != simmodel.PriceTypeSpotQuote {
			return badRequest("%s 的供应商现货价格类型应为 %s", label, simmodel.PriceTypeSpotQuote)
		}
		return nil
	}
	if priceType != simmodel.PriceTypeFuturesTrade &&
		priceType != simmodel.PriceTypeFuturesClose &&
		priceType != simmodel.PriceTypeFuturesSettlement {
		return badRequest("%s 的供应商期货价格类型应为 futures_trade、futures_close 或 futures_settlement", label)
	}
	return nil
}

// validateReferencePriceType 校验人工、示例与 Agent 价格使用所在位置的参考价类型。
func validateReferencePriceType(priceType, label string, spot bool) error {
	if spot {
		if priceType != simmodel.PriceTypeSpotReference {
			return badRequest("%s 的价格类型应为 %s", label, simmodel.PriceTypeSpotReference)
		}
		return nil
	}
	if priceType != simmodel.PriceTypeFuturesReference {
		return badRequest("%s 的价格类型应为 %s", label, simmodel.PriceTypeFuturesReference)
	}
	return nil
}

// validateProviderPrice 校验供应商来源价格的来源、口径与时间字段。
func validateProviderPrice(price simmodel.PriceInput, label string, spot bool) error {
	if price.MarketStatus != "" &&
		price.MarketStatus != simmodel.MarketStatusAvailable &&
		price.MarketStatus != simmodel.MarketStatusStale {
		return badRequest("%s 的 market_status 应为 available 或 stale", label)
	}
	if price.MarketStatus == simmodel.MarketStatusStale && price.Usage != simmodel.UsageAssumption {
		return badRequest("%s 的过期报价必须作为假设使用", label)
	}
	if price.DataSourceID == "" {
		return badRequest("%s 的 data_source_id 不能为空", label)
	}
	if price.Instrument == "" {
		return badRequest("%s 的 instrument 不能为空", label)
	}
	if price.Currency != simmodel.CurrencyCNY {
		return badRequest("%s 的 currency 应为 %s", label, simmodel.CurrencyCNY)
	}
	if price.Unit != simmodel.UnitYuanPerTon {
		return badRequest("%s 的 unit 应为 %s", label, simmodel.UnitYuanPerTon)
	}
	if spot && price.PriceType == simmodel.PriceTypeSpotQuote {
		if price.Region == "" {
			return badRequest("%s 的 region 不能为空", label)
		}
		if price.QuoteBasis == "" {
			return badRequest("%s 的 quote_basis 不能为空", label)
		}
	}
	return validatePriceTimestamps(price, label)
}

// validatePriceTimestamps 校验供应商报价的观测、可得与接收时间。
func validatePriceTimestamps(price simmodel.PriceInput, label string) error {
	if !validTimestamp(price.ObservedAt) {
		return badRequest("%s 的 observed_at 必须是带时区偏移的 RFC 3339 时间", label)
	}
	if !validTimestamp(price.ReceivedAt) {
		return badRequest("%s 的 received_at 必须是带时区偏移的 RFC 3339 时间", label)
	}
	if price.AvailableAt != "" && !validTimestamp(price.AvailableAt) {
		return badRequest("%s 的 available_at 必须是带时区偏移的 RFC 3339 时间", label)
	}
	return nil
}

// validTimestamp 判断 s 是否是带时区偏移的 RFC 3339 时间。
func validTimestamp(s string) bool {
	if s == "" {
		return false
	}
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

// validateScenario 校验情景形状：标识、点价方式、点价日与逐项价格标签。
//
//nolint:nestif // 点价方式决定不同来源类型的合同校验分支，拆分会隐藏这一边界。
func validateScenario(scenario simmodel.Scenario) error {
	if scenario.ID == "" {
		return badRequest("情景 id 不能为空")
	}
	if !validDate(scenario.PricingDate) {
		return badRequest("情景 %s 的 pricing_date 不是合法的 YYYY-MM-DD 日期", scenario.ID)
	}
	if scenario.PricingMethod != "" && scenario.PricingMethod != simmodel.PricingMethodCustomerTrade &&
		scenario.PricingMethod != simmodel.PricingMethodSubstitute {
		return badRequest("情景 %s 的 pricing_method 应为 customer_trade 或 substitute", scenario.ID)
	}
	// 按日期排序后再校验：map 遍历顺序随机，报错信息必须稳定。
	dates := make([]string, 0, len(scenario.FutureSpotPrices))
	for date := range scenario.FutureSpotPrices {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	for _, date := range dates {
		if !validDate(date) {
			return badRequest("情景 %s 的 future_spot_prices 键 %s 不是合法的日期", scenario.ID, date)
		}
		price := scenario.FutureSpotPrices[date]
		if price == nil {
			continue // 显式的 null 表示该日缺价
		}
		label := fmt.Sprintf("情景 %s 的 future_spot_prices[%s]", scenario.ID, date)
		if err := validatePriceInput(*price, label, date, true); err != nil {
			return err
		}
	}
	if scenario.PricingFutures == nil {
		if scenario.PricingDate == "" {
			return nil
		}
		return nil
	}
	label := fmt.Sprintf("情景 %s 的 pricing_futures", scenario.ID)
	method := scenario.PricingMethod
	if method == "" {
		method = simmodel.PricingMethodCustomerTrade
	}
	price := *scenario.PricingFutures
	if method == simmodel.PricingMethodSubstitute {
		if price.PriceType != simmodel.PriceTypeFuturesClose {
			return badRequest("情景 %s 使用代点价时 pricing_futures 必须是 futures_close", scenario.ID)
		}
		if price.Source != simmodel.SourceProvider && price.Source != simmodel.SourceExample && price.Source != simmodel.SourceManual && price.Source != simmodel.SourceAgent {
			return badRequest("情景 %s 的代点价收盘价来源无效", scenario.ID)
		}
		if price.Source != simmodel.SourceProvider && price.MarketStatus != "" {
			return badRequest("%s 的 market_status 仅供应商价格可填写", label)
		}
		if price.Source == simmodel.SourceProvider {
			if err := validateProviderPrice(price, label, false); err != nil {
				return err
			}
		}
		if price.BusinessDate != "" && (!validDate(price.BusinessDate) || price.BusinessDate != scenario.PricingDate) {
			return badRequest("%s 的 business_date 应为代点价日 %s", label, scenario.PricingDate)
		}
		return nil
	}
	return validatePriceInput(price, label, scenario.PricingDate, false)
}

// validateStrategy 校验方案形状：标识、采购批次与套保动作节点。
func validateStrategy(strategy simmodel.Strategy) error {
	if strategy.ID == "" {
		return badRequest("方案 id 不能为空")
	}
	if len(strategy.PurchaseBatches) > MaxStrategyBatches {
		return budgetExceeded("方案 %s 有 %d 个采购批次，超过上限 %d，请合并采购批次后重试",
			strategy.ID, len(strategy.PurchaseBatches), MaxStrategyBatches)
	}
	for index, batch := range strategy.PurchaseBatches {
		if !validDate(batch.Date) {
			return badRequest("方案 %s 的 purchase_batches[%d].date 不是合法的 YYYY-MM-DD 日期", strategy.ID, index)
		}
	}
	if len(strategy.HedgeActions) > 0 && strategy.TargetHedgeTons != 0 {
		return badRequest("方案 %s 不能同时填写 target_hedge_tons 与 hedge_actions", strategy.ID)
	}
	for index, action := range strategy.HedgeActions {
		if index > 0 && (action.Date < strategy.HedgeActions[index-1].Date ||
			(action.Date == strategy.HedgeActions[index-1].Date && action.Action == simmodel.HedgeActionOpen && strategy.HedgeActions[index-1].Action == simmodel.HedgeActionClose)) {
			return badRequest("方案 %s 的 hedge_actions 必须按日期与移仓顺序排列", strategy.ID)
		}
		if !validDate(action.Date) {
			return badRequest("方案 %s 的 hedge_actions[%d].date 不是合法的 YYYY-MM-DD 日期", strategy.ID, index)
		}
		if action.ContractCode == "" {
			return badRequest("方案 %s 的 hedge_actions[%d].contract_code 不能为空", strategy.ID, index)
		}
		if action.Action != simmodel.HedgeActionOpen && action.Action != simmodel.HedgeActionClose {
			return badRequest("方案 %s 的 hedge_actions[%d].action 应为 open 或 close", strategy.ID, index)
		}
		if action.Direction != simmodel.HedgeDirectionShort {
			return badRequest("方案 %s 的 hedge_actions[%d].direction 首期仅支持 short", strategy.ID, index)
		}
		if action.Lots <= 0 {
			return badRequest("方案 %s 的 hedge_actions[%d].lots 必须为正整数", strategy.ID, index)
		}
		label := fmt.Sprintf("方案 %s 的 hedge_actions[%d].price", strategy.ID, index)
		if err := validatePriceInput(action.Price, label, action.Date, false); err != nil {
			return err
		}
		if amount, err := parseCents(action.Price.Amount); err != nil || amount <= 0 {
			return badRequest("%s 的金额必须为正数，最多两位小数", label)
		}
	}
	return nil
}

// validateUniqueIDs 校验标识在本次请求内唯一。
//
// 重复标识会让排名、对照与切换点指向不明，只能整次拒绝。
func validateUniqueIDs(kind string, ids []string) error {
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			return badRequest("%s ID 重复：%s", kind, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}
