package simulation

import (
	"fmt"
	"sort"

	simmodel "github.com/ccnuzw/trading-platform/internal/model/simulation"
)

// EvalResult 是一个情景 × 方案组合的计算结果。
type EvalResult struct {
	Status  string
	Issues  []simmodel.Issue
	Amounts *EvalAmounts
}

// EvalAmounts 保存整数分金额，供排序和切换点分析使用。
type EvalAmounts struct {
	SaleUnitPrice       int64
	SaleRevenue         int64
	PurchasedCost       int64
	PlannedPurchaseCost int64
	TotalPurchaseCost   int64
	HedgePnL            int64
	GrossProfit         int64
	HedgeLots           int
	UncoveredTons       int
	Purchases           []EvalPurchase
	Hedge               EvalHedge
}

type EvalPurchase struct {
	Date  string
	Tons  int
	Price int64
	Cost  int64
}
type EvalHedge struct {
	ContractCode        string
	ContractMultiplier  int
	OpenDate            string
	CloseDate           string
	OpenReferencePrice  int64
	CloseReferencePrice int64
	Lots                int
	CoveredTons         int
	Actions             []EvalHedgeAction
}

// EvalHedgeAction 是一个显式套保节点的计算结果。
type EvalHedgeAction struct {
	Date         string
	ContractCode string
	Action       string
	Direction    string
	Lots         int
	Price        int64
	RealizedPnL  int64
}
type resolvedPurchase struct {
	date  string
	tons  int
	price int64
}
type resolvedHedgeAction struct {
	date         string
	contractCode string
	action       string
	direction    string
	lots         int
	price        int64
}
type resolvedPrices struct {
	saleUnitPrice     int64
	pricingFutures    int64
	futuresStart      int64
	purchasedUnitCost int64
	closeDate         string
	purchases         []resolvedPurchase
	hedgeActions      []resolvedHedgeAction
}
type hedgeOutcome struct {
	lots        int
	coveredTons int
	pnl         int64
	detail      EvalHedge
}

// Model 将内部精度金额按元四舍五入，价格保留分精度。
func (a EvalAmounts) Model() *simmodel.Breakdown {
	purchases := make([]simmodel.PlannedPurchase, 0, len(a.Purchases))
	for _, item := range a.Purchases {
		purchases = append(purchases, simmodel.PlannedPurchase{Date: item.Date, Tons: item.Tons, Price: formatCents(item.Price), Cost: formatYuan(item.Cost)})
	}
	var actions []simmodel.HedgeActionDetail
	if len(a.Hedge.Actions) > 0 {
		actions = make([]simmodel.HedgeActionDetail, 0, len(a.Hedge.Actions))
	}
	for _, item := range a.Hedge.Actions {
		actions = append(actions, simmodel.HedgeActionDetail{Date: item.Date, ContractCode: item.ContractCode, Action: item.Action, Direction: item.Direction, Lots: item.Lots, Price: formatCents(item.Price), RealizedPnL: formatYuan(item.RealizedPnL)})
	}
	return &simmodel.Breakdown{SaleUnitPrice: formatCents(a.SaleUnitPrice), SaleRevenue: formatYuan(a.SaleRevenue), PurchasedCost: formatYuan(a.PurchasedCost), PlannedPurchaseCost: formatYuan(a.PlannedPurchaseCost), TotalPurchaseCost: formatYuan(a.TotalPurchaseCost), HedgePnL: formatYuan(a.HedgePnL), GrossProfit: formatYuan(a.GrossProfit), HedgeLots: a.HedgeLots, UncoveredTons: a.UncoveredTons, PlannedPurchases: purchases, Hedge: simmodel.HedgeDetail{ContractCode: a.Hedge.ContractCode, ContractMultiplier: a.Hedge.ContractMultiplier, OpenDate: a.Hedge.OpenDate, CloseDate: a.Hedge.CloseDate, OpenReferencePrice: formatCents(a.Hedge.OpenReferencePrice), CloseReferencePrice: formatCents(a.Hedge.CloseReferencePrice), Lots: a.Hedge.Lots, CoveredTons: a.Hedge.CoveredTons, Actions: actions}}
}

