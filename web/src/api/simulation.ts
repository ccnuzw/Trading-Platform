/**
 * 推演领域的请求函数与前端类型。
 *
 * 页面只使用本文件导出的前端结构（camelCase）；后端原始结构（snake_case）只在本文件
 * 内部出现：请求在这里组装、响应在这里转换（web/AGENTS.md 第 2 条）。
 *
 * 三个接口都需登录，令牌由请求层统一注入（src/utils/requests.ts）。
 */
import { http, type Envelope } from "@/utils/requests";

/** 输入格式版本；与后端 simulation.SchemaVersion 一致。 */
export const SIMULATION_SCHEMA_VERSION = 1;

/** 首期案例类型：玉米基差销售；与后端 simulation.CaseTypeCornBasisSale 一致。 */
export const SIMULATION_CASE_TYPE = "corn_basis_sale";

/** 价格来源：示例、人工输入、已配置的行情供应商或 Agent 建议。 */
export type PriceSource = "example" | "manual" | "provider" | "agent";

/** 价格类型：参考价、供应商现货报价或期货成交/收盘/结算价。 */
export type SimulationPriceType =
  | "spot_reference"
  | "futures_reference"
  | "spot_quote"
  | "futures_trade"
  | "futures_close"
  | "futures_settlement";

/** 价格用途：参考报价或未来假设。 */
export type PriceUsage = "reference" | "assumption";

/** 供应商报价的时效状态：可用或已过期（过期报价只能作为假设使用）。 */
export type PriceMarketStatus = "available" | "stale";

/** 组合计算状态：可算、违反约束或缺少有效输入。 */
export type EntryStatus = "valid" | "constraint_violation" | "missing_or_invalid_input";

/** 对照状态：未选对照、可比较或对照不可算。 */
export type BaselineStatus = "not_selected" | "comparable" | "baseline_unavailable";

/** 切换点分析状态：有交点、端点持平、始终持平、始终一方占优或无法分析。 */
export type SwitchPointStatus =
  | "crossing"
  | "boundary_tie"
  | "always_tied"
  | "no_crossing"
  | "unavailable";

/** 情景变化项字段：某采购日的未来采购参考价，或点价日期货参考价。 */
export type ScenarioChangeField = "future_spot" | "pricing_futures";

/** 一项价格输入；价格类型默认由所在位置决定，供应商报价保留其原始类型与来源元数据。 */
export interface SimulationPrice {
  /** 价格，元/吨；最多两位小数，空字符串表示未填。 */
  amount: string;
  /** 用途：参考报价或未来假设。 */
  usage: PriceUsage;
  /** 来源：示例、人工输入、行情供应商或 Agent 建议。 */
  source: PriceSource;
  /** 供应商报价时效状态，仅 source=provider 时填写。 */
  marketStatus?: PriceMarketStatus;
  /** 价格类型；未填时由所在位置决定（非供应商来源使用参考价类型）。 */
  priceType?: SimulationPriceType;
  /** 行情来源标识，仅 source=provider 时填写。 */
  dataSourceId?: string;
  /** 供应商报价标识。 */
  providerQuoteId?: string;
  /** 平台商品或合约标识。 */
  instrument?: string;
  /** 现货报价地区。 */
  region?: string;
  /** 现货报价口径。 */
  quoteBasis?: string;
  /** 报价币种。 */
  currency?: string;
  /** 计价单位。 */
  unit?: string;
  /** 数据观测时间，RFC 3339。 */
  observedAt?: string;
  /** 数据可得时间，RFC 3339。 */
  availableAt?: string;
  /** 平台接收时间，RFC 3339。 */
  receivedAt?: string;
  /** 供应商修订标识或本次收到的版本。 */
  revision?: string;
}

/** 客户点价方式。 */
export type SimulationPricingMethod = "customer_trade" | "substitute";

/** 逾期代点价规则类型。 */
export type SimulationSubstitutePricingRuleType =
  | "deadline_close_or_next_trading_day"
  | "contract_rule";

/** 逾期代点价规则；自定义合同规则必须保存条款说明。 */
export interface SimulationSubstitutePricingRule {
  type: SimulationSubstitutePricingRuleType;
  description: string;
}

/** 套保动作类型与方向。 */
export type SimulationHedgeActionType = "open" | "close";
export type SimulationHedgeDirection = "short";

/** 一个显式套保操作节点；价格必须是实际成交价或显式情景假设价。 */
export interface SimulationHedgeAction {
  date: string;
  contractCode: string;
  action: SimulationHedgeActionType;
  direction: SimulationHedgeDirection;
  lots: string;
  price: SimulationPrice;
}

/** 初始状态；数量保持用户输入的原始字符串，提交时才解析成整数。 */
export interface SimulationInitialState {
  /** 推演起始日，YYYY-MM-DD。 */
  startDate: string;
  /** 已采快照的成交截止时点；省略时由后端规范化为起始日上海时区零点。 */
  purchaseCutoffAt?: string;
  /** 点价窗口开始日。 */
  pricingStartDate: string;
  /** 点价窗口截止日。 */
  pricingDeadline: string;
  /** 交付截止日，所有采购批次必须在此日或之前完成。 */
  deliveryDeadline: string;
  /** 销售吨数，整数吨。 */
  saleTons: string;
  /** 合同基差，元/吨，可为负。 */
  contractBasis: string;
  /** 已采购吨数，整数吨，介于 0 与销售吨数之间。 */
  purchasedTons: string;
  /** 已采购加权成本，元/吨；已采量为 0 时可留空。 */
  purchasedUnitCost: string;
  /** 起点采购参考价。 */
  spotStart: SimulationPrice;
  /** 起点期货参考价，也是套保开仓价。 */
  futuresStart: SimulationPrice;
  /** 点价与套保共用的期货合约代码。 */
  futuresContractCode: string;
  /** 合约乘数，正整数吨/手。 */
  contractMultiplier: string;
  /** 客户逾期未点价时采用的可复现代点价规则。 */
  substitutePricingRule?: SimulationSubstitutePricingRule;
}

/** 某个未来采购日的参考价；price 为 null 表示该日缺价。 */
export interface SimulationSpotPrice {
  /** 采购日，YYYY-MM-DD。 */
  date: string;
  /** 该日采购参考价；null 表示缺价。 */
  price: SimulationPrice | null;
}

/** 一个情景：客户点价日与未来价格假设。 */
export interface SimulationScenario {
  /** 情景标识，本次运行内唯一。 */
  id: string;
  /** 情景名称。 */
  name: string;
  /** 点价方式；正常点价或逾期代点价。 */
  pricingMethod?: SimulationPricingMethod;
  /** 实际发生客户点价或代点价的业务日。 */
  pricingDate: string;
  /** 按采购日升序排列的未来采购参考价。 */
  futureSpotPrices: SimulationSpotPrice[];
  /** 销售定价采用的期货价；正常点价为实际/假设成交价，代点价为规则采用价；null 表示缺价。 */
  pricingFutures: SimulationPrice | null;
  /** 是否参与本次比较。 */
  selected: boolean;
}

