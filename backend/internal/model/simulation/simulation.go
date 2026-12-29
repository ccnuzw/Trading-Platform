// Package simulation 定义推演领域的输入、结果与接口类型。
//
// 本包不依赖任何 internal 包（A1）。数量用整数吨或整数手；价格与金额用十进制字符串
// 传输（价格单位元/吨，金额单位元，输入最多两位小数）；业务日期用 YYYY-MM-DD，
// 时间戳用带时区偏移的 RFC 3339。
package simulation

// 输入格式版本、案例类型与规则版本。
//
// schema_version 解释字段形状，rule_version 解释计算行为：同一快照配不同规则版本会得到
// 不同的金额，所以快照必须记下实际使用的规则版本（D6）。
const (
	// SchemaVersion 是首期输入格式版本。
	SchemaVersion = 1
	// CaseTypeCornBasisSale 是首期玉米基差销售案例。
	CaseTypeCornBasisSale = "corn_basis_sale"
	// RuleVersionCornBasisSaleV1 是兼容旧快照的玉米基差销售规则版本。
	RuleVersionCornBasisSaleV1 = "corn_basis_sale_v1"
	// RuleVersionCornBasisSaleV2 是包含实际点价与显式套保节点的规则版本。
	RuleVersionCornBasisSaleV2 = "corn_basis_sale_v2"
)

// 价格类型、用途与来源。
//
// 首期区分示例、人工输入与 Agent 生成的参考输入，以及参考价与未来假设；接入行情后
// 增加供应商来源与供应商价格类型，价格项同时保留来源元数据与行情时效状态
// （第三方数据设计第 2 节）。
const (
	// PriceTypeSpotReference 是现货参考价。
	PriceTypeSpotReference = "spot_reference"
	// PriceTypeFuturesReference 是期货参考价。
	PriceTypeFuturesReference = "futures_reference"
	// PriceTypeSpotQuote 是供应商现货报价。
	PriceTypeSpotQuote = "spot_quote"
	// PriceTypeFuturesTrade 是供应商期货成交价。
	PriceTypeFuturesTrade = "futures_trade"
	// PriceTypeFuturesClose 是供应商期货收盘价。
	PriceTypeFuturesClose = "futures_close"
	// PriceTypeFuturesSettlement 是供应商期货结算价。
	PriceTypeFuturesSettlement = "futures_settlement"
	// UsageReference 表示该价格作为参考报价使用。
	UsageReference = "reference"
	// UsageAssumption 表示该价格作为未来假设使用。
	UsageAssumption = "assumption"
	// SourceExample 表示价格来自示例。
	SourceExample = "example"
	// SourceManual 表示价格来自人工输入。
	SourceManual = "manual"
	// SourceAgent 表示价格来自 Agent 生成的参考输入。
	SourceAgent = "agent"
	// SourceProvider 表示价格来自已配置的行情供应商。
	SourceProvider = "provider"
	// MarketStatusAvailable 表示供应商报价在查询时点可用且未过期。
	MarketStatusAvailable = "available"
	// MarketStatusStale 表示供应商报价已超过来源时效标准，按假设采用时保留该状态。
	MarketStatusStale = "stale"
	// CurrencyCNY 是接入行情后价格的标准币种。
	CurrencyCNY = "CNY"
	// UnitYuanPerTon 是接入行情后价格的标准计价单位。
	UnitYuanPerTon = "元/吨"
)

// RunRequest 是一次推演的完整输入。
//
// RuleVersion 可省略，由服务端选当前版本；按原版本复算时显式携带。
type RunRequest struct {
	// SchemaVersion 是输入格式版本，首期为 1。
	SchemaVersion int `json:"schema_version"`
	// DraftRevision 是提交时客户端草稿版本，只用于把结果关联回当时的草稿。
	DraftRevision int `json:"draft_revision"`
	// CaseType 是案例类型，首期为 corn_basis_sale。
	CaseType string `json:"case_type"`
	// RuleVersion 是计算规则版本，省略时由服务端补当前版本。
	RuleVersion string `json:"rule_version,omitempty"`
	// InitialState 是本次计算使用的初始状态快照。
	InitialState InitialState `json:"initial_state"`
	// Scenarios 是参与比较的情景，ID 在本次运行内唯一。
	Scenarios []Scenario `json:"scenarios"`
	// Strategies 是参与比较的策略，ID 在本次运行内唯一。
	Strategies []Strategy `json:"strategies"`
	// BaselineStrategyID 是用户选定的对照方案 ID，可省略。
	BaselineStrategyID string `json:"baseline_strategy_id,omitempty"`
	// SwitchPoint 是切换点分析参数，可省略。
	SwitchPoint *SwitchPointRequest `json:"switch_point,omitempty"`
}

