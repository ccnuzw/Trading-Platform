/**
 * 行情查询接口的请求函数与前端类型。
 *
 * 页面只使用本文件导出的 camelCase 结构；后端 snake_case 只在这里转换。
 * 接口都需要登录，令牌由请求层统一注入（src/utils/requests.ts）。
 */
import { http, type Envelope } from "@/utils/requests";

/** 行情价格类型：现货报价、期货成交价、收盘价或结算价。 */
export type MarketPriceType =
  | "spot_quote"
  | "futures_trade"
  | "futures_close"
  | "futures_settlement";

/** 标准化报价状态：可用、已过期、缺价或无法映射。 */
export type MarketQuoteStatus = "available" | "stale" | "missing" | "unmappable";

/** 一个已配置的行情来源。 */
export interface MarketSource {
  /** 来源标识，查询与快照通过它引用来源。 */
  id: string;
  /** 来源展示名。 */
  name: string;
  /** 适配器类型，例如 fixture。 */
  adapter: string;
}

/** 一项报价查询目标。 */
export interface MarketQueryItem {
  /** 平台商品或合约标识：现货为商品标识，期货为合约代码。 */
  instrument: string;
  /** 行情价格类型。 */
  priceType: MarketPriceType;
  /** 现货报价地区，现货报价必填。 */
  region?: string;
  /** 现货报价口径，例如含税到厂。 */
  quoteBasis?: string;
}

/** 行情查询请求。 */
export interface MarketQuoteQuery {
  /** 服务端配置的行情来源标识。 */
  dataSourceId: string;
  /** 查询时点，RFC 3339；用于时效判断与历史可得性过滤。 */
  asOf?: string;
  /** 报价业务日期，YYYY-MM-DD；与 asOf 至少提供一个。 */
  businessDate?: string;
  /** 本次要查询的报价项。 */
  items: MarketQueryItem[];
}

/** 一项标准化报价及其状态。 */
export interface MarketQuote {
  /** 对应请求 items 的下标。 */
  queryIndex: number;
  /** 平台商品或合约标识。 */
  instrument: string;
  /** 行情价格类型。 */
  priceType: string;
  /** 现货地区。 */
  region: string;
  /** 现货报价口径。 */
  quoteBasis: string;
  /** 标准化状态。 */
  status: MarketQuoteStatus;
  /** 状态原因码。 */
  statusReason: string;
  /** 面向用户的说明。 */
  message: string;
  /** 标准化后的价格，元/吨；缺价或无法映射时为空字符串。 */
  amount: string;
  /** 标准化币种。 */
  currency: string;
  /** 标准化单位。 */
  unit: string;
  /** 适配器映射到的供应商代码。 */
  providerSymbol: string;
  /** 供应商报价标识。 */
  providerQuoteId: string;
  /** 数据观测时间，RFC 3339。 */
  observedAt: string;
  /** 数据可得时间，RFC 3339。 */
  availableAt: string;
  /** 平台接收时间，RFC 3339。 */
  receivedAt: string;
  /** 供应商修订标识或本次收到的版本。 */
  revision: string;
  /** 是否来自最近一次成功缓存。 */
  fromCache: boolean;
  /** 回退缓存的供应商失败种类。 */
  fallbackReason: string;
}

/** 一次行情查询的结果。 */
export interface MarketQuoteResult {
  /** 本次查询的来源标识。 */
  dataSourceId: string;
  /** 来源展示名。 */
  sourceName: string;
  /** 规范化后的查询时点。 */
  asOf: string;
  /** 请求的业务日期。 */
  businessDate: string;
  /** 本次结果因上游失败回退缓存时的失败种类。 */
  fallbackReason: string;
  /** 按请求 items 顺序返回的报价。 */
  quotes: MarketQuote[];
}

/** 后端行情来源列表。 */
interface BackendSourceList {
  sources?: {
    id?: string;
    name?: string;
    adapter?: string;
  }[];
}

/** 后端报价查询项。 */
interface BackendQueryItem {
  instrument: string;
  price_type: string;
  region?: string;
  quote_basis?: string;
}

/** 后端报价查询请求。 */
interface BackendQueryRequest {
  data_source_id: string;
  as_of?: string;
  business_date?: string;
  items: BackendQueryItem[];
}