/** 一个采购批次：固定日期与吨数。 */
export interface SimulationPurchaseBatch {
  /** 采购日期，YYYY-MM-DD。 */
  date: string;
  /** 采购吨数，整数吨，保持用户输入的原始字符串。 */
  tons: string;
}

/** 一个候选或手工方案。 */
export interface SimulationStrategy {
  /** 方案标识，本次运行内唯一。 */
  id: string;
  /** 方案名称。 */
  name: string;
  /** 采购批次，可为空（待采量为零时）。 */
  batches: SimulationPurchaseBatch[];
  /** v1 兼容入口：起点目标套保吨数；显式节点非空时必须为 0。 */
  targetHedgeTons: string;
  /** v2 显式套保节点；支持实际建平仓与移仓。 */
  hedgeActions?: SimulationHedgeAction[];
  /** 是否参与本次比较。 */
  selected: boolean;
}

/** 切换点分析参数：只变化一个未来采购日的采购参考价。 */
export interface SimulationSwitchPointRequest {
  /** 被分析的情景标识。 */
  scenarioId: string;
  /** 方案 A 的标识。 */
  strategyAId: string;
  /** 方案 B 的标识。 */
  strategyBId: string;
  /** 被变化价格的未来采购日。 */
  purchaseDate: string;
  /** 分析区间下限，元/吨。 */
  lowerPrice: string;
  /** 分析区间上限，元/吨。 */
  upperPrice: string;
}

/** 工作台草稿：一次运行要提交的全部输入，含每个情景与方案的参与选择。 */
export interface SimulationDraft {
  /** 初始状态。 */
  initialState: SimulationInitialState;
  /** 未来情景。 */
  scenarios: SimulationScenario[];
  /** 候选与手工方案。 */
  strategies: SimulationStrategy[];
  /** 对照方案标识；null 表示不选对照。 */
  baselineStrategyId: string | null;
  /** 切换点分析参数；null 表示本次不分析。 */
  switchPoint: SimulationSwitchPointRequest | null;
}

/** 候选生成档位的原始输入：逗号分隔的日期与吨数，保留文本便于编辑。 */
export interface SimulationTierInput {
  /** 可采购日期列表，逗号分隔。 */
  purchaseDates: string;
  /** 分批采购的较早日期；留空表示不生成分批方案。 */
  earlyDate: string;
  /** 分批采购的较晚日期；留空表示不生成分批方案。 */
  lateDate: string;
  /** 分批首批吨数档位，逗号分隔。 */
  earlyTonsOptions: string;
  /** 目标套保吨数档位，逗号分隔。 */
  hedgeTonsOptions: string;
}

/** 分批采购的日期与首批吨数档位。 */
export interface SimulationCandidateSplit {
  /** 较早的采购日。 */
  earlyDate: string;
  /** 较晚的采购日。 */
  lateDate: string;
  /** 首批吨数档位。 */
  earlyTonsOptions: number[];
}

/** 解析后的候选生成档位。 */
export interface SimulationCandidateTiers {
  /** 可采购日期。 */
  purchaseDates: string[];
  /** 分批采购档位；null 表示不生成分批方案。 */
  split: SimulationCandidateSplit | null;
  /** 目标套保吨数档位。 */
  hedgeTonsOptions: number[];
}

/** 候选生成请求的前端结构。 */
export interface SimulationCandidateInput {
  /** 初始状态提供销售数量、已采数量与日期范围。 */
  initialState: SimulationInitialState;
  /** 生成档位。 */
  tiers: SimulationCandidateTiers;
}

/** 候选生成的范围与数量。 */
export interface SimulationCandidateScope {
  /** 排序后的单日采购日期。 */
  purchaseDates: string[];
  /** 分批采购的早期日期；未分批时为 null。 */
  splitEarlyDate: string | null;
  /** 分批采购的晚期日期；未分批时为 null。 */
  splitLateDate: string | null;
  /** 分批首批吨数档位。 */
  earlyTonsOptions: number[];
  /** 目标套保吨数档位。 */
  hedgeTonsOptions: number[];
  /** 按档位展开的方案数量。 */
  generatedCount: number;
  /** 去重后的方案数量。 */
  candidateCount: number;
  /** 被合并的方案数量。 */
  duplicateCount: number;
}

/** 一个被合并的方案与它的代表方案。 */
export interface SimulationCandidateAlias {
  /** 被合并的方案标识。 */
  strategyId: string;
  /** 首次出现、真正参与计算的方案标识。 */
  representativeId: string;
  /** 被合并方案的名称。 */
  name: string;
}

/** 候选生成结果。 */
export interface SimulationCandidateSet {
  /** 去重后的候选方案，按首次出现的顺序排列。 */
  strategies: SimulationStrategy[];
  /** 本次生成的范围与数量。 */
  scope: SimulationCandidateScope;
  /** 去重关联：被合并的方案与代表方案。 */
  aliases: SimulationCandidateAlias[];
}

/** 情景变体的一项价格增减。 */
export interface SimulationScenarioChange {
  /** 被修改的价格字段。 */
  field: ScenarioChangeField;
  /** 被修改的价格业务日期。 */
  date: string;
  /** 有符号增减量，元/吨。 */
  delta: string;
}

/** 一个情景变体：名称与逐项变化。 */
export interface SimulationVariationInput {
  /** 变体名称。 */
  name: string;
  /** 显式增减项。 */
  changes: SimulationScenarioChange[];
}

/** 情景展开请求的前端结构。 */
export interface SimulationExpansionInput {
  /** 初始状态提供日期范围，用于校验变化项的日期。 */
  initialState: SimulationInitialState;
  /** 被展开的基准情景。 */
  baseScenario: SimulationScenario;
  /** 要展开的变化列表。 */
  variations: SimulationVariationInput[];
}

/** 情景展开结果。 */
export interface SimulationScenarioExpansion {
  /** 展开后的情景，顺序与请求中的变化列表一致。 */
  scenarios: SimulationScenario[];
  /** 实际应用的增减项数量。 */
  appliedChanges: number;
}