// InitialState 是本次推演共享的已知状态。
//
// 起点价格由所有情景共享，因此放在初始状态而不是情景里。
type InitialState struct {
	// StartDate 是推演起始日，也是起点采购价与起点期货价的业务日期。
	StartDate string `json:"start_date"`
	// PurchaseCutoffAt 是初始已采快照的成交截止时点，带时区的 RFC 3339 时间。
	// 省略时由服务端固定为 StartDate 当日 00:00:00 Asia/Shanghai，并写回运行快照。
	PurchaseCutoffAt string `json:"purchase_cutoff_at,omitempty"`
	// PricingStartDate 是点价窗口开始日。
	PricingStartDate string `json:"pricing_start_date"`
	// PricingDeadline 是点价窗口截止日。
	PricingDeadline string `json:"pricing_deadline"`
	// DeliveryDeadline 是交付截止日，所有采购批次必须在此日或之前完成。
	DeliveryDeadline string `json:"delivery_deadline"`
	// SaleTons 是销售吨数，正整数。
	SaleTons int `json:"sale_tons"`
	// ContractBasis 是合同基差，单位元/吨，可为负。
	ContractBasis string `json:"contract_basis"`
	// PurchasedTons 是已采购吨数，介于 0 与 SaleTons 之间。
	PurchasedTons int `json:"purchased_tons"`
	// PurchasedUnitCost 是已采购加权成本，单位元/吨；已采量为 0 时可省略。
	PurchasedUnitCost string `json:"purchased_unit_cost,omitempty"`
	// SpotStart 是起点采购参考价。
	SpotStart PriceInput `json:"spot_start"`
	// FuturesStart 是起点期货参考价，也是套保开仓价。
	FuturesStart PriceInput `json:"futures_start"`
	// FuturesContractCode 是合同指定的点价期货合约代码；无移仓套保时也作为默认套保合约。
	FuturesContractCode string `json:"futures_contract_code"`
	// ContractMultiplier 是玉米期货合约乘数，单位吨/手，正整数。首期移仓只允许同品种、同乘数合约。
	ContractMultiplier int `json:"contract_multiplier"`
	// SubstitutePricingRule 是客户逾期未点价时的代点价规则。省略时使用首期默认规则。
	SubstitutePricingRule SubstitutePricingRule `json:"substitute_pricing_rule,omitempty"`
}

// 代点价规则类型。
const (
	// SubstitutePricingDeadlineCloseOrNextTradingDay 表示截止日官方收盘价；非交易日顺延至下一交易日官方收盘价。
	SubstitutePricingDeadlineCloseOrNextTradingDay = "deadline_close_or_next_trading_day"
	// SubstitutePricingContractRule 表示合同另有明确代点价条款，条款文本必须随快照保存。
	SubstitutePricingContractRule = "contract_rule"
)

// SubstitutePricingRule 描述客户逾期未点价时采用的可复现代点价规则。
type SubstitutePricingRule struct {
	// Type 取 deadline_close_or_next_trading_day 或 contract_rule。
	Type string `json:"type"`
	// Description 是合同自定义代点价条款；type=contract_rule 时必填。
	Description string `json:"description,omitempty"`
}

