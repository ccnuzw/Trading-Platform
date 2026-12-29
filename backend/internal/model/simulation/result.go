package simulation

// 组合计算状态。失败项不填零、不参与排序（D6）。
const (
	// StatusValid 表示组合可计算。
	StatusValid = "valid"
	// StatusConstraintViolation 表示组合违反合同约束。
	StatusConstraintViolation = "constraint_violation"
	// StatusMissingOrInvalidInput 表示组合所需的价格缺失或无效。
	StatusMissingOrInvalidInput = "missing_or_invalid_input"
)

// 对照状态。区分「没选对照」和「选了但对照不可算」，两者毛利差都为空但原因不同。
const (
	// BaselineNotSelected 表示本次运行没有选对照方案。
	BaselineNotSelected = "not_selected"
	// BaselineComparable 表示候选与对照在同一情景内都有有效结果。
	BaselineComparable = "comparable"
	// BaselineUnavailable 表示选了对照，但对照在该情景内不可算。
	BaselineUnavailable = "baseline_unavailable"
)

// 切换点分析状态。
const (
	// SwitchStatusCrossing 表示区间内存在两方案毛利持平的价格。
	SwitchStatusCrossing = "crossing"
	// SwitchStatusBoundaryTie 表示持平价落在分析区间的端点上。
	SwitchStatusBoundaryTie = "boundary_tie"
	// SwitchStatusAlwaysTied 表示整个区间内两方案毛利相同。
	SwitchStatusAlwaysTied = "always_tied"
	// SwitchStatusNoCrossing 表示区间内某个方案始终占优。
	SwitchStatusNoCrossing = "no_crossing"
	// SwitchStatusUnavailable 表示所需输入缺失或方案违反约束，无法分析。
	SwitchStatusUnavailable = "unavailable"
)

// 问题原因码。reason 给程序判断，message 给用户阅读。
const (
	// ReasonPricingDateOutOfWindow 表示点价日早于起始日或晚于点价截止日。
	ReasonPricingDateOutOfWindow = "pricing_date_out_of_window"
	// ReasonPurchaseDateOutOfRange 表示采购批次日期早于起始日或晚于交付截止日。
	ReasonPurchaseDateOutOfRange = "purchase_date_out_of_range"
	// ReasonPurchaseTonsNotPositive 表示单批采购量非正。
	ReasonPurchaseTonsNotPositive = "purchase_tons_not_positive"
	// ReasonPurchaseTotalMismatch 表示采购总量不等于销售吨数减已采购吨数。
	ReasonPurchaseTotalMismatch = "purchase_total_mismatch"
	// ReasonTargetHedgeOutOfRange 表示目标套保吨数超出 0 至未点价销售吨数。
	ReasonTargetHedgeOutOfRange = "target_hedge_out_of_range"
	// ReasonMissingPrice 表示组合需要的价格缺失。
	ReasonMissingPrice = "missing_price"
	// ReasonInvalidPrice 表示组合需要的价格无法解析或非正。
	ReasonInvalidPrice = "invalid_price"
	// ReasonNonPositiveSalePrice 表示期货参考价加合同基差得到的销售单价非正。
	ReasonNonPositiveSalePrice = "non_positive_sale_price"
	// ReasonInvalidContractMultiplier 表示合约乘数非正，手数无法取整。
	ReasonInvalidContractMultiplier = "invalid_contract_multiplier"
	// ReasonAmountOutOfRange 表示金额计算超出可表示范围。
	ReasonAmountOutOfRange = "amount_out_of_range"
	// ReasonInvalidPricingMethod 表示点价方式与日期/价格不符合合同规则。
	ReasonInvalidPricingMethod = "invalid_pricing_method"
	// ReasonInvalidHedgeAction 表示套保节点非法或无法形成可平仓的实际持仓链。
	ReasonInvalidHedgeAction = "invalid_hedge_action"
)