/** 一次运行的提交输入：只含参与比较的情景与方案。 */
export interface SimulationRunInput {
  /** 提交时客户端草稿版本，只用于把结果关联回当时的草稿。 */
  draftRevision: number;
  /** 初始状态快照。 */
  initialState: SimulationInitialState;
  /** 参与比较的情景。 */
  scenarios: SimulationScenario[];
  /** 参与比较的方案。 */
  strategies: SimulationStrategy[];
  /** 对照方案标识；null 表示不选对照。 */
  baselineStrategyId: string | null;
  /** 切换点分析参数；null 表示不分析。 */
  switchPoint: SimulationSwitchPointRequest | null;
  /** 规则版本；仅按快照复算时显式携带，正常提交交给服务端选当前版本。 */
  ruleVersion?: string;
}

/** 一条问题明细：组合级或切换点级。 */
export interface SimulationIssue {
  /** 原因码，由后端给出，供程序判断。 */
  reason: string;
  /** 出问题的输入字段，可直接指到表单上的位置。 */
  field: string;
  /** 问题涉及的业务日期；无则为空字符串。 */
  date: string;
  /** 问题适用的方案标识；组合级问题才有。 */
  strategyId: string;
  /** 问题适用的情景标识；组合级问题才有。 */
  scenarioId: string;
  /** 面向用户的说明。 */
  message: string;
}

/** 一个采购批次的成本明细。 */
export interface SimulationPlannedPurchase {
  /** 采购日期。 */
  date: string;
  /** 采购吨数。 */
  tons: number;
  /** 采购参考价，元/吨。 */
  price: string;
  /** 该批成本，元。 */
  cost: string;
}

/** 套保明细：关联合约与参考价格。 */
/** 显式套保节点的结果明细。 */
export interface SimulationHedgeActionDetail {
  date: string;
  contractCode: string;
  action: SimulationHedgeActionType;
  direction: SimulationHedgeDirection;
  lots: number;
  price: string;
  realizedPnl: string;
}

export interface SimulationHedgeDetail {
  /** v1 单段套保使用的合约代码；显式节点模式可为空。 */
  contractCode: string;
  /** 合约乘数，吨/手。 */
  contractMultiplier: number;
  /** 开仓业务日期，固定为起点。 */
  openDate: string;
  /** 平仓业务日期，等于情景的点价日。 */
  closeDate: string;
  /** 开仓参考价，元/吨。 */
  openReferencePrice: string;
  /** 平仓参考价，元/吨。 */
  closeReferencePrice: string;
  /** 实际套保手数。 */
  lots: number;
  /** 套保覆盖吨数。 */
  coveredTons: number;
  /** v2 显式套保节点及逐节点已实现损益。 */
  actions: SimulationHedgeActionDetail[];
}

/** 一个有效组合的金额明细；后端金额按元级口径返回十进制字符串，单位元。 */
export interface SimulationBreakdown {
  /** 销售单价，等于点价日期货参考价加合同基差。 */
  saleUnitPrice: string;
  /** 销售收入。 */
  saleRevenue: string;
  /** 已采购部分的成本。 */
  purchasedCost: string;
  /** 本次方案新增采购的成本。 */
  plannedPurchaseCost: string;
  /** 已采成本加新增采购成本。 */
  totalPurchaseCost: string;
  /** 模拟空头套保损益。 */
  hedgePnl: string;
  /** 预计毛利。 */
  grossProfit: string;
  /** 实际套保手数。 */
  hedgeLots: number;
  /** 起点空头未覆盖的销售吨数。 */
  uncoveredTons: number;
  /** 按日期列出的新增采购明细。 */
  plannedPurchases: SimulationPlannedPurchase[];
  /** 套保明细。 */
  hedge: SimulationHedgeDetail;
}

/** 一个情景 × 方案组合的结果。 */
export interface SimulationStrategyEntry {
  /** 方案标识。 */
  strategyId: string;
  /** 计算状态。 */
  status: EntryStatus;
  /** 无效项的问题明细。 */
  issues: SimulationIssue[];
  /** 有效项在该情景下的名次；无效项为 null。 */
  rank: number | null;
  /** 有效项的金额明细；无效项为 null。 */
  breakdown: SimulationBreakdown | null;
  /** 有效项的对照状态。 */
  baselineStatus: BaselineStatus;
  /** 候选毛利减对照毛利，仅对照可比较时提供。 */
  baselineDelta: string | null;
  /** 对照不可算的原因。 */
  baselineIssues: SimulationIssue[];
}

/** 一个情景下的全部方案结果。 */
export interface SimulationScenarioOutcome {
  /** 情景标识。 */
  scenarioId: string;
  /** 并列最优的方案标识；无有效方案时为空。 */
  bestStrategyIds: string[];
  /** 先按预计毛利降序列出有效方案，再列出无效方案。 */
  entries: SimulationStrategyEntry[];
}

/** 一个方案跨情景的汇总。 */
export interface SimulationStrategySummary {
  /** 方案标识。 */
  strategyId: string;
  /** 有效结果的情景数量。 */
  validScenarioCount: number;
  /** 本次运行的情景总数。 */
  scenarioCount: number;
  /** 有效情景中的最低预计毛利；覆盖不完整时为 null。 */
  minGrossProfit: string | null;
  /** 有效情景中的最高预计毛利；覆盖不完整时为 null。 */
  maxGrossProfit: string | null;
  /** 最高与最低预计毛利之差；覆盖不完整时为 null。 */
  grossProfitRange: string | null;
  /** 没有有效结果的情景标识。 */
  missingScenarioIds: string[];
}

/** 两个方案在指定采购价上的切换点分析结果。 */
export interface SimulationSwitchPointOutcome {
  /** 分析状态。 */
  status: SwitchPointStatus;
  /** 被分析的情景标识。 */
  scenarioId: string;
  /** 方案 A 的去重后标识。 */
  strategyAId: string;
  /** 方案 B 的去重后标识。 */
  strategyBId: string;
  /** 被变化价格的采购日。 */
  purchaseDate: string;
  /** 分析区间下限。 */
  lowerPrice: string;
  /** 分析区间上限。 */
  upperPrice: string;
  /** 两方案毛利持平的价格；无法用分表示或始终持平时为 null。 */
  tiePrice: string | null;
  /** 夹住临界点的较低可输入价格。 */
  adjacentBelowPrice: string | null;
  /** 夹住临界点的较高可输入价格。 */
  adjacentAbovePrice: string | null;
  /** 价格低于临界点时毛利更高的方案。 */
  belowStrategyId: string | null;
  /** 价格高于临界点时毛利更高的方案。 */
  aboveStrategyId: string | null;
  /** 区间内始终占优的方案。 */
  dominantStrategyId: string | null;
  /** 无法分析的原因明细。 */
  issues: SimulationIssue[];
}