// PriceInput 是一项价格及其来源。
//
// 缺价用 null 或省略的日期项表示，不用 0 代替：0 是有效数值，混用会让「缺价」和
// 「价格为零」分不开。
type PriceInput struct {
	// Amount 是价格，单位元/吨，最多两位小数。
	Amount string `json:"amount"`
	// BusinessDate 是价格对应的业务日期；日期已由所在位置的键确定时可省略，
	// 填写时必须与之一致。
	BusinessDate string `json:"business_date,omitempty"`
	// PriceType 是价格类型；人工、示例与 Agent 为 spot_reference 或 futures_reference，
	// 供应商价格为 spot_quote、futures_trade、futures_close 或 futures_settlement。
	PriceType string `json:"price_type"`
	// Usage 是价格用途，取 reference 或 assumption。
	Usage string `json:"usage"`
	// Source 是价格来源，取 example、manual、agent 或 provider。
	Source string `json:"source"`
	// MarketStatus 是供应商报价的时效状态，仅 source=provider 时填写，
	// 取 available 或 stale；stale 报价必须作为假设使用。
	MarketStatus string `json:"market_status,omitempty"`
	// DataSourceID 是行情来源标识，仅 source=provider 时填写。
	DataSourceID string `json:"data_source_id,omitempty"`
	// ProviderQuoteID 是供应商报价标识（若供应商提供）。
	ProviderQuoteID string `json:"provider_quote_id,omitempty"`
	// Instrument 是平台商品或合约标识，例如 corn 或 C2705。
	Instrument string `json:"instrument,omitempty"`
	// Region 是现货报价地区，仅现货报价填写。
	Region string `json:"region,omitempty"`
	// QuoteBasis 是现货报价口径，例如含税到厂。
	QuoteBasis string `json:"quote_basis,omitempty"`
	// Currency 是报价币种，接入行情后为 CNY。
	Currency string `json:"currency,omitempty"`
	// Unit 是计价单位，接入行情后为 元/吨。
	Unit string `json:"unit,omitempty"`
	// ObservedAt 是数据观测时间，带时区偏移的 RFC 3339。
	ObservedAt string `json:"observed_at,omitempty"`
	// AvailableAt 是数据可得时间，带时区偏移的 RFC 3339。
	AvailableAt string `json:"available_at,omitempty"`
	// ReceivedAt 是平台接收时间，带时区偏移的 RFC 3339。
	ReceivedAt string `json:"received_at,omitempty"`
	// Revision 是供应商修订标识或本次收到的版本。
	Revision string `json:"revision,omitempty"`
}

// 点价方式。
const (
	// PricingMethodCustomerTrade 表示客户在窗口内正常点价，价格采用对应指令的实际/假设成交价。
	PricingMethodCustomerTrade = "customer_trade"
	// PricingMethodSubstitute 表示客户逾期未点价后按合同约定执行代点价。
	PricingMethodSubstitute = "substitute"
)

// Scenario 是一组未来价格假设与客户点价事实。
type Scenario struct {
	// ID 是情景标识，本次运行内唯一。
	ID string `json:"id"`
	// Name 是情景名称。
	Name string `json:"name"`
	// PricingMethod 是点价方式；省略时兼容为 customer_trade。
	PricingMethod string `json:"pricing_method,omitempty"`
	// PricingDate 是实际发生点价/代点价的业务日。正常点价须在窗口内；代点价不得早于截止日。
	PricingDate string `json:"pricing_date"`
	// FutureSpotPrices 按采购日索引的未来采购参考价；值可为 null 表示缺价。
	FutureSpotPrices map[string]*PriceInput `json:"future_spot_prices,omitempty"`
	// PricingFutures 是销售定价采用的期货价格。正常点价为实际/假设成交价；默认代点价为官方收盘价。
	PricingFutures *PriceInput `json:"pricing_futures,omitempty"`
}

// Strategy 描述可控的采购与套保动作，所有情景共用同一组动作。
type Strategy struct {
	// ID 是方案标识，本次运行内唯一。
	ID string `json:"id"`
	// Name 是方案名称。
	Name string `json:"name"`
	// PurchaseBatches 是固定日期与吨数的采购批次，可为空（待采量为零时）。
	PurchaseBatches []PurchaseBatch `json:"purchase_batches"`
	// TargetHedgeTons 是旧版简化入口：在起点按指定合约建立空头，并在点价日全部平仓。
	// HedgeActions 非空时必须为 0，避免同一方案存在两套套保语义。
	TargetHedgeTons int `json:"target_hedge_tons,omitempty"`
	// HedgeActions 是显式套保操作节点；允许通过“旧合约平仓 + 新合约开仓”表达移仓。
	HedgeActions []HedgeAction `json:"hedge_actions,omitempty"`
}

