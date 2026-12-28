package simulation

import (
	"fmt"
	"sort"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// EvalResult 是一个情景 × 方案组合的计算结果。
//
// 状态只取 simmodel 的 StatusXxx：无效项不填零、不参与排序（D6）。
type EvalResult struct {
	// Status 是组合状态，取 valid、constraint_violation 或 missing_or_invalid_input。
	Status string
	// Issues 是无效项的问题明细，有效项为空。
	Issues []simmodel.Issue
	// Amounts 是有效项的金额明细（整数分），无效项为 nil。
	Amounts *EvalAmounts
}

// EvalAmounts 是用整数分保存的金额明细，供排名与切换点做精确比较。
type EvalAmounts struct {
	// SaleUnitPrice 是销售单价，分/吨。
	SaleUnitPrice int64
	// SaleRevenue 是销售收入，分。
	SaleRevenue int64
	// PurchasedCost 是已采购部分成本，分。
	PurchasedCost int64
	// PlannedPurchaseCost 是新增采购成本，分。
	PlannedPurchaseCost int64
	// TotalPurchaseCost 是总采购成本，分。
	TotalPurchaseCost int64
	// HedgePnL 是套保损益，分。
	HedgePnL int64
	// GrossProfit 是预计毛利，分。
	GrossProfit int64
	// HedgeLots 是实际套保手数。
	HedgeLots int
	// UncoveredTons 是未覆盖销售吨数。
	UncoveredTons int
	// Purchases 是按日期排列的新增采购明细。
	Purchases []EvalPurchase
	// Hedge 是套保明细。
	Hedge EvalHedge
}

// EvalPurchase 是一个采购批次的成本明细，单位为整数分。
type EvalPurchase struct {
	// Date 是采购日期。
	Date string
	// Tons 是采购吨数。
	Tons int
	// Price 是采购参考价，分/吨。
	Price int64
	// Cost 是该批成本，分。
	Cost int64
}

// EvalHedge 是套保明细。
type EvalHedge struct {
	// ContractCode 是期货合约代码。
	ContractCode string
	// ContractMultiplier 是合约乘数，吨/手。
	ContractMultiplier int
	// OpenDate 是开仓业务日期。
	OpenDate string
	// CloseDate 是平仓业务日期。
	CloseDate string
	// OpenReferencePrice 是开仓参考价，分/吨。
	OpenReferencePrice int64
	// CloseReferencePrice 是平仓参考价，分/吨。
	CloseReferencePrice int64
	// Lots 是实际套保手数。
	Lots int
	// CoveredTons 是套保覆盖吨数。
	CoveredTons int
}

// Model 把整数分金额转成对外传输的两位小数文本。
func (a EvalAmounts) Model() *simmodel.Breakdown {
	purchases := make([]simmodel.PlannedPurchase, 0, len(a.Purchases))
	for _, item := range a.Purchases {
		purchases = append(purchases, simmodel.PlannedPurchase{
			Date:  item.Date,
			Tons:  item.Tons,
			Price: formatCents(item.Price),
			Cost:  formatCents(item.Cost),
		})
	}
	return &simmodel.Breakdown{
		SaleUnitPrice:       formatCents(a.SaleUnitPrice),
		SaleRevenue:         formatCents(a.SaleRevenue),
		PurchasedCost:       formatCents(a.PurchasedCost),
		PlannedPurchaseCost: formatCents(a.PlannedPurchaseCost),
		TotalPurchaseCost:   formatCents(a.TotalPurchaseCost),
		HedgePnL:            formatCents(a.HedgePnL),
		GrossProfit:         formatCents(a.GrossProfit),
		HedgeLots:           a.HedgeLots,
		UncoveredTons:       a.UncoveredTons,
		PlannedPurchases:    purchases,
		Hedge: simmodel.HedgeDetail{
			ContractCode:        a.Hedge.ContractCode,
			ContractMultiplier:  a.Hedge.ContractMultiplier,
			OpenDate:            a.Hedge.OpenDate,
			CloseDate:           a.Hedge.CloseDate,
			OpenReferencePrice:  formatCents(a.Hedge.OpenReferencePrice),
			CloseReferencePrice: formatCents(a.Hedge.CloseReferencePrice),
			Lots:                a.Hedge.Lots,
			CoveredTons:         a.Hedge.CoveredTons,
		},
	}
}

// Evaluate 计算一个情景与一个策略组合的预计毛利。
//
// 纯函数：只读取显式传入的输入，不读时钟、不取随机数、不访问网络，因此同一输入与
// 同一规则版本永远得到同一结果。失败分三层，且先约束后缺价：同一组合既违反约束又
// 缺价时报告约束（第 5 节「失败语义」）。
func Evaluate(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) EvalResult {
	// 0. 合约乘数非正时手数无法取整；请求校验已经拦住，这里防住直接调用导致的除零。
	if state.ContractMultiplier <= 0 {
		return EvalResult{Status: simmodel.StatusMissingOrInvalidInput, Issues: []simmodel.Issue{{
			Reason:  simmodel.ReasonInvalidContractMultiplier,
			Field:   simmodel.FieldContractMultiplier,
			Message: "合约乘数必须为正整数",
		}}}
	}
	// 1. 合同约束：只影响这一个组合
	if issues := constraintIssues(state, scenario, strategy); len(issues) > 0 {
		return EvalResult{Status: simmodel.StatusConstraintViolation, Issues: issues}
	}
	// 2. 所需价格：缺失或无效也只影响这一个组合
	prices, issues := resolvePrices(state, scenario, strategy)
	if len(issues) > 0 {
		return EvalResult{Status: simmodel.StatusMissingOrInvalidInput, Issues: issues}
	}
	// 3. 金额：中间结果溢出时不返回截断后的数字
	amounts, ok := computeAmounts(state, strategy, prices)
	if !ok {
		return EvalResult{Status: simmodel.StatusMissingOrInvalidInput, Issues: []simmodel.Issue{{
			Reason:  simmodel.ReasonAmountOutOfRange,
			Field:   simmodel.FieldSaleTons,
			Message: "金额超出可表示范围，请检查销售吨数与价格量级",
		}}}
	}
	return EvalResult{Status: simmodel.StatusValid, Amounts: &amounts}
}

// constraintIssues 检查合同约束：点价窗口、采购批次与套保吨数。
func constraintIssues(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) []simmodel.Issue {
	var issues []simmodel.Issue
	// 点价日须落在点价窗口内且不早于起始日：窗口可能比推演起始日更早开始。
	lower := state.PricingStartDate
	if state.StartDate > lower {
		lower = state.StartDate
	}
	if scenario.PricingDate < lower || scenario.PricingDate > state.PricingDeadline {
		issues = append(issues, simmodel.Issue{
			Reason:  simmodel.ReasonPricingDateOutOfWindow,
			Field:   simmodel.FieldPricingDate,
			Date:    scenario.PricingDate,
			Message: fmt.Sprintf("点价日 %s 超出点价窗口 %s 至 %s", scenario.PricingDate, lower, state.PricingDeadline),
		})
	}
	issues = append(issues, batchIssues(state, strategy)...)
	if strategy.TargetHedgeTons < 0 || strategy.TargetHedgeTons > state.SaleTons {
		issues = append(issues, simmodel.Issue{
			Reason:  simmodel.ReasonTargetHedgeOutOfRange,
			Field:   simmodel.FieldTargetHedgeTons,
			Message: fmt.Sprintf("目标套保吨数 %d 超出 0 至 %d 的范围", strategy.TargetHedgeTons, state.SaleTons),
		})
	}
	return issues
}

// batchIssues 检查采购批次的日期、吨数与总量。
func batchIssues(state simmodel.InitialState, strategy simmodel.Strategy) []simmodel.Issue {
	var issues []simmodel.Issue
	total := int64(0)
	overflow := false
	for _, batch := range strategy.PurchaseBatches {
		if batch.Date < state.StartDate || batch.Date > state.DeliveryDeadline {
			issues = append(issues, simmodel.Issue{
				Reason:  simmodel.ReasonPurchaseDateOutOfRange,
				Field:   simmodel.FieldPurchaseBatches,
				Date:    batch.Date,
				Message: fmt.Sprintf("采购日 %s 超出 %s 至 %s", batch.Date, state.StartDate, state.DeliveryDeadline),
			})
		}
		if batch.Tons <= 0 {
			issues = append(issues, simmodel.Issue{
				Reason:  simmodel.ReasonPurchaseTonsNotPositive,
				Field:   simmodel.FieldPurchaseBatches,
				Date:    batch.Date,
				Message: fmt.Sprintf("%s 的采购吨数必须为正整数", batch.Date),
			})
		}
		sum, ok := checkedAdd(total, int64(batch.Tons))
		if !ok {
			overflow = true
		}
		total = sum
	}
	// 待采数量为 0 时允许空批次；总吨数对不上就无法对应销售合同。
	remaining := int64(state.SaleTons) - int64(state.PurchasedTons)
	if overflow || total != remaining {
		issues = append(issues, simmodel.Issue{
			Reason:  simmodel.ReasonPurchaseTotalMismatch,
			Field:   simmodel.FieldPurchaseBatches,
			Message: fmt.Sprintf("采购总量 %d 吨与待采数量 %d 吨不一致", total, remaining),
		})
	}
	return issues
}

// resolvedPrices 是计算所需的整数分价格、合并后的采购批次与点价日。
type resolvedPrices struct {
	saleUnitPrice     int64
	pricingFutures    int64
	futuresStart      int64
	purchasedUnitCost int64
	closeDate         string
	purchases         []resolvedPurchase
}

// resolvedPurchase 是合并同日后的一个采购批次及其单价。
type resolvedPurchase struct {
	date  string
	tons  int
	price int64
}

// resolvePrices 解析组合需要的全部价格，缺价与无效价格一次性列全。
func resolvePrices(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) (resolvedPrices, []simmodel.Issue) {
	var issues []simmodel.Issue
	resolved := resolvedPrices{closeDate: scenario.PricingDate}

	// 点价日等于起点时，开仓与平仓用同一个期货参考价，套保损益为 0。
	pricingSource := scenario.PricingFutures
	pricingField := simmodel.FieldPricingFutures
	if scenario.PricingDate == state.StartDate {
		pricingSource = &state.FuturesStart
		pricingField = simmodel.FieldFuturesStart
	}
	pricingFutures, issue := resolvePrice(pricingSource, pricingField, scenario.PricingDate,
		fmt.Sprintf("点价日 %s 的期货参考价", scenario.PricingDate))
	if issue != nil {
		issues = append(issues, *issue)
	}
	resolved.pricingFutures = pricingFutures

	futuresStart, startIssue := resolvePrice(&state.FuturesStart, simmodel.FieldFuturesStart, state.StartDate, "起点期货参考价")
	if startIssue != nil {
		issues = append(issues, *startIssue)
	}
	resolved.futuresStart = futuresStart

	unitPrice, priceIssues := resolveSaleUnitPrice(state, pricingFutures, pricingField, scenario.PricingDate)
	issues = append(issues, priceIssues...)
	resolved.saleUnitPrice = unitPrice

	purchaseIssues := resolvePurchases(state, scenario, strategy, &resolved)
	issues = append(issues, purchaseIssues...)
	return resolved, issues
}

// resolveSaleUnitPrice 用点价日期货参考价加合同基差得到销售单价。
//
// 单价非正时无法给出有意义的收入，按不可计算处理，不填零蒙混（校验规则「无法计算」）。
func resolveSaleUnitPrice(state simmodel.InitialState, pricingFutures int64, field, pricingDate string) (int64, []simmodel.Issue) {
	basis, err := parseCents(state.ContractBasis)
	if err != nil {
		return 0, []simmodel.Issue{{
			Reason:  simmodel.ReasonInvalidPrice,
			Field:   simmodel.FieldContractBasis,
			Message: "合同基差无效，必须是最多两位小数的十进制数",
		}}
	}
	unitPrice, ok := checkedAdd(pricingFutures, basis)
	if !ok {
		return 0, []simmodel.Issue{{
			Reason:  simmodel.ReasonAmountOutOfRange,
			Field:   simmodel.FieldContractBasis,
			Message: "销售单价超出可表示范围",
		}}
	}
	if unitPrice <= 0 {
		return 0, []simmodel.Issue{{
			Reason:  simmodel.ReasonNonPositiveSalePrice,
			Field:   field,
			Date:    pricingDate,
			Message: fmt.Sprintf("点价日期货参考价加合同基差得到的销售单价为 %s 元/吨，非正无法计算", formatCents(unitPrice)),
		}}
	}
	return unitPrice, nil
}

// resolvePurchases 解析已采成本单价与各采购日的参考价。
func resolvePurchases(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy, resolved *resolvedPrices) []simmodel.Issue {
	var issues []simmodel.Issue
	if state.PurchasedTons > 0 {
		cost, issue := resolvePrice(&simmodel.PriceInput{Amount: state.PurchasedUnitCost},
			simmodel.FieldPurchasedUnitCost, state.StartDate, "已采购加权成本")
		if issue != nil {
			issues = append(issues, *issue)
		}
		resolved.purchasedUnitCost = cost
	}
	for _, batch := range mergeBatches(strategy.PurchaseBatches) {
		source := scenario.FutureSpotPrices[batch.date]
		field := simmodel.FieldFutureSpotPrices
		if batch.date == state.StartDate {
			source = &state.SpotStart
			field = simmodel.FieldSpotStart
		}
		price, issue := resolvePrice(source, field, batch.date, fmt.Sprintf("%s 的采购参考价", batch.date))
		if issue != nil {
			issues = append(issues, *issue)
			continue
		}
		resolved.purchases = append(resolved.purchases, resolvedPurchase{date: batch.date, tons: batch.tons, price: price})
	}
	return issues
}

// resolvePrice 解析一项必需价格；缺失与无效分别给出原因码。
func resolvePrice(price *simmodel.PriceInput, field, date, label string) (int64, *simmodel.Issue) {
	if price == nil || price.Amount == "" {
		return 0, &simmodel.Issue{
			Reason:  simmodel.ReasonMissingPrice,
			Field:   field,
			Date:    date,
			Message: label + "缺失",
		}
	}
	value, err := parseCents(price.Amount)
	if err != nil || value <= 0 {
		return 0, &simmodel.Issue{
			Reason:  simmodel.ReasonInvalidPrice,
			Field:   field,
			Date:    date,
			Message: label + "无效，必须是正数且最多两位小数",
		}
	}
	return value, nil
}

// computeAmounts 用整数分计算金额；任一中间结果溢出都返回 false。
func computeAmounts(state simmodel.InitialState, strategy simmodel.Strategy, prices resolvedPrices) (EvalAmounts, bool) {
	amounts := EvalAmounts{SaleUnitPrice: prices.saleUnitPrice}
	revenue, ok := checkedMul(int64(state.SaleTons), prices.saleUnitPrice)
	if !ok {
		return amounts, false
	}
	amounts.SaleRevenue = revenue

	purchasedCost, ok := checkedMul(int64(state.PurchasedTons), prices.purchasedUnitCost)
	if !ok {
		return amounts, false
	}
	amounts.PurchasedCost = purchasedCost

	plannedTotal, ok := sumPlannedPurchases(&amounts, prices.purchases)
	if !ok {
		return amounts, false
	}
	amounts.PlannedPurchaseCost = plannedTotal
	total, ok := checkedAdd(purchasedCost, plannedTotal)
	if !ok {
		return amounts, false
	}
	amounts.TotalPurchaseCost = total

	hedge, ok := computeHedge(state, strategy, prices)
	if !ok {
		return amounts, false
	}
	amounts.HedgePnL = hedge.pnl
	amounts.HedgeLots = hedge.lots
	amounts.UncoveredTons = state.SaleTons - hedge.coveredTons
	amounts.Hedge = EvalHedge{
		ContractCode:        state.FuturesContractCode,
		ContractMultiplier:  state.ContractMultiplier,
		OpenDate:            state.StartDate,
		CloseDate:           prices.closeDate,
		OpenReferencePrice:  prices.futuresStart,
		CloseReferencePrice: prices.pricingFutures,
		Lots:                hedge.lots,
		CoveredTons:         hedge.coveredTons,
	}

	gross, ok := checkedSub(amounts.SaleRevenue, amounts.TotalPurchaseCost)
	if !ok {
		return amounts, false
	}
	gross, ok = checkedAdd(gross, amounts.HedgePnL)
	if !ok {
		return amounts, false
	}
	amounts.GrossProfit = gross
	return amounts, true
}

// sumPlannedPurchases 累加各采购批次的成本，并把明细填进金额结果。
func sumPlannedPurchases(amounts *EvalAmounts, purchases []resolvedPurchase) (int64, bool) {
	plannedTotal := int64(0)
	for _, purchase := range purchases {
		cost, ok := checkedMul(int64(purchase.tons), purchase.price)
		if !ok {
			return 0, false
		}
		plannedTotal, ok = checkedAdd(plannedTotal, cost)
		if !ok {
			return 0, false
		}
		amounts.Purchases = append(amounts.Purchases, EvalPurchase{
			Date:  purchase.date,
			Tons:  purchase.tons,
			Price: purchase.price,
			Cost:  cost,
		})
	}
	return plannedTotal, true
}

// hedgeOutcome 是一次套保的手数、覆盖吨数与损益。
type hedgeOutcome struct {
	lots        int
	coveredTons int
	pnl         int64
}

// computeHedge 计算整手取整后的套保手数、覆盖吨数与损益。
//
// 手数按合约乘数向下取整：不足一手无法成交，剩余吨数记入未覆盖销售吨数。
func computeHedge(state simmodel.InitialState, strategy simmodel.Strategy, prices resolvedPrices) (hedgeOutcome, bool) {
	outcome := hedgeOutcome{lots: strategy.TargetHedgeTons / state.ContractMultiplier}
	covered, ok := checkedMul(int64(outcome.lots), int64(state.ContractMultiplier))
	if !ok {
		return outcome, false
	}
	outcome.coveredTons = int(covered)

	// 空头损益 =（开仓价 − 平仓价）× 手数 × 合约乘数；点价日等于起点时价差为 0。
	spread, ok := checkedSub(prices.futuresStart, prices.pricingFutures)
	if !ok {
		return outcome, false
	}
	pnl, ok := checkedMul(spread, int64(outcome.lots))
	if !ok {
		return outcome, false
	}
	pnl, ok = checkedMul(pnl, int64(state.ContractMultiplier))
	if !ok {
		return outcome, false
	}
	outcome.pnl = pnl
	return outcome, true
}

// mergedBatch 是合并同日采购量后的采购批次。
type mergedBatch struct {
	date string
	tons int
}

// mergeBatches 合并同日采购量并按日期排序。
//
// 同日采购用的是同一天同一价格，分几笔写只是输入习惯；合并后去重依据与成本明细才稳定。
func mergeBatches(batches []simmodel.PurchaseBatch) []mergedBatch {
	totals := make(map[string]int, len(batches))
	dates := make([]string, 0, len(batches))
	for _, batch := range batches {
		if _, ok := totals[batch.Date]; !ok {
			dates = append(dates, batch.Date)
		}
		totals[batch.Date] += batch.Tons
	}
	sort.Strings(dates)
	merged := make([]mergedBatch, 0, len(dates))
	for _, date := range dates {
		merged = append(merged, mergedBatch{date: date, tons: totals[date]})
	}
	return merged
}