/** 一次运行的完整结果。 */
export interface SimulationRunOutcome {
  /** 运行标识，只用于关联这一轮结果。 */
  runId: string;
  /** 规范化输入快照与规则版本的确定性指纹。 */
  snapshotId?: string;
  /** 本次实际执行的规则版本。 */
  ruleVersion: string;
  /** 本次实际执行的输入格式版本。 */
  schemaVersion: number;
  /** 规范化后的提交输入，供同版本复算与价格来源展示。 */
  submitted: SimulationRunInput;
  /** 去重关联：被合并方案标识 → 代表方案标识。 */
  strategyAliases: Record<string, string>;
  /** 按提交顺序返回每个情景的结果。 */
  scenarios: SimulationScenarioOutcome[];
  /** 按提交顺序返回每个去重后方案跨情景的汇总。 */
  summaries: SimulationStrategySummary[];
  /** 切换点分析结果；未提交切换点参数时为 null。 */
  switchPoint: SimulationSwitchPointOutcome | null;
}

/** 后端价格输入。 */
interface BackendPriceInput {
  amount: string;
  business_date?: string;
  price_type: string;
  usage: string;
  source: string;
  data_source_id?: string;
  provider_quote_id?: string;
  instrument?: string;
  region?: string;
  quote_basis?: string;
  currency?: string;
  unit?: string;
  observed_at?: string;
  available_at?: string;
  received_at?: string;
  revision?: string;
  market_status?: string;
}

/** 后端初始状态。 */
interface BackendInitialState {
  start_date: string;
  purchase_cutoff_at?: string;
  pricing_start_date: string;
  pricing_deadline: string;
  delivery_deadline: string;
  sale_tons: number;
  contract_basis: string;
  purchased_tons: number;
  purchased_unit_cost?: string;
  spot_start: BackendPriceInput;
  futures_start: BackendPriceInput;
  futures_contract_code: string;
  contract_multiplier: number;
  substitute_pricing_rule?: {
    type: SimulationSubstitutePricingRuleType;
    description?: string;
  };
}

/** 后端情景。 */
interface BackendScenario {
  id: string;
  name: string;
  pricing_method?: SimulationPricingMethod;
  pricing_date: string;
  future_spot_prices?: Record<string, BackendPriceInput | null>;
  pricing_futures?: BackendPriceInput | null;
}

/** 后端采购批次。 */
interface BackendPurchaseBatch {
  date: string;
  tons: number;
}

/** 后端方案。 */
interface BackendHedgeAction {
  date: string;
  contract_code: string;
  action: SimulationHedgeActionType;
  direction: SimulationHedgeDirection;
  lots: number;
  price: BackendPriceInput;
}

interface BackendStrategy {
  id: string;
  name: string;
  purchase_batches: BackendPurchaseBatch[];
  target_hedge_tons: number;
  hedge_actions?: BackendHedgeAction[];
}

/** 后端切换点参数。 */
interface BackendSwitchPointRequest {
  scenario_id: string;
  strategy_a_id: string;
  strategy_b_id: string;
  purchase_date: string;
  lower_price: string;
  upper_price: string;
}

/** 后端运行请求。 */
interface BackendRunRequest {
  schema_version: number;
  draft_revision: number;
  case_type: string;
  rule_version?: string;
  initial_state: BackendInitialState;
  scenarios: BackendScenario[];
  strategies: BackendStrategy[];
  baseline_strategy_id?: string;
  switch_point?: BackendSwitchPointRequest;
}

/** 后端问题明细。 */
interface BackendIssue {
  reason: string;
  field: string;
  date?: string;
  strategy_id?: string;
  scenario_id?: string;
  message: string;
}

/** 后端采购批次成本明细。 */
interface BackendPlannedPurchase {
  date: string;
  tons: number;
  price: string;
  cost: string;
}

/** 后端套保明细。 */
interface BackendHedgeActionDetail {
  date: string;
  contract_code: string;
  action: SimulationHedgeActionType;
  direction: SimulationHedgeDirection;
  lots: number;
  price: string;
  realized_pnl: string;
}

interface BackendHedgeDetail {
  contract_code?: string;
  contract_multiplier: number;
  open_date?: string;
  close_date?: string;
  open_reference_price?: string;
  close_reference_price?: string;
  lots: number;
  covered_tons: number;
  actions?: BackendHedgeActionDetail[];
}

/** 后端金额明细。 */
interface BackendBreakdown {
  sale_unit_price: string;
  sale_revenue: string;
  purchased_cost: string;
  planned_purchase_cost: string;
  total_purchase_cost: string;
  hedge_pnl: string;
  gross_profit: string;
  hedge_lots: number;
  uncovered_tons: number;
  planned_purchases: BackendPlannedPurchase[];
  hedge: BackendHedgeDetail;
}

/** 后端组合结果。 */
interface BackendStrategyEntry {
  strategy_id: string;
  status: string;
  issues?: BackendIssue[];
  rank?: number;
  breakdown?: BackendBreakdown;
  baseline_status?: string;
  baseline_delta?: string;
  baseline_issues?: BackendIssue[];
}

/** 后端情景结果。 */
interface BackendScenarioResult {
  scenario_id: string;
  best_strategy_ids?: string[];
  entries?: BackendStrategyEntry[];
}

/** 后端方案汇总。 */
interface BackendStrategySummary {
  strategy_id: string;
  valid_scenario_count: number;
  scenario_count: number;
  min_gross_profit?: string;
  max_gross_profit?: string;
  gross_profit_range?: string;
  missing_scenario_ids?: string[];
}

/** 后端切换点结果。 */
interface BackendSwitchPointResult {
  status: string;
  scenario_id: string;
  strategy_a_id: string;
  strategy_b_id: string;
  purchase_date: string;
  lower_price: string;
  upper_price: string;
  tie_price?: string;
  adjacent_below_price?: string;
  adjacent_above_price?: string;
  below_strategy_id?: string;
  above_strategy_id?: string;
  dominant_strategy_id?: string;
  issues?: BackendIssue[];
}

/** 后端运行快照。 */
interface BackendRunSnapshot {
  schema_version: number;
  rule_version: string;
  input: BackendRunRequest;
  strategy_aliases?: Record<string, string>;
}

/** 后端运行结果。 */
interface BackendRunResult {
  run_id: string;
  snapshot_id: string;
  snapshot: BackendRunSnapshot;
  scenario_results?: BackendScenarioResult[];
  strategy_summaries?: BackendStrategySummary[];
  switch_point_result?: BackendSwitchPointResult | null;
}

/** 后端候选生成范围。 */
interface BackendCandidateScope {
  purchase_dates?: string[];
  split_early_date?: string;
  split_late_date?: string;
  early_tons_options?: number[];
  hedge_tons_options?: number[];
  generated_count: number;
  candidate_count: number;
  duplicate_count: number;
}