// 套保动作类型与方向。
const (
	// HedgeActionOpen 表示开仓。
	HedgeActionOpen = "open"
	// HedgeActionClose 表示平仓。
	HedgeActionClose = "close"
	// HedgeDirectionShort 表示卖出空头套保。首期只支持销售合同对应的空头套保。
	HedgeDirectionShort = "short"
)

// HedgeAction 是一个实际或情景假设的套保操作节点。
type HedgeAction struct {
	// Date 是操作业务日，YYYY-MM-DD。
	Date string `json:"date"`
	// ContractCode 是该节点操作的期货合约；移仓的新旧合约分别填写各自代码。
	ContractCode string `json:"contract_code"`
	// Action 取 open 或 close。
	Action string `json:"action"`
	// Direction 首期固定为 short。
	Direction string `json:"direction"`
	// Lots 是实际操作手数，正整数。
	Lots int `json:"lots"`
	// Price 是该节点的实际成交价或显式情景假设价。
	Price PriceInput `json:"price"`
}

// PurchaseBatch 是一个固定日期与吨数的采购批次。
type PurchaseBatch struct {
	// Date 是采购日期，YYYY-MM-DD。
	Date string `json:"date"`
	// Tons 是采购吨数，正整数。
	Tons int `json:"tons"`
}

// SwitchPointRequest 是切换点分析参数。
//
// 只变化一个未来采购日的采购参考价，其他输入保持固定。
type SwitchPointRequest struct {
	// ScenarioID 是被分析的情景 ID。
	ScenarioID string `json:"scenario_id"`
	// StrategyAID 是方案 A 的 ID，可与方案 B 的动作不同但 ID 不可相同。
	StrategyAID string `json:"strategy_a_id"`
	// StrategyBID 是方案 B 的 ID。
	StrategyBID string `json:"strategy_b_id"`
	// PurchaseDate 是被变化价格的未来采购日，须被至少一个方案使用。
	PurchaseDate string `json:"purchase_date"`
	// LowerPrice 是分析区间下限，单位元/吨，须为正。
	LowerPrice string `json:"lower_price"`
	// UpperPrice 是分析区间上限，单位元/吨，须大于下限。
	UpperPrice string `json:"upper_price"`
}

// RunSnapshot 记录一次运行实际使用的输入，供同版本复算与结果核对。
type RunSnapshot struct {
	// SchemaVersion 是输入格式版本。
	SchemaVersion int `json:"schema_version"`
	// RuleVersion 是本次实际执行的规则版本。
	RuleVersion string `json:"rule_version"`
	// Input 是规范化后的输入，保留原提交的全部方案标识和顺序。
	Input RunRequest `json:"input"`
	// StrategyAliases 把去重项 ID 映射到代表方案 ID；无重复时省略。
	StrategyAliases map[string]string `json:"strategy_aliases,omitempty"`
}

// CandidateRequest 是候选生成请求。
type CandidateRequest struct {
	// SchemaVersion 是输入格式版本。
	SchemaVersion int `json:"schema_version"`
	// CaseType 是案例类型。
	CaseType string `json:"case_type"`
	// InitialState 提供销售数量、已采数量与日期范围。
	InitialState InitialState `json:"initial_state"`
	// PurchaseDates 是可采购日期，按升序展开；每个日期生成买齐待采量的方案。
	PurchaseDates []string `json:"purchase_dates"`
	// Split 是分批采购的日期与首批吨数档位，可省略。
	Split *CandidateSplit `json:"split,omitempty"`
	// HedgeTonsOptions 是目标套保吨数档位。
	HedgeTonsOptions []int `json:"hedge_tons_options"`
}