// Evaluate 计算一个情景和一个采购/套保方案的预计毛利。
func Evaluate(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) EvalResult {
	if state.ContractMultiplier <= 0 {
		return invalid(simmodel.ReasonInvalidContractMultiplier, simmodel.FieldContractMultiplier, "合约乘数必须为正整数")
	}
	if issues := constraintIssues(state, scenario, strategy); len(issues) > 0 {
		return EvalResult{Status: simmodel.StatusConstraintViolation, Issues: issues}
	}
	prices, issues := resolvePrices(state, scenario, strategy)
	if len(issues) > 0 {
		return EvalResult{Status: simmodel.StatusMissingOrInvalidInput, Issues: issues}
	}
	amounts, ok := computeAmounts(state, strategy, prices)
	if !ok {
		return invalid(simmodel.ReasonAmountOutOfRange, simmodel.FieldSaleTons, "金额超出可表示范围，请检查销售吨数与价格量级")
	}
	return EvalResult{Status: simmodel.StatusValid, Amounts: &amounts}
}

func invalid(reason, field, message string) EvalResult {
	return EvalResult{Status: simmodel.StatusMissingOrInvalidInput, Issues: []simmodel.Issue{{Reason: reason, Field: field, Message: message}}}
}

func constraintIssues(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) []simmodel.Issue {
	var issues []simmodel.Issue
	method := scenario.PricingMethod
	if method == "" {
		method = simmodel.PricingMethodCustomerTrade
	}
	lower := state.PricingStartDate
	if state.StartDate > lower {
		lower = state.StartDate
	}
	if method == simmodel.PricingMethodCustomerTrade && (scenario.PricingDate < lower || scenario.PricingDate > state.PricingDeadline) {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonPricingDateOutOfWindow, Field: simmodel.FieldPricingDate, Date: scenario.PricingDate, Message: fmt.Sprintf("正常点价日 %s 超出点价窗口 %s 至 %s", scenario.PricingDate, lower, state.PricingDeadline)})
	}
	if method == simmodel.PricingMethodSubstitute && scenario.PricingDate < state.PricingDeadline {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonInvalidPricingMethod, Field: simmodel.FieldPricingDate, Date: scenario.PricingDate, Message: "代点价日不能早于点价截止日"})
	}
	issues = append(issues, batchIssues(state, strategy)...)
	if len(strategy.HedgeActions) == 0 && (strategy.TargetHedgeTons < 0 || strategy.TargetHedgeTons > state.SaleTons) {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonTargetHedgeOutOfRange, Field: simmodel.FieldTargetHedgeTons, Message: fmt.Sprintf("目标套保吨数 %d 超出 0 至 %d 的范围", strategy.TargetHedgeTons, state.SaleTons)})
	}
	issues = append(issues, hedgeActionIssues(state, scenario, strategy)...)
	return issues
}

func batchIssues(state simmodel.InitialState, strategy simmodel.Strategy) []simmodel.Issue {
	var issues []simmodel.Issue
	total := int64(0)
	overflow := false
	for _, b := range strategy.PurchaseBatches {
		if b.Date < state.StartDate || b.Date > state.DeliveryDeadline {
			issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonPurchaseDateOutOfRange, Field: simmodel.FieldPurchaseBatches, Date: b.Date, Message: fmt.Sprintf("采购日 %s 超出 %s 至 %s", b.Date, state.StartDate, state.DeliveryDeadline)})
		}
		if b.Tons <= 0 {
			issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonPurchaseTonsNotPositive, Field: simmodel.FieldPurchaseBatches, Date: b.Date, Message: fmt.Sprintf("%s 的采购吨数必须为正整数", b.Date)})
		}
		next, ok := checkedAdd(total, int64(b.Tons))
		if !ok {
			overflow = true
		}
		total = next
	}
	remaining := int64(state.SaleTons) - int64(state.PurchasedTons)
	if overflow || total != remaining {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonPurchaseTotalMismatch, Field: simmodel.FieldPurchaseBatches, Message: fmt.Sprintf("采购总量 %d 吨与待采数量 %d 吨不一致", total, remaining)})
	}
	return issues
}