// 问题定位用的字段名。字段名写清所属对象，前端可以直接指到表单上的位置。
const (
	// FieldSaleTons 是销售吨数，用于金额超出可表示范围的定位。
	FieldSaleTons = "initial_state.sale_tons"
	// FieldContractMultiplier 是合约乘数。
	FieldContractMultiplier = "initial_state.contract_multiplier"
	// FieldContractBasis 是合同基差。
	FieldContractBasis = "initial_state.contract_basis"
	// FieldPurchasedUnitCost 是已采购加权成本。
	FieldPurchasedUnitCost = "initial_state.purchased_unit_cost"
	// FieldSpotStart 是起点采购参考价。
	FieldSpotStart = "initial_state.spot_start"
	// FieldFuturesStart 是起点期货参考价。
	FieldFuturesStart = "initial_state.futures_start"
	// FieldPricingDate 是客户点价日。
	FieldPricingDate = "scenario.pricing_date"
	// FieldPricingFutures 是点价日期货参考价。
	FieldPricingFutures = "scenario.pricing_futures"
	// FieldFutureSpotPrices 是未来采购参考价。
	FieldFutureSpotPrices = "scenario.future_spot_prices"
	// FieldPurchaseBatches 是采购批次。
	FieldPurchaseBatches = "strategy.purchase_batches"
	// FieldTargetHedgeTons 是目标套保吨数。
	FieldTargetHedgeTons = "strategy.target_hedge_tons"
	// FieldHedgeActions 是显式套保操作节点。
	FieldHedgeActions = "strategy.hedge_actions"
	// FieldSubstitutePricingRule 是逾期代点价规则。
	FieldSubstitutePricingRule = "initial_state.substitute_pricing_rule"
)

// Issue 是一条问题明细。
//
// 逐项问题放在成功响应的 data 内，而不是把整次请求打成失败：同一批里其他组合仍然有效。
type Issue struct {
	// Reason 是原因码，见 ReasonXxx 常量。
	Reason string `json:"reason"`
	// Field 是出问题的输入字段。
	Field string `json:"field"`
	// Date 是问题涉及的业务日期，YYYY-MM-DD。
	Date string `json:"date,omitempty"`
	// StrategyID 是问题适用的方案，组合级问题才会填。
	StrategyID string `json:"strategy_id,omitempty"`
	// ScenarioID 是问题适用的情景，组合级问题才会填。
	ScenarioID string `json:"scenario_id,omitempty"`
	// Message 是面向用户的说明。
	Message string `json:"message"`
}

// RunResult 是一次运行的完整结果。
type RunResult struct {
	// RunID 是本次运行的唯一标识，只用于关联这一轮结果，不用于跨会话取数。
	RunID string `json:"run_id"`
	// SnapshotID 是规范化输入快照与规则版本的确定性指纹；相同快照复算保持一致。
	SnapshotID string `json:"snapshot_id"`
	// Snapshot 是本次运行实际使用的输入快照。
	Snapshot RunSnapshot `json:"snapshot"`
	// ScenarioResults 按提交顺序返回每个情景的结果。
	ScenarioResults []ScenarioResult `json:"scenario_results"`
	// StrategySummaries 按提交顺序返回每个去重后方案跨情景的汇总。
	StrategySummaries []StrategySummary `json:"strategy_summaries"`
	// SwitchPointResult 是切换点分析结果，未提交切换点参数时省略。
	SwitchPointResult *SwitchPointResult `json:"switch_point_result,omitempty"`
}

// ScenarioResult 是一个情景下的全部方案结果。
type ScenarioResult struct {
	// ScenarioID 是情景标识。
	ScenarioID string `json:"scenario_id"`
	// BestStrategyIDs 是并列最优的方案标识，无有效方案时为空。
	BestStrategyIDs []string `json:"best_strategy_ids"`
	// Entries 先按预计毛利降序、同额按输入顺序列出有效方案，再按输入顺序列出无效方案。
	Entries []StrategyEntry `json:"entries"`
}

