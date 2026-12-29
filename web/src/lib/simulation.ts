/**
 * 推演工作台的纯逻辑：金额展示、草稿组装、候选参与判断与运行版本状态。
 *
 * 这里不碰 React 与请求层：页面只负责把状态接进来，判定规则集中在此处并有测试覆盖。
 */
import type {
  BaselineStatus,
  EntryStatus,
  PriceSource,
  PriceUsage,
  SimulationCandidateTiers,
  SimulationDraft,
  SimulationInitialState,
  SimulationIssue,
  SimulationRunInput,
  SimulationRunOutcome,
  SimulationScenario,
  SimulationStrategy,
  SimulationStrategyEntry,
  SimulationSwitchPointOutcome,
  SimulationTierInput,
} from "@/api/simulation";
import { parseIntegerText } from "@/api/simulation";

/** 会话里最多保留几次运行；超出后丢弃最早的记录，避免长时间使用把内存撑大。 */
const MAX_RUN_RECORDS = 20;

/**
 * 把十进制金额格式化成带千分位的文本。
 *
 * 输入无法解析时返回破折号：宁可显示「没有值」，也不显示半截数字。
 *
 * @param value 十进制字符串，例如 "1090000.00"
 * @returns 带千分位的文本，例如 "1,090,000.00"
 */