/** 后端去重关联。 */
interface BackendStrategyAlias {
  strategy_id: string;
  representative_id: string;
  name: string;
}

/** 后端候选生成结果。 */
interface BackendCandidateResult {
  strategies?: BackendStrategy[];
  scope: BackendCandidateScope;
  dedup?: BackendStrategyAlias[];
}

/** 后端情景展开结果。 */
interface BackendScenarioExpandResult {
  scenarios?: BackendScenario[];
  applied_changes: number;
}

/**
 * 把用户输入的数量文本解析成整数。
 *
 * 解析不出时返回 null：调用方用它判断「没填」和「填了但不合法」，不把非法值悄悄当成 0。
 *
 * @param value 用户输入的文本
 * @returns 整数，或 null
 */
export function parseIntegerText(value: string): number | null {
  const text = value.trim();
  if (!/^[+-]?\d+$/.test(text)) {
    return null;
  }
  const parsed = Number(text);
  return Number.isSafeInteger(parsed) ? parsed : null;
}

/**
 * 把数量文本转成提交用的整数。
 *
 * 无法解析时退回 0，交给后端按字段报错：字段级业务校验只有一处真源，前端不另抄一份规则。
 *
 * @param value 用户输入的文本
 * @returns 整数；无法解析时为 0
 */
function toInteger(value: string, field: string): number {
  const parsed = parseIntegerText(value);
  if (parsed === null) {
    throw new Error(`${field}必须为安全范围内的整数`);
  }
  return parsed;
}

/** 允许出现在价格项上的价格类型。 */
const PRICE_TYPES: SimulationPriceType[] = [
  "spot_reference",
  "futures_reference",
  "spot_quote",
  "futures_trade",
  "futures_close",
  "futures_settlement",
];

/**
 * 把后端价格类型转成前端允许的取值；无法识别时返回 undefined。
 *
 * @param value 后端 price_type
 * @returns 前端价格类型或 undefined
 */
function mapPriceType(value: string | undefined): SimulationPriceType | undefined {
  return PRICE_TYPES.find((item) => item === value);
}

/**
 * 把后端价格转成前端结构。
 *
 * 价格类型与供应商元数据只在存在时保留；用途与来源用于展示价格出处和复算快照。
 *
 * @param raw 后端价格
 * @returns 前端价格
 */
function mapPrice(raw: BackendPriceInput): SimulationPrice {
  const price: SimulationPrice = {
    amount: raw.amount ?? "",
    usage: raw.usage === "reference" ? "reference" : "assumption",
    source:
      raw.source === "example"
        ? "example"
        : raw.source === "provider"
          ? "provider"
          : raw.source === "agent"
            ? "agent"
            : "manual",
  };
  const priceType = mapPriceType(raw.price_type);
  if (priceType) {
    price.priceType = priceType;
  }
  assignOptional(price, "dataSourceId", raw.data_source_id);
  assignOptional(price, "providerQuoteId", raw.provider_quote_id);
  assignOptional(price, "instrument", raw.instrument);
  assignOptional(price, "region", raw.region);
  assignOptional(price, "quoteBasis", raw.quote_basis);
  assignOptional(price, "currency", raw.currency);
  assignOptional(price, "unit", raw.unit);
  assignOptional(price, "observedAt", raw.observed_at);
  assignOptional(price, "availableAt", raw.available_at);
  assignOptional(price, "receivedAt", raw.received_at);
  assignOptional(price, "revision", raw.revision);
  if (raw.market_status === "available" || raw.market_status === "stale") {
    price.marketStatus = raw.market_status;
  }
  return price;
}

/**
 * 把后端非空字符串字段写入前端价格的同名可选字段。
 *
 * @param target 前端价格
 * @param key 前端字段名
 * @param value 后端字段值
 */
function assignOptional(
  target: SimulationPrice,
  key:
    | "dataSourceId"
    | "providerQuoteId"
    | "instrument"
    | "region"
    | "quoteBasis"
    | "currency"
    | "unit"
    | "observedAt"
    | "availableAt"
    | "receivedAt"
    | "revision",
  value: string | undefined,
): void {
  if (value && value !== "") {
    target[key] = value;
  }
}

/**
 * 把后端情景转成前端结构。
 *
 * 未来采购价按日期升序展开成数组：数组顺序稳定，页面不必依赖对象的键顺序。
 * 转换回来的情景默认参与比较。
 *
 * @param raw 后端情景
 * @returns 前端情景
 */
function mapScenario(raw: BackendScenario): SimulationScenario {
  const prices = raw.future_spot_prices ?? {};
  const dates = Object.keys(prices).sort();
  return {
    id: raw.id ?? "",
    name: raw.name ?? "",
    pricingMethod: raw.pricing_method === "substitute" ? "substitute" : "customer_trade",
    pricingDate: raw.pricing_date ?? "",
    futureSpotPrices: dates.map((date) => {
      const price = prices[date];
      return { date, price: price ? mapPrice(price) : null };
    }),
    pricingFutures: raw.pricing_futures ? mapPrice(raw.pricing_futures) : null,
    selected: true,
  };
}

/**
 * 把后端方案转成前端结构；转换回来的方案默认参与比较。
 *
 * @param raw 后端方案
 * @returns 前端方案
 */
function mapStrategy(raw: BackendStrategy): SimulationStrategy {
  return {
    id: raw.id ?? "",
    name: raw.name ?? "",
    batches: (raw.purchase_batches ?? []).map((batch) => ({
      date: batch.date ?? "",
      tons: String(batch.tons ?? 0),
    })),
    targetHedgeTons: String(raw.target_hedge_tons ?? 0),
    hedgeActions: (raw.hedge_actions ?? []).map((item) => ({
      date: item.date ?? "",
      contractCode: item.contract_code ?? "",
      action: item.action === "close" ? "close" : "open",
      direction: "short",
      lots: String(item.lots ?? 0),
      price: item.price
        ? mapPrice(item.price)
        : { amount: "", usage: "assumption", source: "manual" },
    })),
    selected: true,
  };
}

/**
 * 把后端问题明细转成前端结构。
 *
 * @param raw 后端问题明细
 * @returns 前端问题明细
 */
function mapIssue(raw: BackendIssue): SimulationIssue {
  return {
    reason: raw.reason ?? "",
    field: raw.field ?? "",
    date: raw.date ?? "",
    strategyId: raw.strategy_id ?? "",
    scenarioId: raw.scenario_id ?? "",
    message: raw.message ?? "",
  };
}

/**
 * 把后端金额明细转成前端结构。
 *
 * @param raw 后端金额明细
 * @returns 前端金额明细
 */