/** 后端报价项。 */
interface BackendQuote {
  query_index?: number;
  instrument?: string;
  price_type?: string;
  region?: string;
  quote_basis?: string;
  status?: string;
  status_reason?: string;
  message?: string;
  amount?: string;
  currency?: string;
  unit?: string;
  provider_symbol?: string;
  provider_quote_id?: string;
  observed_at?: string;
  available_at?: string;
  received_at?: string;
  revision?: string;
  from_cache?: boolean;
  fallback_reason?: string;
}

/** 后端报价查询结果。 */
interface BackendQuoteResult {
  data_source_id?: string;
  source_name?: string;
  as_of?: string;
  business_date?: string;
  fallback_reason?: string;
  quotes?: BackendQuote[];
}

/**
 * 把后端报价状态收敛到前端允许的四种状态。
 *
 * 未知状态按缺价处理：宁可显示「缺价」，也不把无法识别的状态当成可用报价。
 *
 * @param status 后端状态文本
 * @returns 前端报价状态
 */
function mapQuoteStatus(status: string | undefined): MarketQuoteStatus {
  if (status === "available" || status === "stale" || status === "unmappable") {
    return status;
  }
  return "missing";
}

/**
 * 把后端报价转成前端结构。
 *
 * @param raw 后端报价
 * @returns 前端报价
 */
function mapQuote(raw: BackendQuote): MarketQuote {
  return {
    queryIndex: raw.query_index ?? 0,
    instrument: raw.instrument ?? "",
    priceType: raw.price_type ?? "",
    region: raw.region ?? "",
    quoteBasis: raw.quote_basis ?? "",
    status: mapQuoteStatus(raw.status),
    statusReason: raw.status_reason ?? "",
    message: raw.message ?? "",
    amount: raw.amount ?? "",
    currency: raw.currency ?? "",
    unit: raw.unit ?? "",
    providerSymbol: raw.provider_symbol ?? "",
    providerQuoteId: raw.provider_quote_id ?? "",
    observedAt: raw.observed_at ?? "",
    availableAt: raw.available_at ?? "",
    receivedAt: raw.received_at ?? "",
    revision: raw.revision ?? "",
    fromCache: raw.from_cache ?? false,
    fallbackReason: raw.fallback_reason ?? "",
  };
}

/**
 * 查询服务端已启用的行情来源。
 *
 * @returns 行情来源列表
 */
export async function listMarketSources(): Promise<MarketSource[]> {
  const response = await http.get<Envelope<BackendSourceList>>("/market/sources");
  const raw = response.data.data ?? {};
  return (raw.sources ?? []).map((item) => ({
    id: item.id ?? "",
    name: item.name ?? "",
    adapter: item.adapter ?? "",
  }));
}

/**
 * 查询标准化行情报价。
 *
 * @param input 来源、时间条件与查询项
 * @returns 标准化报价与各项状态
 */
export async function queryMarketQuotes(input: MarketQuoteQuery): Promise<MarketQuoteResult> {
  const body: BackendQueryRequest = {
    data_source_id: input.dataSourceId,
    items: input.items.map((item) => {
      const out: BackendQueryItem = {
        instrument: item.instrument.trim(),
        price_type: item.priceType,
      };
      if (item.region) {
        out.region = item.region.trim();
      }
      if (item.quoteBasis) {
        out.quote_basis = item.quoteBasis.trim();
      }
      return out;
    }),
  };
  if (input.asOf && input.asOf.trim() !== "") {
    body.as_of = input.asOf.trim();
  }
  if (input.businessDate && input.businessDate.trim() !== "") {
    body.business_date = input.businessDate.trim();
  }
  const response = await http.post<Envelope<BackendQuoteResult>>("/market/quotes", body);
  const raw = response.data.data ?? {};
  return {
    dataSourceId: raw.data_source_id ?? "",
    sourceName: raw.source_name ?? "",
    asOf: raw.as_of ?? "",
    businessDate: raw.business_date ?? "",
    fallbackReason: raw.fallback_reason ?? "",
    quotes: (raw.quotes ?? []).map(mapQuote),
  };
}