func hedgeActionIssues(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) []simmodel.Issue {
	if len(strategy.HedgeActions) == 0 {
		return nil
	}
	positions := map[string]int{}
	openLots := map[string]int{}
	total, peak := 0, 0
	lastDate := ""
	for _, a := range strategy.HedgeActions {
		if a.Date < state.StartDate || a.Date > scenario.PricingDate || (lastDate != "" && a.Date < lastDate) {
			return []simmodel.Issue{{Reason: simmodel.ReasonInvalidHedgeAction, Field: simmodel.FieldHedgeActions, Date: a.Date, Message: "套保节点须按日期升序并位于起点至实际点价日之间"}}
		}
		lastDate = a.Date
		if a.Action == simmodel.HedgeActionOpen {
			positions[a.ContractCode] += a.Lots
			openLots[a.ContractCode] += a.Lots
			total += a.Lots
			if total > peak {
				peak = total
			}
		} else {
			if positions[a.ContractCode] < a.Lots {
				return []simmodel.Issue{{Reason: simmodel.ReasonInvalidHedgeAction, Field: simmodel.FieldHedgeActions, Date: a.Date, Message: "平仓手数超过此前同合约未平空头"}}
			}
			positions[a.ContractCode] -= a.Lots
			total -= a.Lots
		}
		covered, ok := checkedMul(int64(peak), int64(state.ContractMultiplier))
		if !ok || covered > int64(state.SaleTons) {
			return []simmodel.Issue{{Reason: simmodel.ReasonTargetHedgeOutOfRange, Field: simmodel.FieldHedgeActions, Date: a.Date, Message: "套保峰值覆盖量超过销售吨数"}}
		}
	}
	if total != 0 {
		return []simmodel.Issue{{Reason: simmodel.ReasonInvalidHedgeAction, Field: simmodel.FieldHedgeActions, Message: "显式套保节点结束后仍有空头未平仓"}}
	}
	return nil
}

func resolvePrices(state simmodel.InitialState, scenario simmodel.Scenario, strategy simmodel.Strategy) (resolvedPrices, []simmodel.Issue) {
	var issues []simmodel.Issue
	p := resolvedPrices{closeDate: scenario.PricingDate}
	method := scenario.PricingMethod
	if method == "" {
		method = simmodel.PricingMethodCustomerTrade
	}
	price := scenario.PricingFutures
	field := simmodel.FieldPricingFutures
	// 起点当日缺少独立点价记录时，兼容使用起点期货价；显式成交价仍优先。
	if scenario.PricingDate == state.StartDate && price == nil && method == simmodel.PricingMethodCustomerTrade && currentRuleVersion == simmodel.RuleVersionCornBasisSaleV2 {
		price = &state.FuturesStart
		field = simmodel.FieldFuturesStart
	}
	var pricingIssue *simmodel.Issue
	p.pricingFutures, pricingIssue = resolvePrice(price, field, scenario.PricingDate, "点价日期货成交/结算价")
	if pricingIssue != nil {
		issues = append(issues, *pricingIssue)
	}
	var err error
	p.futuresStart, err = parseCents(state.FuturesStart.Amount)
	if err != nil {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonInvalidPrice, Field: simmodel.FieldFuturesStart, Date: state.StartDate, Message: "起点期货价无效"})
	}
	basis, e := parseCents(state.ContractBasis)
	if e != nil {
		issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonInvalidPrice, Field: simmodel.FieldContractBasis, Message: "合同基差无效"})
	} else {
		var ok bool
		p.saleUnitPrice, ok = checkedAdd(p.pricingFutures, basis)
		if !ok {
			issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonAmountOutOfRange, Field: simmodel.FieldContractBasis, Message: "销售单价溢出"})
		} else if p.saleUnitPrice <= 0 {
			issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonNonPositiveSalePrice, Field: field, Date: scenario.PricingDate, Message: "期货价加合同基差得到的销售单价非正"})
		}
	}
	if state.PurchasedTons > 0 {
		p.purchasedUnitCost, err = parseCents(state.PurchasedUnitCost)
		if err != nil {
			issues = append(issues, simmodel.Issue{Reason: simmodel.ReasonInvalidPrice, Field: simmodel.FieldPurchasedUnitCost, Message: "已采成本无效"})
		}
	}
	for _, b := range mergeBatches(strategy.PurchaseBatches) {
		source := scenario.FutureSpotPrices[b.date]
		f := simmodel.FieldFutureSpotPrices
		if b.date == state.StartDate {
			source = &state.SpotStart
			f = simmodel.FieldSpotStart
		}
		value, issue := resolvePrice(source, f, b.date, "采购参考价")
		if issue != nil {
			issues = append(issues, *issue)
		} else {
			p.purchases = append(p.purchases, resolvedPurchase{date: b.date, tons: b.tons, price: value})
		}
	}
	for _, a := range strategy.HedgeActions {
		value, issue := resolvePrice(&a.Price, simmodel.FieldHedgeActions, a.Date, "套保节点成交价")
		if issue != nil {
			issues = append(issues, *issue)
		} else {
			p.hedgeActions = append(p.hedgeActions, resolvedHedgeAction{date: a.Date, contractCode: a.ContractCode, action: a.Action, direction: a.Direction, lots: a.Lots, price: value})
		}
	}
	_ = method
	return p, issues
}