// StrategyEntry 是一个情景 × 方案组合的结果。
type StrategyEntry struct {
	// StrategyID 是方案标识。
	StrategyID string `json:"strategy_id"`
	// Status 取 valid、constraint_violation 或 missing_or_invalid_input。
	Status string `json:"status"`
	// Issues 是无效项的问题明细；有效项省略。
	Issues []Issue `json:"issues,omitempty"`
	// Rank 是有效项在该情景下的名次，并列同名次，并列后名次跳号。
	Rank *int `json:"rank,omitempty"`
	// Breakdown 是有效项的金额明细；无效项省略。
	Breakdown *Breakdown `json:"breakdown,omitempty"`
	// BaselineStatus 是有效项的对照状态，取 not_selected、comparable 或 baseline_unavailable。
	BaselineStatus string `json:"baseline_status,omitempty"`
	// BaselineDelta 是候选预计毛利减对照预计毛利，仅对照可比较时提供。
	BaselineDelta string `json:"baseline_delta,omitempty"`
	// BaselineIssues 是对照不可算的原因；对照可算或未选对照时省略。
	BaselineIssues []Issue `json:"baseline_issues,omitempty"`
}

// Breakdown 是一个有效组合的金额明细。
//
// 金额字段为四舍五入到整元的十进制字符串（保留 .00），单位元；价格为元/吨并保留分精度。
type Breakdown struct {
	// SaleUnitPrice 是销售单价，等于点价日期货参考价加合同基差。
	SaleUnitPrice string `json:"sale_unit_price"`
	// SaleRevenue 是销售收入。
	SaleRevenue string `json:"sale_revenue"`
	// PurchasedCost 是已采购部分的成本。
	PurchasedCost string `json:"purchased_cost"`
	// PlannedPurchaseCost 是本次方案新增采购的成本。
	PlannedPurchaseCost string `json:"planned_purchase_cost"`
	// TotalPurchaseCost 是已采成本加新增采购成本。
	TotalPurchaseCost string `json:"total_purchase_cost"`
	// HedgePnL 是模拟空头套保损益。
	HedgePnL string `json:"hedge_pnl"`
	// GrossProfit 是预计毛利，等于销售收入减总采购成本加套保损益。
	GrossProfit string `json:"gross_profit"`
	// HedgeLots 是实际套保手数，按合约乘数向下取整。
	HedgeLots int `json:"hedge_lots"`
	// UncoveredTons 是起点空头未覆盖的销售吨数。
	UncoveredTons int `json:"uncovered_tons"`
	// PlannedPurchases 按日期列出新增采购的吨数、单价与成本。
	PlannedPurchases []PlannedPurchase `json:"planned_purchases"`
	// Hedge 是套保明细，记录旧版单段套保或显式套保操作节点。
	Hedge HedgeDetail `json:"hedge"`
}

// PlannedPurchase 是一个采购批次的成本明细。
type PlannedPurchase struct {
	// Date 是采购日期。
	Date string `json:"date"`
	// Tons 是采购吨数。
	Tons int `json:"tons"`
	// Price 是采购参考价，元/吨。
	Price string `json:"price"`
	// Cost 是该批成本，元。
	Cost string `json:"cost"`
}

// HedgeDetail 是套保明细。
type HedgeDetail struct {
	// ContractCode 是旧版单段套保使用的合约代码；显式节点模式可为空。
	ContractCode string `json:"contract_code,omitempty"`
	// ContractMultiplier 是合约乘数，吨/手。
	ContractMultiplier int `json:"contract_multiplier"`
	// OpenDate 是旧版单段套保的开仓业务日期。
	OpenDate string `json:"open_date,omitempty"`
	// CloseDate 是旧版单段套保的平仓业务日期。
	CloseDate string `json:"close_date,omitempty"`
	// OpenReferencePrice 是旧版单段套保的开仓价格，元/吨。
	OpenReferencePrice string `json:"open_reference_price,omitempty"`
	// CloseReferencePrice 是旧版单段套保的平仓价格，元/吨。
	CloseReferencePrice string `json:"close_reference_price,omitempty"`
	// Lots 是旧版单段套保的实际手数；显式节点模式为峰值持仓手数。
	Lots int `json:"lots"`
	// CoveredTons 是最大同时套保覆盖吨数。
	CoveredTons int `json:"covered_tons"`
	// Actions 是显式套保节点及逐节点已实现损益；旧版单段套保时省略。
	Actions []HedgeActionDetail `json:"actions,omitempty"`
}

