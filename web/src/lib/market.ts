/**
 * 行情接入的纯逻辑：状态文案、供应商价格元数据说明、查询目标生成与采用报价。
 *
 * 这里不碰 React 与请求层；工作台只负责把状态接进来，判定规则集中在此处并有测试覆盖。
 */
import type { MarketPriceType, MarketQuote, MarketQuoteStatus } from "@/api/market";
import type {
  PriceUsage,
  SimulationDraft,
  SimulationPrice,
  SimulationPriceType,
} from "@/api/simulation";

/** 行情接口的供应商错误码，与后端 errcode 对应。 */
export const MARKET_ERROR_TIMEOUT_CODE = 50005;
/** 行情供应商限流错误码。 */
export const MARKET_ERROR_RATE_LIMITED_CODE = 50006;
/** 行情供应商上游不可用错误码。 */
export const MARKET_ERROR_UPSTREAM_CODE = 50007;
/** 行情请求取消或超时错误码。 */
export const MARKET_ERROR_CANCELED_CODE = 50008;

/** 状态标记色调，与组件 StatusChip 的 ChipTone 取值一致。 */
export type MarketStatusTone = "neutral" | "success" | "warning" | "danger";

/** 可用于期货查询的行情价格类型。 */
export type MarketFuturesPriceType = "futures_trade" | "futures_close" | "futures_settlement";

/** 报价状态的中文名。 */
export function marketQuoteStatusLabel(status: MarketQuoteStatus): string {
  if (status === "available") {
    return "可用";
  }
  if (status === "stale") {
    return "已过期";
  }
  if (status === "unmappable") {
    return "无法映射";
  }
  return "缺价";
}

/**
 * 报价状态对应的色调；颜色只是辅助，状态文字才是判据。
 *
 * @param status 报价状态
 * @returns 色调
 */
export function marketQuoteStatusTone(status: MarketQuoteStatus): MarketStatusTone {
  if (status === "available") {
    return "success";
  }
  if (status === "missing") {
    return "danger";
  }
  return "warning";
}

/**
 * 把行情接口错误码转成供应商失败标签；非行情错误返回空字符串。
 *
 * @param code 业务错误码
 * @returns 失败标签
 */
export function marketFailureLabel(code: number): string {
  if (code === MARKET_ERROR_TIMEOUT_CODE) {
    return "供应商超时";
  }
  if (code === MARKET_ERROR_RATE_LIMITED_CODE) {
    return "供应商限流";
  }
  if (code === MARKET_ERROR_UPSTREAM_CODE) {
    return "上游不可用";
  }
  if (code === MARKET_ERROR_CANCELED_CODE) {
    return "请求已取消";
  }
  return "";
}

/**
 * 价格类型的中文名。
 *
 * @param priceType 价格类型
 * @returns 中文名
 */
export function priceTypeLabel(priceType: string): string {
  switch (priceType) {
    case "spot_quote":
      return "现货报价";
    case "futures_trade":
      return "期货成交价";
    case "futures_close":
      return "期货收盘价";
    case "futures_settlement":
      return "期货结算价";
    case "spot_reference":
      return "现货参考价";
    case "futures_reference":
      return "期货参考价";
    default:
      return priceType;
  }
}

/**
 * 描述供应商价格的来源元数据，供结果快照与表单展示。
 *
 * @param price 价格项
 * @returns 说明文本；非供应商价格返回空字符串
 */
export function providerPriceDetail(price: SimulationPrice): string {
  if (price.source !== "provider") {
    return "";
  }
  const parts: string[] = [];
  if (price.dataSourceId) {
    parts.push(`来源 ${price.dataSourceId}`);
  }
  if (price.priceType) {
    parts.push(priceTypeLabel(price.priceType));
  }
  if (price.region) {
    parts.push(`地区 ${price.region}`);
  }
  if (price.quoteBasis) {
    parts.push(`口径 ${price.quoteBasis}`);
  }
  if (price.revision) {
    parts.push(`修订 ${price.revision}`);
  }
  if (price.observedAt) {
    parts.push(`观测 ${price.observedAt}`);
  }
  if (price.availableAt) {
    parts.push(`可得 ${price.availableAt}`);
  }
  if (price.marketStatus) {
    parts.push(`状态 ${price.marketStatus === "stale" ? "已过期" : "可用"}`);
  }
  if (price.receivedAt) {
    parts.push(`接收 ${price.receivedAt}`);
  }
  if (price.currency && price.unit) {
    parts.push(`${price.currency} ${price.unit}`);
  }
  return parts.join(" · ");
}