function mapBreakdown(raw: BackendBreakdown): SimulationBreakdown {
  const hedge = raw.hedge ?? ({} as Partial<BackendHedgeDetail>);
  return {
    saleUnitPrice: raw.sale_unit_price ?? "",
    saleRevenue: raw.sale_revenue ?? "",
    purchasedCost: raw.purchased_cost ?? "",
    plannedPurchaseCost: raw.planned_purchase_cost ?? "",
    totalPurchaseCost: raw.total_purchase_cost ?? "",
    hedgePnl: raw.hedge_pnl ?? "",
    grossProfit: raw.gross_profit ?? "",
    hedgeLots: raw.hedge_lots ?? 0,
    uncoveredTons: raw.uncovered_tons ?? 0,
    plannedPurchases: (raw.planned_purchases ?? []).map((item) => ({
      date: item.date ?? "",
      tons: item.tons ?? 0,
      price: item.price ?? "",
      cost: item.cost ?? "",
    })),
    hedge: {
      contractCode: hedge.contract_code ?? "",
      contractMultiplier: hedge.contract_multiplier ?? 0,
      openDate: hedge.open_date ?? "",
      closeDate: hedge.close_date ?? "",
      openReferencePrice: hedge.open_reference_price ?? "",
      closeReferencePrice: hedge.close_reference_price ?? "",
      lots: hedge.lots ?? 0,
      coveredTons: hedge.covered_tons ?? 0,
      actions: (hedge.actions ?? []).map((item) => ({
        date: item.date ?? "",
        contractCode: item.contract_code ?? "",
        action: item.action === "close" ? "close" : "open",
        direction: "short",
        lots: item.lots ?? 0,
        price: item.price ?? "",
        realizedPnl: item.realized_pnl ?? "",
      })),
    },
  };
}

/**
 * 把后端组合结果转成前端结构。
 *
 * 无效项没有排名与金额明细，转换后统一成 null，页面不必再判断字段在不在。
 *
 * @param raw 后端组合结果
 * @returns 前端组合结果
 */
function mapEntry(raw: BackendStrategyEntry): SimulationStrategyEntry {
  return {
    strategyId: raw.strategy_id ?? "",
    status:
      raw.status === "valid"
        ? "valid"
        : raw.status === "constraint_violation"
          ? "constraint_violation"
          : "missing_or_invalid_input",
    issues: (raw.issues ?? []).map(mapIssue),
    rank: typeof raw.rank === "number" ? raw.rank : null,
    breakdown: raw.breakdown ? mapBreakdown(raw.breakdown) : null,
    baselineStatus:
      raw.baseline_status === "comparable"
        ? "comparable"
        : raw.baseline_status === "baseline_unavailable"
          ? "baseline_unavailable"
          : "not_selected",
    baselineDelta: raw.baseline_delta ?? null,
    baselineIssues: (raw.baseline_issues ?? []).map(mapIssue),
  };
}

/**
 * 把后端情景结果转成前端结构。
 *
 * @param raw 后端情景结果
 * @returns 前端情景结果
 */
function mapScenarioOutcome(raw: BackendScenarioResult): SimulationScenarioOutcome {
  return {
    scenarioId: raw.scenario_id ?? "",
    bestStrategyIds: raw.best_strategy_ids ?? [],
    entries: (raw.entries ?? []).map(mapEntry),
  };
}

/**
 * 把后端方案汇总转成前端结构。
 *
 * 覆盖不完整时后端不给金额区间，转换后为 null，页面据此说明缺哪个情景。
 *
 * @param raw 后端方案汇总
 * @returns 前端方案汇总
 */
function mapSummary(raw: BackendStrategySummary): SimulationStrategySummary {
  return {
    strategyId: raw.strategy_id ?? "",
    validScenarioCount: raw.valid_scenario_count ?? 0,
    scenarioCount: raw.scenario_count ?? 0,
    minGrossProfit: raw.min_gross_profit ?? null,
    maxGrossProfit: raw.max_gross_profit ?? null,
    grossProfitRange: raw.gross_profit_range ?? null,
    missingScenarioIds: raw.missing_scenario_ids ?? [],
  };
}

/**
 * 把后端切换点结果转成前端结构。
 *
 * @param raw 后端切换点结果
 * @returns 前端切换点结果
 */
function mapSwitchPoint(raw: BackendSwitchPointResult): SimulationSwitchPointOutcome {
  const statuses: SwitchPointStatus[] = [
    "crossing",
    "boundary_tie",
    "always_tied",
    "no_crossing",
    "unavailable",
  ];
  const status = statuses.find((item) => item === raw.status) ?? "unavailable";
  return {
    status,
    scenarioId: raw.scenario_id ?? "",
    strategyAId: raw.strategy_a_id ?? "",
    strategyBId: raw.strategy_b_id ?? "",
    purchaseDate: raw.purchase_date ?? "",
    lowerPrice: raw.lower_price ?? "",
    upperPrice: raw.upper_price ?? "",
    tiePrice: raw.tie_price ?? null,
    adjacentBelowPrice: raw.adjacent_below_price ?? null,
    adjacentAbovePrice: raw.adjacent_above_price ?? null,
    belowStrategyId: raw.below_strategy_id ?? null,
    aboveStrategyId: raw.above_strategy_id ?? null,
    dominantStrategyId: raw.dominant_strategy_id ?? null,
    issues: (raw.issues ?? []).map(mapIssue),
  };
}

/**
 * 把后端价格转成前端价格，并补上业务日期。
 *
 * 业务日期为空时不写这个字段：后端只要求「填了就要与所在位置一致」。
 *
 * @param price 前端价格
 * @param priceType 该位置的价格类型
 * @param businessDate 该位置对应的业务日期
 * @returns 后端价格
 */
function toBackendPrice(
  price: SimulationPrice,
  defaultType: "spot_reference" | "futures_reference",
  businessDate: string,
): BackendPriceInput {
  // 非供应商来源一律按所在位置的参考价类型提交；只有供应商报价保留自身价格类型。
  const priceType = price.source === "provider" && price.priceType ? price.priceType : defaultType;
  const out: BackendPriceInput = {
    amount: price.amount.trim(),
    price_type: priceType,
    usage: price.usage,
    source: price.source,
  };
  if (businessDate) {
    out.business_date = businessDate;
  }
  if (price.source === "provider") {
    assignBackendProviderFields(out, price);
  }
  return out;
}

/**
 * 把供应商价格的来源元数据写入后端价格。
 *
 * @param out 后端价格
 * @param price 前端价格
 */