// CandidateSplit 是分批采购的日期与首批吨数档位。
type CandidateSplit struct {
	// EarlyDate 是较早的采购日，先买入 EarlyTonsOptions 指定的吨数。
	EarlyDate string `json:"early_date"`
	// LateDate 是较晚的采购日，补齐剩余吨数。
	LateDate string `json:"late_date"`
	// EarlyTonsOptions 是首批吨数档位，每项须大于 0 且小于待采数量。
	EarlyTonsOptions []int `json:"early_tons_options"`
}

// CandidateResult 是候选生成结果。
type CandidateResult struct {
	// Strategies 是去重后的候选方案，按首次出现的顺序排列。
	Strategies []Strategy `json:"strategies"`
	// Scope 是本次生成的范围与数量。
	Scope CandidateScope `json:"scope"`
	// Dedup 是去重关联，列出被合并的方案标识与代表方案。
	Dedup []StrategyAlias `json:"dedup,omitempty"`
}

// CandidateScope 是候选生成的范围与数量。
type CandidateScope struct {
	// PurchaseDates 是排序后的单日采购日期。
	PurchaseDates []string `json:"purchase_dates"`
	// SplitEarlyDate 是分批采购的早期日期，未分批时省略。
	SplitEarlyDate string `json:"split_early_date,omitempty"`
	// SplitLateDate 是分批采购的晚期日期，未分批时省略。
	SplitLateDate string `json:"split_late_date,omitempty"`
	// EarlyTonsOptions 是分批首批吨数档位。
	EarlyTonsOptions []int `json:"early_tons_options,omitempty"`
	// HedgeTonsOptions 是目标套保吨数档位。
	HedgeTonsOptions []int `json:"hedge_tons_options"`
	// GeneratedCount 是按档位展开的方案数量。
	GeneratedCount int `json:"generated_count"`
	// CandidateCount 是去重后的方案数量。
	CandidateCount int `json:"candidate_count"`
	// DuplicateCount 是被合并的方案数量。
	DuplicateCount int `json:"duplicate_count"`
}

// StrategyAlias 描述一个被合并的方案标识与它的代表方案。
type StrategyAlias struct {
	// StrategyID 是被合并的方案标识。
	StrategyID string `json:"strategy_id"`
	// RepresentativeID 是首次出现、真正参与计算的方案标识。
	RepresentativeID string `json:"representative_id"`
	// Name 是被合并方案的名称，供界面说明合并了什么。
	Name string `json:"name"`
}

// ScenarioExpandRequest 是情景展开请求。
type ScenarioExpandRequest struct {
	// SchemaVersion 是输入格式版本。
	SchemaVersion int `json:"schema_version"`
	// CaseType 是案例类型。
	CaseType string `json:"case_type"`
	// InitialState 提供日期范围，用于校验变化项的日期。
	InitialState InitialState `json:"initial_state"`
	// BaseScenario 是被展开的基准情景。
	BaseScenario Scenario `json:"base_scenario"`
	// Variations 是要展开的变化列表。
	Variations []ScenarioVariation `json:"variations"`
}

// ScenarioVariation 是一个情景变体：名称与逐项变化。
type ScenarioVariation struct {
	// Name 是变体名称。
	Name string `json:"name"`
	// Changes 是显式增减项，每项改一个价格。
	Changes []ScenarioChange `json:"changes"`
}

// ScenarioChange 是一项价格增减。
type ScenarioChange struct {
	// Field 是被修改的价格字段，取 future_spot 或 pricing_futures。
	Field string `json:"field"`
	// Date 是被修改的价格业务日期。
	Date string `json:"date"`
	// Delta 是有符号十进制增减量，单位元/吨，最多两位小数。
	Delta string `json:"delta"`
}

// ScenarioExpandResult 是情景展开结果。
type ScenarioExpandResult struct {
	// Scenarios 是展开后的情景，顺序与请求中的变化列表一致。
	Scenarios []Scenario `json:"scenarios"`
	// AppliedChanges 是实际应用的增减项数量。
	AppliedChanges int `json:"applied_changes"`
}

// 情景变化项字段名。
const (
	// ChangeFieldFutureSpot 表示修改某采购日的未来采购参考价。
	ChangeFieldFutureSpot = "future_spot"
	// ChangeFieldPricingFutures 表示修改点价日期货参考价。
	ChangeFieldPricingFutures = "pricing_futures"
)