export function formatAmount(value: string): string {
  const text = value.trim();
  if (!/^[+-]?\d+(\.\d+)?$/.test(text)) {
    return "—";
  }
  const negative = text.startsWith("-");
  const unsigned = text.replace(/^[+-]/, "");
  const [integer = "0", fraction = ""] = unsigned.split(".");
  const grouped = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${negative ? "-" : ""}${grouped}${fraction ? `.${fraction}` : ""}`;
}

/**
 * 把金额格式化成带正负号的文本，用于毛利差这类方向有意义的值。
 *
 * 零不带正负号：零差说成「+0.00」会让人以为还有方向。
 *
 * @param value 十进制字符串
 * @returns 带正负号的文本
 */
export function formatSignedAmount(value: string): string {
  const text = value.trim();
  if (!/^[+-]?\d+(\.\d+)?$/.test(text)) {
    return "—";
  }
  const magnitude = formatAmount(text.replace(/^[+-]/, ""));
  const digits = text.replace(/^[+-]/, "").replace(/[.,]/g, "");
  if (/^0*$/.test(digits)) {
    return magnitude;
  }
  return text.startsWith("-") ? `-${magnitude}` : `+${magnitude}`;
}

/** 按业务口径把金额四舍五入到人民币元后展示。 */
export function formatYuanAmount(value: string): string {
  const text = value.trim();
  if (!/^[+-]?\d+(\.\d+)?$/.test(text)) {
    return "—";
  }
  const negative = text.startsWith("-");
  const unsigned = text.replace(/^[+-]/, "");
  const [integer = "0", fraction = ""] = unsigned.split(".");
  let rounded = BigInt(integer);
  if ((fraction[0] ?? "0") >= "5") {
    rounded += 1n;
  }
  const grouped = rounded.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return negative && rounded !== 0n ? `-${grouped}` : grouped;
}

/** 金额按元展示并保留正负方向；零不显示方向。 */
export function formatSignedYuanAmount(value: string): string {
  const text = value.trim();
  if (!/^[+-]?\d+(\.\d+)?$/.test(text)) {
    return "—";
  }
  const rounded = formatYuanAmount(text);
  if (rounded === "0") {
    return rounded;
  }
  return text.startsWith("-") ? rounded : `+${rounded}`;
}

/**
 * 把整数吨数格式化成带千分位的文本。
 *
 * @param value 整数
 * @returns 带千分位的文本
 */
export function formatInteger(value: number): string {
  return value.toLocaleString("en-US");
}

/**
 * 价格来源的中文名。
 *
 * @param source 价格来源
 * @returns 中文名
 */
export function sourceLabel(source: PriceSource, usage?: PriceUsage): string {
  if (source === "example") {
    return "示例";
  }
  if (source === "provider") {
    return "供应商";
  }
  if (source === "agent") {
    return usage === "assumption" ? "Agent假设" : "Agent建议";
  }
  return "人工输入";
}

/**
 * 价格用途的中文名。
 *
 * @param usage 价格用途
 * @returns 中文名
 */
export function usageLabel(usage: PriceUsage): string {
  return usage === "reference" ? "参考价" : "假设";
}

/**
 * 组合状态的中文名。
 *
 * @param status 组合计算状态
 * @returns 中文名
 */
export function entryStatusLabel(status: EntryStatus): string {
  if (status === "valid") {
    return "可计算";
  }
  return status === "constraint_violation" ? "违反合同约束" : "缺少有效输入";
}

/**
 * 对照状态的中文名。
 *
 * @param status 对照状态
 * @returns 中文名
 */
export function baselineStatusLabel(status: BaselineStatus): string {
  if (status === "comparable") {
    return "可比较";
  }
  return status === "baseline_unavailable" ? "对照不可算" : "未选对照";
}

/**
 * 把一条问题明细写成可读文本：说明在前，字段与日期在后。
 *
 * @param issue 问题明细
 * @returns 可读文本
 */
export function issueText(issue: SimulationIssue): string {
  const location = [issue.field, issue.date].filter(Boolean).join(" · ");
  return location ? `${issue.message}（${location}）` : issue.message;
}

/**
 * 把一个组合的失败原因合并成一行文本。
 *
 * @param entry 组合结果
 * @returns 失败原因；有效项返回空字符串
 */
export function failureText(entry: SimulationStrategyEntry): string {
  if (entry.status === "valid") {
    return "";
  }
  return entry.issues.map(issueText).join("；");
}

/**
 * 说明一个有效项的对照毛利差。
 *
 * @param entry 组合结果
 * @returns 对照差文本；未选对照或对照不可算时说明原因
 */
export function baselineDeltaText(entry: SimulationStrategyEntry): string {
  if (entry.baselineStatus === "comparable" && entry.baselineDelta !== null) {
    return `较对照 ${formatSignedYuanAmount(entry.baselineDelta)} 元`;
  }
  if (entry.baselineStatus === "baseline_unavailable") {
    const reason = entry.baselineIssues.map(issueText).join("；");
    return reason ? `对照不可算：${reason}` : "对照不可算";
  }
  return "未选对照";
}

/**
 * 新建一个空的初始状态，数量与价格为空的文本。
 *
 * @returns 空初始状态
 */
export function createEmptyInitialState(): SimulationInitialState {
  return {
    startDate: "",
    pricingStartDate: "",
    pricingDeadline: "",
    deliveryDeadline: "",
    saleTons: "",
    contractBasis: "",
    purchasedTons: "",
    purchasedUnitCost: "",
    spotStart: { amount: "", usage: "reference", source: "manual" },
    futuresStart: { amount: "", usage: "reference", source: "manual" },
    futuresContractCode: "",
    contractMultiplier: "",
    substitutePricingRule: {
      type: "deadline_close_or_next_trading_day",
      description: "",
    },
  };
}

/**
 * 新建一个空草稿。
 *
 * @returns 空草稿
 */
export function createEmptyDraft(): SimulationDraft {
  return {
    initialState: createEmptyInitialState(),
    scenarios: [],
    strategies: [],
    baselineStrategyId: null,
    switchPoint: null,
  };
}

/** 新案例所需的前端输入状态。 */
export interface FreshSimulationCase {
  /** 空白推演草稿。 */
  draft: SimulationDraft;
  /** 空白候选生成档位。 */
  tierInput: SimulationTierInput;
  /** 新案例从草稿修订 v1 开始。 */
  draftRevision: number;
}

/**
 * 创建下一案例的干净输入状态。
 *
 * @returns 空草稿、空候选档位与初始修订号
 */
export function createFreshSimulationCase(): FreshSimulationCase {
  return {
    draft: createEmptyDraft(),
    tierInput: createEmptyTierInput(),
    draftRevision: 1,
  };
}

/**
 * 新建一个空情景：参与比较，点价日与价格待填。
 *
 * @param id 情景标识，本次运行内唯一
 * @returns 空情景
 */
export function createEmptyScenario(id: string): SimulationScenario {
  return {
    id,
    name: "",
    pricingMethod: "customer_trade",
    pricingDate: "",
    futureSpotPrices: [],
    pricingFutures: null,
    selected: true,
  };
}

/**
 * 新建一个空手工方案：参与比较，批次与套保待填。
 *
 * @param id 方案标识，本次运行内唯一
 * @returns 空手工方案
 */
export function createEmptyStrategy(id: string): SimulationStrategy {
  return {
    id,
    name: "",
    batches: [],
    targetHedgeTons: "0",
    hedgeActions: [],
    selected: true,
  };
}

/**
 * 在已有标识里取一个不重复的标识：base、base-2、base-3……。
 *
 * 情景与方案的标识必须在一次运行内唯一，重复标识会被后端整次拒绝。
 *
 * @param base 基础标识
 * @param existing 已有标识
 * @returns 不重复的标识
 */
export function uniqueId(base: string, existing: Iterable<string>): string {
  const taken = new Set(existing);
  if (!taken.has(base)) {
    return base;
  }
  let index = 2;
  while (taken.has(`${base}-${index}`)) {
    index += 1;
  }
  return `${base}-${index}`;
}

/**
 * 新建一个空的候选生成档位输入。
 *
 * @returns 空档位输入
 */
export function createEmptyTierInput(): SimulationTierInput {
  return {
    purchaseDates: "",
    earlyDate: "",
    lateDate: "",
    earlyTonsOptions: "",
    hedgeTonsOptions: "",
  };
}

/**
 * 把逗号分隔的日期文本拆成日期列表。
 *
 * @param value 原始文本
 * @returns 日期列表，按输入顺序保留重复项（是否合法交给后端判断）
 */
function splitDateList(value: string): string[] {
  return value
    .split(/[,，、\s]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

/**
 * 把逗号分隔的吨数文本拆成整数列表。
 *
 * @param value 原始文本
 * @returns 整数列表；出现非整数项时为 null
 */
function splitIntegerList(value: string): number[] | null {
  const parts = value
    .split(/[,，、\s]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
  const numbers: number[] = [];
  for (const part of parts) {
    const parsed = parseIntegerText(part);
    if (parsed === null) {
      return null;
    }
    numbers.push(parsed);
  }
  return numbers;
}

/** 档位解析结果：要么给出解析后的档位，要么给出可读的原因。 */
export interface TierParseResult {
  /** 解析后的档位；失败时为 null。 */
  tiers: SimulationCandidateTiers | null;
  /** 无法解析的原因；成功时为 null。 */
  error: string | null;
}

/**
 * 解析候选生成档位：日期与吨数列表都要能在前端拆开，否则不发起请求。
 *
 * 只在格式层面拦截：档位是否超出日期范围、是否越界，由后端按初始状态判断。
 *
 * @param raw 档位原始输入
 * @returns 解析结果
 */
export function parseTierInput(raw: SimulationTierInput): TierParseResult {
  const purchaseDates = splitDateList(raw.purchaseDates);
  if (purchaseDates.length === 0) {
    return { tiers: null, error: "可采购日期不能为空" };
  }
  if (purchaseDates.some((date) => !/^\d{4}-\d{2}-\d{2}$/.test(date))) {
    return { tiers: null, error: "可采购日期必须是 YYYY-MM-DD，多个日期用逗号分隔" };
  }
  const hedgeTonsOptions = splitIntegerList(raw.hedgeTonsOptions);
  if (hedgeTonsOptions === null) {
    return { tiers: null, error: "套保吨数档位必须是整数吨，多个档位用逗号分隔" };
  }
  if (hedgeTonsOptions.length === 0) {
    return { tiers: null, error: "套保吨数档位不能为空" };
  }
  const earlyDate = raw.earlyDate.trim();
  const lateDate = raw.lateDate.trim();
  if (!earlyDate && !lateDate) {
    return { tiers: { purchaseDates, split: null, hedgeTonsOptions }, error: null };
  }
  if (!earlyDate || !lateDate) {
    return { tiers: null, error: "分批采购需要同时填写较早和较晚的采购日" };
  }
  const earlyTonsOptions = splitIntegerList(raw.earlyTonsOptions);
  if (earlyTonsOptions === null) {
    return { tiers: null, error: "分批首批吨数档位必须是整数吨" };
  }
  if (earlyTonsOptions.length === 0) {
    return { tiers: null, error: "分批首批吨数档位不能为空" };
  }
  return {
    tiers: {
      purchaseDates,
      split: { earlyDate, lateDate, earlyTonsOptions },
      hedgeTonsOptions,
    },
    error: null,
  };
}

/** 一次运行输入的组装结果：提交内容与因未参与比较而被排除的引用。 */
export interface RunInputAssembly {
  /** 只含参与比较的情景与方案。 */
  input: SimulationRunInput;
  /** 未参与比较而被排除的对照方案标识；没有则为 null。 */
  droppedBaselineId: string | null;
  /** 是否排除了切换点分析（参数不完整或引用未参与比较）。 */
  droppedSwitchPoint: boolean;
}

/**
 * 判断切换点参数是否填写完整。
 *
 * @param request 切换点参数
 * @returns 六项都填了才为 true
 */
export function isSwitchPointComplete(
  request: NonNullable<SimulationDraft["switchPoint"]>,
): boolean {
  return (
    request.scenarioId !== "" &&
    request.strategyAId !== "" &&
    request.strategyBId !== "" &&
    request.purchaseDate !== "" &&
    request.lowerPrice.trim() !== "" &&
    request.upperPrice.trim() !== ""
  );
}

/**
 * 从草稿组装一次运行输入。
 *
 * 只提交参与比较的情景与方案；对照或切换点引用了未参与比较的对象时排除该引用，
 * 并把结果告诉页面，避免用户提交了却在结果里找不到想要的那一项。
 *
 * @param draft 当前草稿
 * @param draftRevision 当前草稿版本
 * @returns 运行输入与排除信息
 */
export function assembleRunInput(draft: SimulationDraft, draftRevision: number): RunInputAssembly {
  const scenarios = draft.scenarios.filter((item) => item.selected);
  const strategies = draft.strategies.filter((item) => item.selected);
  const strategyIds = new Set(strategies.map((item) => item.id));
  const scenarioIds = new Set(scenarios.map((item) => item.id));

  let baselineStrategyId: string | null = null;
  let droppedBaselineId: string | null = null;
  if (draft.baselineStrategyId !== null) {
    if (strategyIds.has(draft.baselineStrategyId)) {
      baselineStrategyId = draft.baselineStrategyId;
    } else {
      droppedBaselineId = draft.baselineStrategyId;
    }
  }

  let switchPoint: SimulationDraft["switchPoint"] = null;
  let droppedSwitchPoint = false;
  if (draft.switchPoint !== null) {
    const request = draft.switchPoint;
    const usable =
      isSwitchPointComplete(request) &&
      scenarioIds.has(request.scenarioId) &&
      strategyIds.has(request.strategyAId) &&
      strategyIds.has(request.strategyBId) &&
      request.strategyAId !== request.strategyBId;
    if (usable) {
      switchPoint = request;
    } else {
      droppedSwitchPoint = true;
    }
  }

  return {
    input: {
      draftRevision,
      initialState: draft.initialState,
      scenarios,
      strategies,
      baselineStrategyId,
      switchPoint,
    },
    droppedBaselineId,
    droppedSwitchPoint,
  };
}

/** 合并生成候选后的方案列表与生成项标识。 */
export interface GeneratedMergeResult {
  /** 手工方案在前、新生成候选在后的完整列表。 */
  strategies: SimulationStrategy[];
  /** 本次生成项的方案标识。 */
  generatedIds: string[];
}

/**
 * 用新生成的候选替换上一次生成的候选，保留手工方案与已有勾选。
 *
 * 档位改一档就整批换掉生成项，避免旧候选留在列表里让人以为还在本次范围内。
 *
 * @param current 当前方案列表
 * @param generatedIds 上一次生成项的方案标识
 * @param candidates 新生成的候选
 * @returns 合并后的列表与新的生成项标识
 */
export function mergeGeneratedStrategies(
  current: SimulationStrategy[],
  generatedIds: string[],
  candidates: SimulationStrategy[],
): GeneratedMergeResult {
  const manual = current.filter((item) => !generatedIds.includes(item.id));
  const previousSelection = new Map(current.map((item) => [item.id, item.selected]));
  const next = candidates.map((item) => ({
    ...item,
    selected: previousSelection.get(item.id) ?? true,
  }));
  return { strategies: [...manual, ...next], generatedIds: next.map((item) => item.id) };
}

/** 一个方案的采购动作：合并同日后按日期排序的批次与实际套保吨数。 */
export interface StrategyAction {
  /** 合并同日后按日期排序的批次。 */
  batches: { date: string; tons: number }[];
  /** 目标套保吨数。 */
  targetHedgeTons: number;
}

/**
 * 把方案的批次合并同日、按日期排序。
 *
 * @param strategy 方案
 * @returns 规范化后的采购动作
 */
export function strategyAction(strategy: SimulationStrategy): StrategyAction {
  const merged = new Map<string, number>();
  for (const batch of strategy.batches) {
    if (!batch.date) {
      continue;
    }
    const tons = parseIntegerText(batch.tons) ?? 0;
    merged.set(batch.date, (merged.get(batch.date) ?? 0) + tons);
  }
  const batches = [...merged.entries()]
    .map(([date, tons]) => ({ date, tons }))
    .sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
  return { batches, targetHedgeTons: parseIntegerText(strategy.targetHedgeTons) ?? 0 };
}

/**
 * 按动作在候选里找出对应方案。
 *
 * 用动作匹配而不是写死后端生成的方案标识：标识由服务端分配，写死会在实现改动时静默失效。
 *
 * @param strategies 方案列表
 * @param action 目标动作
 * @returns 动作一致的方案标识；找不到时为 null
 */
export function findStrategyByAction(
  strategies: SimulationStrategy[],
  action: StrategyAction,
): string | null {
  const wanted = JSON.stringify({
    batches: action.batches.filter((batch) => batch.tons > 0),
    targetHedgeTons: action.targetHedgeTons,
  });
  for (const strategy of strategies) {
    const current = strategyAction(strategy);
    const actual = JSON.stringify({
      batches: current.batches.filter((batch) => batch.tons > 0),
      targetHedgeTons: current.targetHedgeTons,
    });
    if (actual === wanted) {
      return strategy.id;
    }
  }
  return null;
}

/** 某个采购日缺少价格的情况。 */
export interface MissingSpotPrice {
  /** 缺少价格的采购日。 */
  date: string;
  /** 缺少该日价格的情景名称。 */
  scenarioNames: string[];
}

/** 判断文本是否为真实存在的 YYYY-MM-DD 日期。 */
function validSimulationDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return false;
  }
  const parsed = new Date(value + "T00:00:00Z");
  return !Number.isNaN(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value;
}

/**
 * 找出一个方案用到的采购日在哪些情景里缺价。
 *
 * 起点价格由初始状态提供，不算缺价；只检查参与比较的情景。
 *
 * @param strategy 方案
 * @param scenarios 情景列表
 * @param startDate 推演起始日
 * @returns 缺价的采购日与对应情景名
 */
export function missingSpotPrices(
  strategy: SimulationStrategy,
  scenarios: SimulationScenario[],
  startDate: string,
): MissingSpotPrice[] {
  const usedDates = strategyAction(strategy)
    .batches.filter(
      (batch) => batch.tons > 0 && batch.date !== startDate && validSimulationDate(batch.date),
    )
    .map((batch) => batch.date);
  const missing: MissingSpotPrice[] = [];
  for (const date of usedDates) {
    const scenarioNames = scenarios
      .filter((scenario) => scenario.selected)
      .filter((scenario) => {
        const item = scenario.futureSpotPrices.find((price) => price.date === date);
        return !item || !item.price || item.price.amount.trim() === "";
      })
      .map((scenario) => scenario.name || scenario.id);
    if (scenarioNames.length > 0) {
      missing.push({ date, scenarioNames });
    }
  }
  return missing;
}

/**
 * 说明一个方案为什么没有参与比较。
 *
 * @param strategy 方案
 * @param draft 当前草稿
 * @returns 未参与的原因；参与比较时返回 null
 */
export function participationReason(
  strategy: SimulationStrategy,
  draft: SimulationDraft,
): string | null {
  if (!strategy.selected) {
    return "未勾选参与比较";
  }
  const { startDate, deliveryDeadline } = draft.initialState;
  const datedBatches = strategyAction(strategy).batches.filter(
    (batch) => batch.tons > 0 && batch.date !== "",
  );
  const beforeStart =
    startDate === "" ? undefined : datedBatches.find((batch) => batch.date < startDate);
  if (beforeStart) {
    return `采购日 ${beforeStart.date} 早于推演起始日 ${startDate}`;
  }
  const afterDelivery =
    deliveryDeadline === ""
      ? undefined
      : datedBatches.find((batch) => batch.date > deliveryDeadline);
  if (afterDelivery) {
    return `采购日 ${afterDelivery.date} 晚于交付截止日 ${deliveryDeadline}`;
  }

  const missing = missingSpotPrices(strategy, draft.scenarios, startDate);
  if (missing.length > 0) {
    return missing
      .map((item) => `缺少 ${item.date} 采购价（${item.scenarioNames.join("、")}）`)
      .join("；");
  }
  return null;
}

/** 一次运行的提交记录：把结果绑定回提交时的草稿版本。 */
export interface SimulationRunRecord {
  /** 提交顺序号，越大越新。 */
  seq: number;
  /** 提交时的草稿版本。 */
  draftRevision: number;
  /** 提交的输入，用于同版本复算。 */
  input: SimulationRunInput;
  /** 提交状态。 */
  status: "pending" | "ok" | "error";
  /** 失败提示；成功或进行中为 null。 */
  error: string | null;
  /** 运行结果；未完成时为 null。 */
  result: SimulationRunOutcome | null;
}

/**
 * 追加一条进行中的运行记录，并保留最近若干条。
 *
 * @param records 现有记录
 * @param seq 提交顺序号
 * @param input 提交的输入
 * @returns 新的记录列表
 */
export function appendRunRecord(
  records: SimulationRunRecord[],
  seq: number,
  input: SimulationRunInput,
): SimulationRunRecord[] {
  const next = [
    ...records,
    {
      seq,
      draftRevision: input.draftRevision,
      input,
      status: "pending" as const,
      error: null,
      result: null,
    },
  ];
  return next.slice(Math.max(0, next.length - MAX_RUN_RECORDS));
}

/**
 * 把结果写回它自己的那条记录。
 *
 * 只更新 seq 相同的记录：较早请求的响应落在自己的记录上，不会覆盖较新的结果。
 *
 * @param records 现有记录
 * @param seq 提交顺序号
 * @param result 运行结果
 * @returns 新的记录列表
 */
export function applyRunResult(
  records: SimulationRunRecord[],
  seq: number,
  result: SimulationRunOutcome,
): SimulationRunRecord[] {
  return records.map((record) =>
    record.seq === seq ? { ...record, status: "ok" as const, error: null, result } : record,
  );
}

/**
 * 把失败写回它自己的那条记录。
 *
 * @param records 现有记录
 * @param seq 提交顺序号
 * @param message 失败提示
 * @returns 新的记录列表
 */
export function applyRunError(
  records: SimulationRunRecord[],
  seq: number,
  message: string,
): SimulationRunRecord[] {
  return records.map((record) =>
    record.seq === seq ? { ...record, status: "error" as const, error: message } : record,
  );
}

/**
 * 取最新提交的那条记录（含进行中与失败）。
 *
 * @param records 现有记录
 * @returns 最新记录；没有记录时为 null
 */
export function selectLatestRun(records: SimulationRunRecord[]): SimulationRunRecord | null {
  let latest: SimulationRunRecord | null = null;
  for (const record of records) {
    if (latest === null || record.seq > latest.seq) {
      latest = record;
    }
  }
  return latest;
}

/**
 * 取最新一条有结果的记录：返回顺序与提交顺序不同也按提交顺序取最新。
 *
 * @param records 现有记录
 * @returns 最新结果记录；还没有结果时为 null
 */
export function selectResultRun(records: SimulationRunRecord[]): SimulationRunRecord | null {
  let latest: SimulationRunRecord | null = null;
  for (const record of records) {
    if (record.result === null) {
      continue;
    }
    if (latest === null || record.seq > latest.seq) {
      latest = record;
    }
  }
  return latest;
}

/** 结果与当前草稿的关系：没有结果、对应当前草稿，或对应上一版本。 */
export type RunFreshness = "none" | "current" | "stale";

/**
 * 生成结果版本与当前草稿版本的可读对应关系。
 *
 * @param resultRevision 结果对应的草稿版本；没有结果时为 null
 * @param currentDraftRevision 当前草稿版本
 * @returns 面向用户的版本对应文案
 */
export function runRevisionText(
  resultRevision: number | null,
  currentDraftRevision: number,
): string {
  if (resultRevision === null) {
    return `当前草稿 v${currentDraftRevision} · 尚无结果`;
  }
  if (resultRevision === currentDraftRevision) {
    return `当前草稿 v${currentDraftRevision} · 结果来自 v${resultRevision}`;
  }
  return `当前草稿 v${currentDraftRevision} · 结果来自 v${resultRevision} · 结果已过期`;
}

/**
 * 判断展示中的结果是否对应当前草稿。
 *
 * 只有「最新提交且有结果」且「草稿版本与提交时一致」才算当前；其余都算上一版本。
 *
 * @param resultRun 展示中的结果记录
 * @param latestRun 最新提交的记录
 * @param currentDraftRevision 当前草稿版本
 * @returns 结果与草稿的关系
 */
export function describeRunFreshness(
  resultRun: SimulationRunRecord | null,
  latestRun: SimulationRunRecord | null,
  currentDraftRevision: number,
): RunFreshness {
  if (resultRun === null) {
    return "none";
  }
  if (latestRun === null || resultRun.seq !== latestRun.seq) {
    return "stale";
  }
  if (resultRun.draftRevision !== currentDraftRevision) {
    return "stale";
  }
  return "current";
}

/**
 * 生成同版本复算的输入：沿用原快照与规则版本，生成新的运行记录。
 *
 * @param record 有结果的运行记录
 * @returns 复算输入；没有结果时为 null
 */
export function buildReplayInput(record: SimulationRunRecord): SimulationRunInput | null {
  if (record.result === null) {
    return null;
  }
  return { ...record.result.submitted, ruleVersion: record.result.ruleVersion };
}

/** 切换点分析的展示摘要。 */
export interface SwitchPointSummary {
  /** 是否有可用结论。 */
  available: boolean;
  /** 结论主句。 */
  headline: string;
  /** 补充说明：两侧占优方案、相邻可输入价或问题原因。 */
  details: string[];
}

/**
 * 把切换点结果写成可读结论。
 *
 * @param result 切换点结果
 * @param nameOf 按方案标识取名称
 * @returns 展示摘要
 */
export function summarizeSwitchPoint(
  result: SimulationSwitchPointOutcome,
  nameOf: (strategyId: string) => string,
): SwitchPointSummary {
  const range = `${formatAmount(result.lowerPrice)}–${formatAmount(result.upperPrice)} 元/吨`;
  if (result.status === "crossing") {
    if (result.tiePrice !== null) {
      const tie = formatAmount(result.tiePrice);
      const details: string[] = [];
      if (result.belowStrategyId) {
        details.push(`低于 ${tie} 元/吨 时「${nameOf(result.belowStrategyId)}」占优`);
      }
      if (result.aboveStrategyId) {
        details.push(`高于 ${tie} 元/吨 时「${nameOf(result.aboveStrategyId)}」占优`);
      }
      return {
        available: true,
        headline: `采购价 ${tie} 元/吨 时两方案毛利相同`,
        details,
      };
    }
    const below = formatAmount(result.adjacentBelowPrice ?? "");
    const above = formatAmount(result.adjacentAbovePrice ?? "");
    const details: string[] = [];
    if (result.belowStrategyId) {
      details.push(`${below} 元/吨 时「${nameOf(result.belowStrategyId)}」占优`);
    }
    if (result.aboveStrategyId) {
      details.push(`${above} 元/吨 时「${nameOf(result.aboveStrategyId)}」占优`);
    }
    return {
      available: true,
      headline: `临界价落在 ${below} 与 ${above} 元/吨 之间，不能用分表示`,
      details,
    };
  }
  if (result.status === "boundary_tie") {
    const tie = formatAmount(result.tiePrice ?? "");
    const details: string[] = [];
    if (result.belowStrategyId) {
      details.push(`低于 ${tie} 元/吨 时「${nameOf(result.belowStrategyId)}」占优`);
    }
    if (result.aboveStrategyId) {
      details.push(`高于 ${tie} 元/吨 时「${nameOf(result.aboveStrategyId)}」占优`);
    }
    return { available: true, headline: `区间边界 ${tie} 元/吨 处两方案毛利相同`, details };
  }
  if (result.status === "always_tied") {
    return { available: true, headline: `区间 ${range} 内两方案毛利始终相同`, details: [] };
  }
  if (result.status === "no_crossing") {
    const dominant = result.dominantStrategyId ? nameOf(result.dominantStrategyId) : "其中一方";
    return {
      available: true,
      headline: `区间 ${range} 内「${dominant}」始终占优`,
      details: [],
    };
  }
  return {
    available: false,
    headline: "无法分析切换点",
    details: result.issues.map(issueText),
  };
}

/**
 * 把一个情景结果里的组合按方案标识索引。
 *
 * @param outcome 运行结果
 * @param scenarioId 情景标识
 * @returns 组合结果列表；情景不在结果里时为空数组
 */
export function entriesOfScenario(
  outcome: SimulationRunOutcome,
  scenarioId: string,
): SimulationStrategyEntry[] {
  return outcome.scenarios.find((item) => item.scenarioId === scenarioId)?.entries ?? [];
}

/**
 * 判断一个组合是否并列最优。
 *
 * @param outcome 运行结果
 * @param scenarioId 情景标识
 * @param strategyId 方案标识
 * @returns 是否在最优列表中
 */
export function isBestStrategy(
  outcome: SimulationRunOutcome,
  scenarioId: string,
  strategyId: string,
): boolean {
  const scenario = outcome.scenarios.find((item) => item.scenarioId === scenarioId);
  return scenario?.bestStrategyIds.includes(strategyId) ?? false;
}