/** 一个行情查询目标指向的草稿价格位置。 */
export type MarketTargetRef =
  | { kind: "initial_spot_start" }
  | { kind: "initial_futures_start" }
  | { kind: "scenario_pricing_futures"; scenarioId: string }
  | { kind: "scenario_future_spot"; scenarioId: string; date: string };

/** 工作台中的一个行情查询目标。 */
export interface MarketQueryTarget {
  /** 目标唯一键，用于列表渲染。 */
  key: string;
  /** 目标展示名。 */
  label: string;
  /** 传给行情查询接口的查询项。 */
  item: {
    /** 平台商品或合约标识。 */
    instrument: string;
    /** 行情价格类型。 */
    priceType: MarketPriceType;
    /** 现货地区。 */
    region?: string;
    /** 现货报价口径。 */
    quoteBasis?: string;
  };
  /** 采用报价时写回草稿的位置。 */
  target: MarketTargetRef;
  /** 可用报价默认使用的用途：起点参考价或情景假设。 */
  usage: PriceUsage;
}

/** 确认异步报价目标仍与当前草稿中的同一查询项一致。 */
export function isCurrentMarketTarget(
  queried: MarketQueryTarget,
  currentTargets: MarketQueryTarget[],
): boolean {
  const current = currentTargets.find((target) => target.key === queried.key);
  return (
    current !== undefined &&
    current.item.instrument === queried.item.instrument &&
    current.item.priceType === queried.item.priceType &&
    current.item.region === queried.item.region &&
    current.item.quoteBasis === queried.item.quoteBasis
  );
}

/** 生成行情查询目标的选项。 */
export interface MarketQueryOptions {
  /** 本次查询的业务日期。 */
  businessDate: string;
  /** 期货查询使用的价格类型。 */
  futuresPriceType: MarketFuturesPriceType;
  /** 现货查询使用的地区。 */
  spotRegion: string;
  /** 现货查询使用的报价口径。 */
  spotQuoteBasis: string;
}

/**
 * 为当前草稿在指定业务日期生成行情查询目标。
 *
 * 只列出草稿里确实存在的价格位置：起点价、参与比较情景的点价日期货价与各采购日价格。
 * 同一个日期可能有多个目标，每项独立查询、独立采用，便于形成混合来源快照。
 *
 * @param draft 当前草稿
 * @param options 业务日期、期货价格类型与现货地区口径
 * @returns 查询目标列表
 */
export function buildMarketQueryTargets(
  draft: SimulationDraft,
  options: MarketQueryOptions,
): MarketQueryTarget[] {
  const businessDate = options.businessDate.trim();
  if (!businessDate) {
    return [];
  }
  const targets: MarketQueryTarget[] = [];
  const state = draft.initialState;
  const spotItem = () => ({
    instrument: "corn",
    priceType: "spot_quote" as const,
    region: options.spotRegion.trim(),
    quoteBasis: options.spotQuoteBasis.trim(),
  });
  const futuresItem = (instrument: string) => ({
    instrument,
    priceType: options.futuresPriceType,
  });
  const contract = state.futuresContractCode.trim();

  if (state.startDate === businessDate) {
    targets.push({
      key: "initial.spot_start",
      label: "起点采购参考价",
      item: spotItem(),
      target: { kind: "initial_spot_start" },
      usage: "reference",
    });
    if (contract) {
      targets.push({
        key: "initial.futures_start",
        label: `起点期货参考价（${contract}）`,
        item: futuresItem(contract),
        target: { kind: "initial_futures_start" },
        usage: "reference",
      });
    }
  }

  for (const scenario of draft.scenarios) {
    if (!scenario.selected) {
      continue;
    }
    const name = scenario.name || scenario.id;
    if (scenario.pricingDate === businessDate && contract) {
      targets.push({
        key: `scenario.${scenario.id}.pricing_futures`,
        label: `${name} · 点价日期货参考价`,
        item: futuresItem(contract),
        target: { kind: "scenario_pricing_futures", scenarioId: scenario.id },
        usage: "assumption",
      });
    }
    scenario.futureSpotPrices.forEach((spot, index) => {
      if (spot.date !== businessDate) {
        return;
      }
      targets.push({
        key: `scenario.${scenario.id}.future_spot.${index}.${spot.date}`,
        label: `${name} · ${spot.date} 采购参考价`,
        item: spotItem(),
        target: { kind: "scenario_future_spot", scenarioId: scenario.id, date: spot.date },
        usage: "assumption",
      });
    });
  }
  return targets;
}