function assignBackendProviderFields(out: BackendPriceInput, price: SimulationPrice): void {
  if (price.dataSourceId) {
    out.data_source_id = price.dataSourceId;
  }
  if (price.providerQuoteId) {
    out.provider_quote_id = price.providerQuoteId;
  }
  if (price.instrument) {
    out.instrument = price.instrument;
  }
  if (price.region) {
    out.region = price.region;
  }
  if (price.quoteBasis) {
    out.quote_basis = price.quoteBasis;
  }
  if (price.currency) {
    out.currency = price.currency;
  }
  if (price.unit) {
    out.unit = price.unit;
  }
  if (price.observedAt) {
    out.observed_at = price.observedAt;
  }
  if (price.availableAt) {
    out.available_at = price.availableAt;
  }
  if (price.receivedAt) {
    out.received_at = price.receivedAt;
  }
  if (price.revision) {
    out.revision = price.revision;
  }
  if (price.marketStatus) {
    out.market_status = price.marketStatus;
  }
}

/**
 * 把前端初始状态转成后端结构。
 *
 * @param state 前端初始状态
 * @returns 后端初始状态
 */
function toBackendInitialState(state: SimulationInitialState): BackendInitialState {
  const out: BackendInitialState = {
    start_date: state.startDate,
    ...(state.purchaseCutoffAt ? { purchase_cutoff_at: state.purchaseCutoffAt } : {}),
    pricing_start_date: state.pricingStartDate,
    pricing_deadline: state.pricingDeadline,
    delivery_deadline: state.deliveryDeadline,
    sale_tons: toInteger(state.saleTons, "销售数量"),
    contract_basis: state.contractBasis.trim(),
    purchased_tons: toInteger(state.purchasedTons, "已采购数量"),
    spot_start: toBackendPrice(state.spotStart, "spot_reference", state.startDate),
    futures_start: toBackendPrice(state.futuresStart, "futures_reference", state.startDate),
    futures_contract_code: state.futuresContractCode.trim(),
    contract_multiplier: toInteger(state.contractMultiplier, "合约乘数"),
    substitute_pricing_rule: {
      type: state.substitutePricingRule?.type ?? "deadline_close_or_next_trading_day",
      ...(state.substitutePricingRule?.type === "contract_rule" &&
      state.substitutePricingRule.description.trim()
        ? { description: state.substitutePricingRule.description.trim() }
        : {}),
    },
  };
  const unitCost = state.purchasedUnitCost.trim();
  if (unitCost) {
    out.purchased_unit_cost = unitCost;
  }
  return out;
}

/**
 * 把前端情景转成后端结构。
 *
 * 缺价的日期以 null 提交：null 与 0 是两件事，混用会让「缺价」和「价格为零」分不开。
 *
 * @param scenario 前端情景
 * @returns 后端情景
 */
function toBackendScenario(scenario: SimulationScenario): BackendScenario {
  const prices: Record<string, BackendPriceInput | null> = {};
  for (const item of scenario.futureSpotPrices) {
    if (!item.date) {
      continue;
    }
    prices[item.date] = item.price ? toBackendPrice(item.price, "spot_reference", item.date) : null;
  }
  const out: BackendScenario = {
    id: scenario.id,
    name: scenario.name.trim(),
    pricing_method: scenario.pricingMethod ?? "customer_trade",
    pricing_date: scenario.pricingDate,
  };
  if (scenario.futureSpotPrices.length > 0) {
    out.future_spot_prices = prices;
  }
  out.pricing_futures = scenario.pricingFutures
    ? toBackendPrice(scenario.pricingFutures, "futures_reference", scenario.pricingDate)
    : null;
  return out;
}

/**
 * 把前端方案转成后端结构。
 *
 * @param strategy 前端方案
 * @returns 后端方案
 */
function toBackendStrategy(strategy: SimulationStrategy): BackendStrategy {
  const hedgeActions = strategy.hedgeActions ?? [];
  return {
    id: strategy.id,
    name: strategy.name.trim(),
    purchase_batches: strategy.batches
      .filter((batch) => batch.date)
      .map((batch) => ({ date: batch.date, tons: toInteger(batch.tons, "采购批次吨数") })),
    target_hedge_tons:
      hedgeActions.length > 0 ? 0 : toInteger(strategy.targetHedgeTons, "目标套保吨数"),
    ...(hedgeActions.length > 0
      ? {
          hedge_actions: hedgeActions.map((item) => ({
            date: item.date,
            contract_code: item.contractCode.trim(),
            action: item.action,
            direction: item.direction,
            lots: toInteger(item.lots, "套保手数"),
            price: toBackendPrice(item.price, "futures_reference", item.date),
          })),
        }
      : {}),
  };
}

/**
 * 把前端切换点参数转成后端结构。
 *
 * @param request 前端切换点参数
 * @returns 后端切换点参数
 */
function toBackendSwitchPoint(request: SimulationSwitchPointRequest): BackendSwitchPointRequest {
  return {
    scenario_id: request.scenarioId,
    strategy_a_id: request.strategyAId,
    strategy_b_id: request.strategyBId,
    purchase_date: request.purchaseDate,
    lower_price: request.lowerPrice.trim(),
    upper_price: request.upperPrice.trim(),
  };
}

/**
 * 把前端运行输入转成后端请求。
 *
 * @param input 前端运行输入
 * @returns 后端运行请求
 */
function toBackendRunRequest(input: SimulationRunInput): BackendRunRequest {
  const out: BackendRunRequest = {
    schema_version: SIMULATION_SCHEMA_VERSION,
    draft_revision: input.draftRevision,
    case_type: SIMULATION_CASE_TYPE,
    initial_state: toBackendInitialState(input.initialState),
    scenarios: input.scenarios.map(toBackendScenario),
    strategies: input.strategies.map(toBackendStrategy),
  };
  if (input.ruleVersion) {
    out.rule_version = input.ruleVersion;
  }
  if (input.baselineStrategyId) {
    out.baseline_strategy_id = input.baselineStrategyId;
  }
  if (input.switchPoint) {
    out.switch_point = toBackendSwitchPoint(input.switchPoint);
  }
  return out;
}

/**
 * 把工作台输入转换成 Agent 请求携带的后端快照。
 * @param input 完整工作台推演输入
 * @returns 后端快照形状
 */
export function toAgentRunRequest(input: SimulationRunInput): BackendRunRequest {
  return toBackendRunRequest(input);
}

/**
 * 把后端运行请求（快照里的 input）转回前端结构。
 *
 * 快照保存的是规范化后的输入，复算时按原样再提交一次，所以这里只做形状转换。
 *
 * @param raw 后端运行请求
 * @returns 前端运行输入
 */