func resolvePrice(price *simmodel.PriceInput, field, date, label string) (int64, *simmodel.Issue) {
	if price == nil || price.Amount == "" {
		return 0, &simmodel.Issue{Reason: simmodel.ReasonMissingPrice, Field: field, Date: date, Message: label + "缺失"}
	}
	value, err := parseCents(price.Amount)
	if err != nil || value <= 0 {
		return 0, &simmodel.Issue{Reason: simmodel.ReasonInvalidPrice, Field: field, Date: date, Message: label + "无效，必须为正数且最多两位小数"}
	}
	return value, nil
}

func computeAmounts(state simmodel.InitialState, strategy simmodel.Strategy, prices resolvedPrices) (EvalAmounts, bool) {
	a := EvalAmounts{SaleUnitPrice: prices.saleUnitPrice}
	var ok bool
	a.SaleRevenue, ok = checkedMul(int64(state.SaleTons), prices.saleUnitPrice)
	if !ok {
		return a, false
	}
	a.PurchasedCost, ok = checkedMul(int64(state.PurchasedTons), prices.purchasedUnitCost)
	if !ok {
		return a, false
	}
	for _, p := range prices.purchases {
		cost, valid := checkedMul(int64(p.tons), p.price)
		if !valid {
			return a, false
		}
		a.PlannedPurchaseCost, valid = checkedAdd(a.PlannedPurchaseCost, cost)
		if !valid {
			return a, false
		}
		a.Purchases = append(a.Purchases, EvalPurchase{Date: p.date, Tons: p.tons, Price: p.price, Cost: cost})
	}
	a.TotalPurchaseCost, ok = checkedAdd(a.PurchasedCost, a.PlannedPurchaseCost)
	if !ok {
		return a, false
	}
	h, ok := computeHedge(state, strategy, prices)
	if !ok {
		return a, false
	}
	a.HedgePnL = h.pnl
	a.HedgeLots = h.lots
	a.UncoveredTons = state.SaleTons - h.coveredTons
	a.Hedge = h.detail
	a.GrossProfit, ok = checkedSub(a.SaleRevenue, a.TotalPurchaseCost)
	if !ok {
		return a, false
	}
	a.GrossProfit, ok = checkedAdd(a.GrossProfit, a.HedgePnL)
	return a, ok
}