/**
 * 把行情价格类型转成推演价格类型；不是供应商类型时返回 null。
 *
 * @param priceType 行情价格类型
 * @returns 推演价格类型或 null
 */
function toSimulationPriceType(priceType: string): SimulationPriceType | null {
  if (
    priceType === "spot_quote" ||
    priceType === "futures_trade" ||
    priceType === "futures_close" ||
    priceType === "futures_settlement"
  ) {
    return priceType;
  }
  return null;
}

/**
 * 把标准化报价转成推演价格项。
 *
 * 可用报价按目标位置用途记录（起点参考价或情景假设）；过期旧价经用户选用后明确记为
 * 人工假设之外的「供应商来源假设」，即 usage=assumption，保留原供应商与修订元数据。
 *
 * @param quote 标准化报价
 * @param target 查询目标
 * @param dataSourceId 本次查询的来源标识
 * @returns 推演价格；报价不可用或类型无法识别时为 null
 */
export function quoteToPrice(
  quote: MarketQuote,
  target: MarketQueryTarget,
  dataSourceId: string,
): SimulationPrice | null {
  if (
    quote.instrument !== target.item.instrument ||
    quote.priceType !== target.item.priceType ||
    (target.item.region !== undefined && quote.region !== target.item.region) ||
    (target.item.quoteBasis !== undefined && quote.quoteBasis !== target.item.quoteBasis)
  ) {
    return null;
  }
  if (quote.status !== "available" && quote.status !== "stale") {
    return null;
  }
  if (quote.amount.trim() === "") {
    return null;
  }
  const priceType = toSimulationPriceType(quote.priceType);
  if (priceType === null) {
    return null;
  }
  const usage: PriceUsage = quote.status === "stale" ? "assumption" : target.usage;
  const price: SimulationPrice = {
    amount: quote.amount,
    usage,
    source: "provider",
    priceType,
    marketStatus: quote.status,
  };
  if (dataSourceId) {
    price.dataSourceId = dataSourceId;
  }
  if (quote.providerQuoteId) {
    price.providerQuoteId = quote.providerQuoteId;
  }
  if (quote.instrument) {
    price.instrument = quote.instrument;
  }
  if (quote.region) {
    price.region = quote.region;
  }
  if (quote.quoteBasis) {
    price.quoteBasis = quote.quoteBasis;
  }
  if (quote.currency) {
    price.currency = quote.currency;
  }
  if (quote.unit) {
    price.unit = quote.unit;
  }
  if (quote.observedAt) {
    price.observedAt = quote.observedAt;
  }
  if (quote.availableAt) {
    price.availableAt = quote.availableAt;
  }
  if (quote.receivedAt) {
    price.receivedAt = quote.receivedAt;
  }
  if (quote.revision) {
    price.revision = quote.revision;
  }
  return price;
}

/**
 * 把一项行情报价写入草稿的目标价格位置。
 *
 * 返回新草稿，不修改传入对象；目标已不存在或报价不可用时原样返回草稿。
 *
 * @param draft 当前草稿
 * @param target 查询目标
 * @param quote 标准化报价
 * @param dataSourceId 本次查询的来源标识
 * @returns 更新后的草稿
 */
export function adoptMarketQuote(
  draft: SimulationDraft,
  target: MarketQueryTarget,
  quote: MarketQuote,
  dataSourceId: string,
): SimulationDraft {
  const price = quoteToPrice(quote, target, dataSourceId);
  if (price === null) {
    return draft;
  }
  const ref = target.target;
  if (ref.kind === "initial_spot_start") {
    return { ...draft, initialState: { ...draft.initialState, spotStart: price } };
  }
  if (ref.kind === "initial_futures_start") {
    return { ...draft, initialState: { ...draft.initialState, futuresStart: price } };
  }
  let changed = false;
  const scenarios = draft.scenarios.map((scenario) => {
    if (scenario.id !== ref.scenarioId) {
      return scenario;
    }
    if (ref.kind === "scenario_pricing_futures") {
      changed = true;
      return { ...scenario, pricingFutures: price };
    }
    changed = true;
    return {
      ...scenario,
      futureSpotPrices: scenario.futureSpotPrices.map((item) =>
        item.date === ref.date ? { ...item, price } : item,
      ),
    };
  });
  if (!changed) {
    return draft;
  }
  return { ...draft, scenarios };
}