function mapRunInput(raw: BackendRunRequest): SimulationRunInput {
  const state = raw.initial_state ?? ({} as Partial<BackendInitialState>);
  const switchPoint = raw.switch_point;
  return {
    draftRevision: raw.draft_revision ?? 0,
    initialState: {
      startDate: state.start_date ?? "",
      purchaseCutoffAt: state.purchase_cutoff_at ?? undefined,
      pricingStartDate: state.pricing_start_date ?? "",
      pricingDeadline: state.pricing_deadline ?? "",
      deliveryDeadline: state.delivery_deadline ?? "",
      saleTons: String(state.sale_tons ?? 0),
      contractBasis: state.contract_basis ?? "",
      purchasedTons: String(state.purchased_tons ?? 0),
      purchasedUnitCost: state.purchased_unit_cost ?? "",
      spotStart: state.spot_start
        ? mapPrice(state.spot_start)
        : { amount: "", usage: "reference", source: "manual" },
      futuresStart: state.futures_start
        ? mapPrice(state.futures_start)
        : { amount: "", usage: "reference", source: "manual" },
      futuresContractCode: state.futures_contract_code ?? "",
      contractMultiplier: String(state.contract_multiplier ?? 0),
      substitutePricingRule: {
        type:
          state.substitute_pricing_rule?.type === "contract_rule"
            ? "contract_rule"
            : "deadline_close_or_next_trading_day",
        description: state.substitute_pricing_rule?.description ?? "",
      },
    },
    scenarios: (raw.scenarios ?? []).map(mapScenario),
    strategies: (raw.strategies ?? []).map(mapStrategy),
    baselineStrategyId: raw.baseline_strategy_id ?? null,
    switchPoint: switchPoint
      ? {
          scenarioId: switchPoint.scenario_id ?? "",
          strategyAId: switchPoint.strategy_a_id ?? "",
          strategyBId: switchPoint.strategy_b_id ?? "",
          purchaseDate: switchPoint.purchase_date ?? "",
          lowerPrice: switchPoint.lower_price ?? "",
          upperPrice: switchPoint.upper_price ?? "",
        }
      : null,
    ruleVersion: raw.rule_version ?? undefined,
  };
}

/**
 * 把后端候选生成结果转成前端结构。
 *
 * @param raw 后端候选结果
 * @returns 前端候选结果
 */
function mapCandidateResult(raw: BackendCandidateResult): SimulationCandidateSet {
  const scope = raw.scope ?? ({} as Partial<BackendCandidateScope>);
  return {
    strategies: (raw.strategies ?? []).map(mapStrategy),
    scope: {
      purchaseDates: scope.purchase_dates ?? [],
      splitEarlyDate: scope.split_early_date ?? null,
      splitLateDate: scope.split_late_date ?? null,
      earlyTonsOptions: scope.early_tons_options ?? [],
      hedgeTonsOptions: scope.hedge_tons_options ?? [],
      generatedCount: scope.generated_count ?? 0,
      candidateCount: scope.candidate_count ?? 0,
      duplicateCount: scope.duplicate_count ?? 0,
    },
    aliases: (raw.dedup ?? []).map((alias) => ({
      strategyId: alias.strategy_id ?? "",
      representativeId: alias.representative_id ?? "",
      name: alias.name ?? "",
    })),
  };
}

/**
 * 把后端情景展开结果转成前端结构。
 *
 * @param raw 后端展开结果
 * @returns 前端展开结果
 */
function mapScenarioExpansion(raw: BackendScenarioExpandResult): SimulationScenarioExpansion {
  return {
    scenarios: (raw.scenarios ?? []).map(mapScenario),
    appliedChanges: raw.applied_changes ?? 0,
  };
}

/**
 * 按档位生成候选方案。
 *
 * @param input 初始状态与生成档位
 * @returns 去重后的候选、生成范围与去重关联
 */
export async function generateSimulationCandidates(
  input: SimulationCandidateInput,
): Promise<SimulationCandidateSet> {
  const body: Record<string, unknown> = {
    schema_version: SIMULATION_SCHEMA_VERSION,
    case_type: SIMULATION_CASE_TYPE,
    initial_state: toBackendInitialState(input.initialState),
    purchase_dates: input.tiers.purchaseDates,
    hedge_tons_options: input.tiers.hedgeTonsOptions,
  };
  if (input.tiers.split) {
    body.split = {
      early_date: input.tiers.split.earlyDate,
      late_date: input.tiers.split.lateDate,
      early_tons_options: input.tiers.split.earlyTonsOptions,
    };
  }
  const response = await http.post<Envelope<BackendCandidateResult>>(
    "/simulations/candidates",
    body,
  );
  return mapCandidateResult(response.data.data ?? ({} as BackendCandidateResult));
}

/**
 * 从基准情景按显式增减量展开情景。
 *
 * @param input 初始状态、基准情景与变化列表
 * @returns 展开后的情景与实际应用的变化数量
 */
export async function expandSimulationScenarios(
  input: SimulationExpansionInput,
): Promise<SimulationScenarioExpansion> {
  const body = {
    schema_version: SIMULATION_SCHEMA_VERSION,
    case_type: SIMULATION_CASE_TYPE,
    initial_state: toBackendInitialState(input.initialState),
    base_scenario: toBackendScenario(input.baseScenario),
    variations: input.variations.map((variation) => ({
      name: variation.name.trim(),
      changes: variation.changes.map((change) => ({
        field: change.field,
        date: change.date,
        delta: change.delta.trim(),
      })),
    })),
  };
  const response = await http.post<Envelope<BackendScenarioExpandResult>>(
    "/simulations/scenarios",
    body,
  );
  return mapScenarioExpansion(response.data.data ?? ({} as BackendScenarioExpandResult));
}

/**
 * 提交一次运行并返回排名、对照差、跨情景范围与切换点。
 *
 * @param input 参与比较的情景、方案、对照与切换点参数
 * @returns 运行结果，含实际执行的规则版本与输入快照
 */
export async function runSimulation(input: SimulationRunInput): Promise<SimulationRunOutcome> {
  const response = await http.post<Envelope<BackendRunResult>>(
    "/simulations/runs",
    toBackendRunRequest(input),
  );
  const raw = response.data.data ?? ({} as BackendRunResult);
  const snapshot = raw.snapshot ?? ({} as Partial<BackendRunSnapshot>);
  return {
    runId: raw.run_id ?? "",
    snapshotId: raw.snapshot_id ?? "",
    ruleVersion: snapshot.rule_version ?? "",
    schemaVersion: snapshot.schema_version ?? SIMULATION_SCHEMA_VERSION,
    submitted: mapRunInput(snapshot.input ?? ({} as BackendRunRequest)),
    strategyAliases: snapshot.strategy_aliases ?? {},
    scenarios: (raw.scenario_results ?? []).map(mapScenarioOutcome),
    summaries: (raw.strategy_summaries ?? []).map(mapSummary),
    switchPoint: raw.switch_point_result ? mapSwitchPoint(raw.switch_point_result) : null,
  };
}
