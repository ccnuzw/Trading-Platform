package simulation

import (
	"math/big"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// analyzeSwitchPoint 分析两个方案在指定采购价上的毛利切换点。
//
// 只变化一个未来采购日的参考价，采购吨数固定，所以两方案的毛利差是该价格的一次函数：
// 用区间两端各算一次就能确定整条直线，不必扫描价格（D8）。
func analyzeSwitchPoint(plan *runPlan) *simmodel.SwitchPointResult {
	analysis := plan.switchPlan
	result := &simmodel.SwitchPointResult{
		ScenarioID:   plan.request.Scenarios[analysis.scenarioIndex].ID,
		StrategyAID:  plan.effective[analysis.strategyA].strategy.ID,
		StrategyBID:  plan.effective[analysis.strategyB].strategy.ID,
		PurchaseDate: analysis.request.PurchaseDate,
		LowerPrice:   formatCents(analysis.lowerPrice),
		UpperPrice:   formatCents(analysis.upperPrice),
	}
	// 1. 区间两端各算一次；任一端不可算就整项无法分析，原情景排名不受影响。
	deltaLower, issues := switchDeltaAt(plan, analysis.lowerPrice)
	if len(issues) > 0 {
		result.Status = simmodel.SwitchStatusUnavailable
		result.Issues = issues
		return result
	}
	deltaUpper, issues := switchDeltaAt(plan, analysis.upperPrice)
	if len(issues) > 0 {
		result.Status = simmodel.SwitchStatusUnavailable
		result.Issues = issues
		return result
	}
	// 2. 按两端毛利差判定区间内的形态
	classifySwitch(result, plan, deltaLower, deltaUpper)
	return result
}

// classifySwitch 按区间两端的毛利差（方案 B 减方案 A）判定切换形态。
func classifySwitch(result *simmodel.SwitchPointResult, plan *runPlan, deltaLower, deltaUpper int64) {
	switch {
	case deltaLower == 0 && deltaUpper == 0:
		// 两端同为零，线性函数在整段区间都是零。
		result.Status = simmodel.SwitchStatusAlwaysTied
	case deltaLower == 0:
		result.Status = simmodel.SwitchStatusBoundaryTie
		result.TiePrice = result.LowerPrice
		// 持平在端点：区间两侧方向与临界点下方 / 上方关系保持一致。
		setSwitchSides(result, plan, -deltaUpper, deltaUpper)
	case deltaUpper == 0:
		result.Status = simmodel.SwitchStatusBoundaryTie
		result.TiePrice = result.UpperPrice
		setSwitchSides(result, plan, deltaLower, -deltaLower)
	case (deltaLower > 0) == (deltaUpper > 0):
		// 两端同号且不为零，整段区间没有交点。
		result.Status = simmodel.SwitchStatusNoCrossing
		result.DominantStrategyID = winnerOf(plan, deltaLower)
	default:
		applyCrossing(result, plan, deltaLower, deltaUpper)
	}
}

// applyCrossing 求区间内两方案毛利持平的精确交点并填上两侧占优方向。
func applyCrossing(result *simmodel.SwitchPointResult, plan *runPlan, deltaLower, deltaUpper int64) {
	analysis := plan.switchPlan
	floorYuan, exact := tiePrice(analysis.lowerPrice, analysis.upperPrice, deltaLower, deltaUpper)
	result.Status = simmodel.SwitchStatusCrossing
	if exact {
		result.TiePrice = formatCents(floorYuan * 100)
		// 临界整元的毛利相同，只报告两侧严格优选方案。
		deltaBelow, issuesBelow := switchDeltaAt(plan, (floorYuan-1)*100)
		if len(issuesBelow) > 0 {
			deltaBelow = deltaLower
		}
		deltaAbove, issuesAbove := switchDeltaAt(plan, (floorYuan+1)*100)
		if len(issuesAbove) > 0 {
			deltaAbove = deltaUpper
		}
		setSwitchSides(result, plan, deltaBelow, deltaAbove)
		return
	}
	// 交点落在两档可输入价格之间：报出夹住它的两个价格与各自优选，不显示不存在的持平价。
	result.AdjacentBelowPrice = formatCents(floorYuan * 100)
	result.AdjacentAbovePrice = formatCents((floorYuan + 1) * 100)
	deltaBelow, issuesBelow := switchDeltaAt(plan, floorYuan*100)
	if len(issuesBelow) > 0 {
		// 试算失败时退回端点符号：差值是线性函数，交点下方的符号与下限相同。
		deltaBelow = deltaLower
	}
	deltaAbove, issuesAbove := switchDeltaAt(plan, (floorYuan+1)*100)
	if len(issuesAbove) > 0 {
		deltaAbove = deltaUpper
	}
	setSwitchSides(result, plan, deltaBelow, deltaAbove)
}

// setSwitchSides 按临界点两侧的毛利差填上各自占优的方案。
func setSwitchSides(result *simmodel.SwitchPointResult, plan *runPlan, belowDelta, aboveDelta int64) {
	result.BelowStrategyID = winnerOf(plan, belowDelta)
	result.AboveStrategyID = winnerOf(plan, aboveDelta)
}

// winnerOf 按毛利差返回占优方案；差值定义为方案 B 减方案 A。
func winnerOf(plan *runPlan, delta int64) string {
	if delta > 0 {
		return plan.effective[plan.switchPlan.strategyB].strategy.ID
	}
	return plan.effective[plan.switchPlan.strategyA].strategy.ID
}

// tiePrice 求两方案按元验收毛利差为零的价格，返回向下取整的元值与是否恰好落在整元上。
//
// 用精确分数求交点：浮点可能把临界价舍成可输入价格，报出一个并不存在的持平价。
func tiePrice(lower, upper, deltaLower, deltaUpper int64) (floorYuan int64, exact bool) {
	// 差值是价格的一次函数：根 = lower − deltaLower × (upper − lower) ÷ (deltaUpper − deltaLower)
	deltaLow := new(big.Rat).SetInt64(deltaLower)
	slope := new(big.Rat).Sub(new(big.Rat).SetInt64(deltaUpper), deltaLow)
	span := new(big.Rat).SetInt64(upper - lower)
	rootCents := new(big.Rat).Mul(deltaLow, span)
	rootCents.Quo(rootCents, slope)
	rootCents.Sub(new(big.Rat).SetInt64(lower), rootCents)
	rootYuan := new(big.Rat).Quo(rootCents, big.NewRat(100, 1))
	// 价格恒为正，向零取整即向下取整。
	floor := new(big.Int).Quo(rootYuan.Num(), rootYuan.Denom())
	return floor.Int64(), rootYuan.IsInt()
}

// switchDeltaAt 在指定采购价下计算方案 B 减方案 A 的毛利差。
//
// 试算只替换选定日期的采购价，原情景的缺价状态与结果不变；任一方案不可算时返回问题明细。
func switchDeltaAt(plan *runPlan, price int64) (int64, []simmodel.Issue) {
	analysis := plan.switchPlan
	scenario := trialScenario(plan.request.Scenarios[analysis.scenarioIndex], analysis.request.PurchaseDate, price)
	strategyA := plan.effective[analysis.strategyA].strategy
	strategyB := plan.effective[analysis.strategyB].strategy
	evalA := Evaluate(plan.state, scenario, strategyA)
	evalB := Evaluate(plan.state, scenario, strategyB)
	if issues := collectIssues(evalA, strategyA.ID, evalB, strategyB.ID, scenario.ID); len(issues) > 0 {
		return 0, issues
	}
	delta, ok := checkedSub(roundedYuan(evalB.Amounts.GrossProfit), roundedYuan(evalA.Amounts.GrossProfit))
	if !ok {
		return 0, []simmodel.Issue{{
			Reason:  simmodel.ReasonAmountOutOfRange,
			Field:   simmodel.FieldSaleTons,
			Message: "毛利差超出可表示范围",
		}}
	}
	return delta, nil
}

// collectIssues 汇总两个方案的问题明细；先方案 A 再方案 B，便于定位。
func collectIssues(evalA EvalResult, strategyA string, evalB EvalResult, strategyB, scenarioID string) []simmodel.Issue {
	var issues []simmodel.Issue
	for _, item := range []struct {
		eval       EvalResult
		strategyID string
	}{{evalA, strategyA}, {evalB, strategyB}} {
		for _, issue := range item.eval.Issues {
			issue.StrategyID = item.strategyID
			issue.ScenarioID = scenarioID
			issues = append(issues, issue)
		}
	}
	return issues
}

// trialScenario 返回把指定采购日价格替换为 trialPrice 的情景副本。
func trialScenario(base simmodel.Scenario, date string, price int64) simmodel.Scenario {
	out := base
	prices := make(map[string]*simmodel.PriceInput, len(base.FutureSpotPrices)+1)
	for key, value := range base.FutureSpotPrices {
		prices[key] = value
	}
	prices[date] = &simmodel.PriceInput{
		Amount:       formatCents(price),
		BusinessDate: date,
		PriceType:    simmodel.PriceTypeSpotReference,
		Usage:        simmodel.UsageAssumption,
		Source:       simmodel.SourceManual,
	}
	out.FutureSpotPrices = prices
	return out
}