// HedgeActionDetail 是一个显式套保操作节点的结果明细。
type HedgeActionDetail struct {
	// Date 是操作业务日。
	Date string `json:"date"`
	// ContractCode 是该节点操作的期货合约。
	ContractCode string `json:"contract_code"`
	// Action 取 open 或 close。
	Action string `json:"action"`
	// Direction 首期固定为 short。
	Direction string `json:"direction"`
	// Lots 是本节点操作手数。
	Lots int `json:"lots"`
	// Price 是本节点成交/假设成交价，元/吨。
	Price string `json:"price"`
	// RealizedPnL 是本节点实现的套保损益；开仓节点为 0。
	RealizedPnL string `json:"realized_pnl"`
}

// StrategySummary 是一个方案跨情景的汇总。
type StrategySummary struct {
	// StrategyID 是方案标识。
	StrategyID string `json:"strategy_id"`
	// ValidScenarioCount 是有效结果的情景数量。
	ValidScenarioCount int `json:"valid_scenario_count"`
	// ScenarioCount 是本次运行的情景总数。
	ScenarioCount int `json:"scenario_count"`
	// MinGrossProfit 是有效情景中的最低预计毛利，覆盖不完整时省略。
	MinGrossProfit string `json:"min_gross_profit,omitempty"`
	// MaxGrossProfit 是有效情景中的最高预计毛利，覆盖不完整时省略。
	MaxGrossProfit string `json:"max_gross_profit,omitempty"`
	// GrossProfitRange 是最高与最低预计毛利之差，覆盖不完整时省略。
	GrossProfitRange string `json:"gross_profit_range,omitempty"`
	// MissingScenarioIDs 是没有有效结果的情景标识，覆盖完整时省略。
	MissingScenarioIDs []string `json:"missing_scenario_ids,omitempty"`
}

// SwitchPointResult 是两个方案在指定采购价上的切换点分析结果。
type SwitchPointResult struct {
	// Status 取 crossing、boundary_tie、always_tied、no_crossing 或 unavailable。
	Status string `json:"status"`
	// ScenarioID 是被分析的情景。
	ScenarioID string `json:"scenario_id"`
	// StrategyAID 是方案 A 的去重后标识。
	StrategyAID string `json:"strategy_a_id"`
	// StrategyBID 是方案 B 的去重后标识。
	StrategyBID string `json:"strategy_b_id"`
	// PurchaseDate 是被变化价格的采购日。
	PurchaseDate string `json:"purchase_date"`
	// LowerPrice 是分析区间下限。
	LowerPrice string `json:"lower_price"`
	// UpperPrice 是分析区间上限。
	UpperPrice string `json:"upper_price"`
	// TiePrice 是两方案毛利持平的价格；持平价不能用分表示或始终持平时省略。
	TiePrice string `json:"tie_price,omitempty"`
	// AdjacentBelowPrice 是夹住临界点的较低可输入价格，仅临界点不能用分表示时提供。
	AdjacentBelowPrice string `json:"adjacent_below_price,omitempty"`
	// AdjacentAbovePrice 是夹住临界点的较高可输入价格，仅临界点不能用分表示时提供。
	AdjacentAbovePrice string `json:"adjacent_above_price,omitempty"`
	// BelowStrategyID 是价格低于临界点时毛利更高的方案。
	BelowStrategyID string `json:"below_strategy_id,omitempty"`
	// AboveStrategyID 是价格高于临界点时毛利更高的方案。
	AboveStrategyID string `json:"above_strategy_id,omitempty"`
	// DominantStrategyID 是区间内始终占优的方案，仅 no_crossing 时提供。
	DominantStrategyID string `json:"dominant_strategy_id,omitempty"`
	// Issues 是无法分析的原因明细。
	Issues []Issue `json:"issues,omitempty"`
}