func computeHedge(state simmodel.InitialState, strategy simmodel.Strategy, p resolvedPrices) (hedgeOutcome, bool) {
	if len(strategy.HedgeActions) > 0 {
		return computeExplicitHedge(state, p)
	}
	lots := strategy.TargetHedgeTons / state.ContractMultiplier
	covered, ok := checkedMul(int64(lots), int64(state.ContractMultiplier))
	if !ok {
		return hedgeOutcome{}, false
	}
	diff, ok := checkedSub(p.futuresStart, p.pricingFutures)
	if !ok {
		return hedgeOutcome{}, false
	}
	pnl, ok := checkedMul(diff, int64(lots))
	if !ok {
		return hedgeOutcome{}, false
	}
	pnl, ok = checkedMul(pnl, int64(state.ContractMultiplier))
	if !ok {
		return hedgeOutcome{}, false
	}
	d := EvalHedge{ContractCode: state.FuturesContractCode, ContractMultiplier: state.ContractMultiplier, OpenDate: state.StartDate, CloseDate: p.closeDate, OpenReferencePrice: p.futuresStart, CloseReferencePrice: p.pricingFutures, Lots: lots, CoveredTons: int(covered)}
	return hedgeOutcome{lots: lots, coveredTons: int(covered), pnl: pnl, detail: d}, true
}

//nolint:gocognit,nestif // 节点处理需在一个顺序遍历中共享 FIFO 持仓账本，拆分会增加状态传递风险。
func computeExplicitHedge(state simmodel.InitialState, p resolvedPrices) (hedgeOutcome, bool) {
	h := hedgeOutcome{}
	type position struct {
		lots  int
		price int64
	}
	book := map[string][]position{}
	open := map[string]int{}
	peak := 0
	details := make([]EvalHedgeAction, 0, len(p.hedgeActions))
	for _, a := range p.hedgeActions {
		realized := int64(0)
		if a.action == simmodel.HedgeActionOpen {
			book[a.contractCode] = append(book[a.contractCode], position{a.lots, a.price})
			open[a.contractCode] += a.lots
			totalOpen := 0
			for _, count := range open {
				totalOpen += count
			}
			if totalOpen > peak {
				peak = totalOpen
			}
		} else {
			remaining := a.lots
			queue := book[a.contractCode]
			for remaining > 0 && len(queue) > 0 {
				n := queue[0].lots
				if n > remaining {
					n = remaining
				}
				diff, ok := checkedSub(queue[0].price, a.price)
				if !ok {
					return h, false
				}
				part, ok := checkedMul(diff, int64(n))
				if !ok {
					return h, false
				}
				part, ok = checkedMul(part, int64(state.ContractMultiplier))
				if !ok {
					return h, false
				}
				realized, ok = checkedAdd(realized, part)
				if !ok {
					return h, false
				}
				h.pnl, ok = checkedAdd(h.pnl, part)
				if !ok {
					return h, false
				}
				queue[0].lots -= n
				remaining -= n
				open[a.contractCode] -= n
				if queue[0].lots == 0 {
					queue = queue[1:]
				}
			}
			if remaining != 0 {
				return h, false
			}
			book[a.contractCode] = queue
		}
		details = append(details, EvalHedgeAction{Date: a.date, ContractCode: a.contractCode, Action: a.action, Direction: a.direction, Lots: a.lots, Price: a.price, RealizedPnL: realized})
	}
	covered, ok := checkedMul(int64(peak), int64(state.ContractMultiplier))
	if !ok {
		return h, false
	}
	h.lots = peak
	h.coveredTons = int(covered)
	h.detail = EvalHedge{ContractMultiplier: state.ContractMultiplier, Lots: peak, CoveredTons: int(covered), Actions: details}
	return h, true
}

// mergeBatches 合并同日采购吨数并按日期排序。
type mergedBatch struct {
	date string
	tons int
}

func mergeBatches(batches []simmodel.PurchaseBatch) []mergedBatch {
	totals := map[string]int{}
	for _, b := range batches {
		totals[b.Date] += b.Tons
	}
	dates := make([]string, 0, len(totals))
	for d := range totals {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	out := make([]mergedBatch, 0, len(dates))
	for _, d := range dates {
		out = append(out, mergedBatch{date: d, tons: totals[d]})
	}
	return out
}
