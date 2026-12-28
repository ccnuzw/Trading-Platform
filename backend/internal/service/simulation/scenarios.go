package simulation

import (
	"context"
	"fmt"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// ExpandScenarios 按显式增减量展开情景。
//
// 增减量只改它点名的价格项，未点名的价格、点价日与来源沿用基准；基准缺价时结果保留
// 为空，因为「相对基准的变化」没有可变化的对象（第 5 节「生成与去重」）。
func (s *Service) ExpandScenarios(ctx context.Context, req simmodel.ScenarioExpandRequest) (*simmodel.ScenarioExpandResult, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	// 1. 请求级校验：版本、初始状态、基准情景与变化列表
	if err := validateHeader(req.SchemaVersion, req.CaseType); err != nil {
		return nil, err
	}
	if err := validateInitialState(req.InitialState); err != nil {
		return nil, err
	}
	if err := validateBaseScenario(req.BaseScenario); err != nil {
		return nil, err
	}
	if len(req.Variations) == 0 {
		return nil, badRequest("variations 不能为空")
	}
	// 2. 预算：情景数量与增减项数量
	if len(req.Variations) > MaxScenarioExpansions {
		return nil, budgetExceeded("本次展开 %d 个情景，超过上限 %d，请减少变化情景数量",
			len(req.Variations), MaxScenarioExpansions)
	}
	if total := countChanges(req.Variations); total > MaxScenarioChanges {
		return nil, budgetExceeded("本次展开 %d 项价格变化，超过上限 %d，请减少变化项后重试",
			total, MaxScenarioChanges)
	}
	// 3. 逐个变体展开
	result := &simmodel.ScenarioExpandResult{Scenarios: make([]simmodel.Scenario, 0, len(req.Variations))}
	for index, variation := range req.Variations {
		scenario, err := expandVariation(req, variation, index)
		if err != nil {
			return nil, err
		}
		result.Scenarios = append(result.Scenarios, scenario)
		result.AppliedChanges += len(variation.Changes)
	}
	return result, nil
}

// validateBaseScenario 校验基准情景：它是展开的基础，必须自带标识与合法点价日。
func validateBaseScenario(base simmodel.Scenario) error {
	if base.ID == "" {
		return badRequest("base_scenario.id 不能为空")
	}
	if err := validateScenario(base); err != nil {
		return err
	}
	if base.PricingDate == "" {
		return badRequest("base_scenario.pricing_date 不能为空")
	}
	return nil
}

// countChanges 统计全部变体的增减项数量。
func countChanges(variations []simmodel.ScenarioVariation) int {
	total := 0
	for _, variation := range variations {
		total += len(variation.Changes)
	}
	return total
}

// expandVariation 在基准情景上应用一个变体的全部变化。
func expandVariation(req simmodel.ScenarioExpandRequest, variation simmodel.ScenarioVariation, index int) (simmodel.Scenario, error) {
	if variation.Name == "" {
		return simmodel.Scenario{}, badRequest("variations[%d].name 不能为空", index)
	}
	// 深拷贝基准：一个变体的修改不能污染基准与其他变体。
	scenario := cloneScenario(req.BaseScenario)
	scenario.ID = fmt.Sprintf("%s-v%d", req.BaseScenario.ID, index+1)
	scenario.Name = variation.Name
	applied := make(map[string]struct{}, len(variation.Changes))
	for _, change := range variation.Changes {
		if err := applyChange(&scenario, req.InitialState, change, applied); err != nil {
			return simmodel.Scenario{}, err
		}
	}
	return scenario, nil
}

// applyChange 把一项显式增减量应用到情景上。
func applyChange(scenario *simmodel.Scenario, state simmodel.InitialState, change simmodel.ScenarioChange, applied map[string]struct{}) error {
	if !validDate(change.Date) {
		return badRequest("变化项的日期 %s 不是合法的 YYYY-MM-DD 日期", change.Date)
	}
	// 同一价格项改两次，结果取决于顺序，属于输入错误。
	key := change.Field + "|" + change.Date
	if _, ok := applied[key]; ok {
		return badRequest("同一价格项被重复修改：%s %s", change.Field, change.Date)
	}
	applied[key] = struct{}{}

	delta, err := parseCents(change.Delta)
	if err != nil {
		return badRequest("变化项的 delta 必须是最多两位小数的有符号十进制数")
	}
	switch change.Field {
	case simmodel.ChangeFieldFutureSpot:
		return applySpotChange(scenario, state, change.Date, delta)
	case simmodel.ChangeFieldPricingFutures:
		return applyPricingChange(scenario, change.Date, delta)
	default:
		return badRequest("变化项的 field 应为 future_spot 或 pricing_futures，实际为 %s", change.Field)
	}
}

// applySpotChange 修改某采购日的未来采购参考价。
func applySpotChange(scenario *simmodel.Scenario, state simmodel.InitialState, date string, delta int64) error {
	// 起点采购价由初始状态提供，不是情景里的未来价格。
	if date == state.StartDate {
		return badRequest("起点 %s 的采购价由初始状态提供，不能作为未来采购价调整", date)
	}
	if date < state.StartDate || date > state.DeliveryDeadline {
		return badRequest("变化项的日期 %s 必须在 %s 至 %s 之间", date, state.StartDate, state.DeliveryDeadline)
	}
	base := scenario.FutureSpotPrices[date]
	if base == nil {
		return nil // 基准缺价，展开后仍为空
	}
	amount, err := shiftPrice(base.Amount, delta, date)
	if err != nil {
		return err
	}
	if scenario.FutureSpotPrices == nil {
		scenario.FutureSpotPrices = make(map[string]*simmodel.PriceInput, 1)
	}
	// 改过的值按人工假设记录：它不再是示例、原始参考报价或供应商报价，
	// 供应商元数据一并清空，避免人工值看起来仍来自某个行情来源。
	updated := simmodel.PriceInput{
		Amount:       formatCents(amount),
		BusinessDate: date,
		PriceType:    simmodel.PriceTypeSpotReference,
		Usage:        simmodel.UsageAssumption,
		Source:       simmodel.SourceManual,
	}
	scenario.FutureSpotPrices[date] = &updated
	return nil
}

// applyPricingChange 修改点价日期货参考价；日期必须与基准的点价日一致。
func applyPricingChange(scenario *simmodel.Scenario, date string, delta int64) error {
	if date != scenario.PricingDate {
		return badRequest("点价日期货参考价的日期 %s 与基准情景点价日 %s 不一致", date, scenario.PricingDate)
	}
	base := scenario.PricingFutures
	if base == nil {
		return nil // 基准缺价，展开后仍为空
	}
	amount, err := shiftPrice(base.Amount, delta, date)
	if err != nil {
		return err
	}
	// 同未来采购价：修改后的点价日期货价成为独立人工假设，不保留供应商元数据。
	updated := simmodel.PriceInput{
		Amount:       formatCents(amount),
		BusinessDate: date,
		PriceType:    simmodel.PriceTypeFuturesReference,
		Usage:        simmodel.UsageAssumption,
		Source:       simmodel.SourceManual,
	}
	scenario.PricingFutures = &updated
	return nil
}

// shiftPrice 在基准价格上加减 delta，结果必须为正。
func shiftPrice(base string, delta int64, date string) (int64, error) {
	amount, err := parseCents(base)
	if err != nil {
		return 0, badRequest("基准情景 %s 的价格无效，无法展开", date)
	}
	shifted, ok := checkedAdd(amount, delta)
	if !ok {
		return 0, badRequest("%s 的价格变化后超出可表示范围", date)
	}
	if shifted <= 0 {
		return 0, badRequest("%s 的价格变化后为 %s 元/吨，必须为正数", date, formatCents(shifted))
	}
	return shifted, nil
}

// cloneScenario 深拷贝情景，避免一个变体的修改污染基准与其他变体。
func cloneScenario(base simmodel.Scenario) simmodel.Scenario {
	out := base
	if base.FutureSpotPrices != nil {
		out.FutureSpotPrices = make(map[string]*simmodel.PriceInput, len(base.FutureSpotPrices))
		for date, price := range base.FutureSpotPrices {
			if price == nil {
				out.FutureSpotPrices[date] = nil
				continue
			}
			copied := *price
			out.FutureSpotPrices[date] = &copied
		}
	}
	if base.PricingFutures != nil {
		copied := *base.PricingFutures
		out.PricingFutures = &copied
	}
	return out
}
