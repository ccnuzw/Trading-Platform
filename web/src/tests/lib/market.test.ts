import { describe, expect, it } from "bun:test";

import type { MarketQuote } from "@/api/market";
import type { SimulationDraft } from "@/api/simulation";
import {
  MARKET_ERROR_RATE_LIMITED_CODE,
  MARKET_ERROR_TIMEOUT_CODE,
  MARKET_ERROR_UPSTREAM_CODE,
  adoptMarketQuote,
  buildMarketQueryTargets,
  isCurrentMarketTarget,
  marketFailureLabel,
  marketQuoteStatusLabel,
  marketQuoteStatusTone,
  priceTypeLabel,
  providerPriceDetail,
  quoteToPrice,
} from "@/lib/market";
import { sourceLabel } from "@/lib/simulation";
import { cornSampleDraft } from "@/lib/simulation-sample";

/** 一项可用报价。 */
function availableQuote(overrides: Partial<MarketQuote> = {}): MarketQuote {
  return {
    queryIndex: 0,
    instrument: "corn",
    priceType: "spot_quote",
    region: "吉林",
    quoteBasis: "含税到厂",
    status: "available",
    statusReason: "",
    message: "",
    amount: "2380.00",
    currency: "CNY",
    unit: "元/吨",
    providerSymbol: "CORN-JL-DELIVERED",
    providerQuoteId: "q-1",
    observedAt: "2027-03-01T14:30:00+08:00",
    availableAt: "2027-03-01T14:35:00+08:00",
    receivedAt: "2027-03-01T16:10:00+08:00",
    revision: "spot-20270301-r1",
    fromCache: false,
    fallbackReason: "",
    ...overrides,
  };
}

/** 样例草稿，去掉第二个情景的参与勾选以覆盖过滤。 */
function sampleDraft(): SimulationDraft {
  return cornSampleDraft();
}

describe("行情文案与状态", () => {
  it("报价状态与色调一一对应", () => {
    expect(marketQuoteStatusLabel("available")).toBe("可用");
    expect(marketQuoteStatusLabel("stale")).toBe("已过期");
    expect(marketQuoteStatusLabel("missing")).toBe("缺价");
    expect(marketQuoteStatusLabel("unmappable")).toBe("无法映射");
    expect(marketQuoteStatusTone("available")).toBe("success");
    expect(marketQuoteStatusTone("stale")).toBe("warning");
    expect(marketQuoteStatusTone("missing")).toBe("danger");
    expect(marketQuoteStatusTone("unmappable")).toBe("warning");
  });

  it("行情错误码映射为供应商失败标签", () => {
    expect(marketFailureLabel(MARKET_ERROR_TIMEOUT_CODE)).toBe("供应商超时");
    expect(marketFailureLabel(MARKET_ERROR_RATE_LIMITED_CODE)).toBe("供应商限流");
    expect(marketFailureLabel(MARKET_ERROR_UPSTREAM_CODE)).toBe("上游不可用");
    expect(marketFailureLabel(10001)).toBe("");
  });

  it("价格类型与来源标签", () => {
    expect(priceTypeLabel("spot_quote")).toBe("现货报价");
    expect(priceTypeLabel("futures_close")).toBe("期货收盘价");
    expect(priceTypeLabel("futures_settlement")).toBe("期货结算价");
    expect(priceTypeLabel("futures_reference")).toBe("期货参考价");
    expect(sourceLabel("provider")).toBe("供应商");
    expect(sourceLabel("manual")).toBe("人工输入");
  });

  it("供应商价格元数据说明包含来源、修订与时间", () => {
    const detail = providerPriceDetail({
      amount: "2380.00",
      usage: "reference",
      source: "provider",
      priceType: "spot_quote",
      dataSourceId: "local-corn",
      region: "吉林",
      quoteBasis: "含税到厂",
      revision: "r1",
      observedAt: "2027-03-01T14:30:00+08:00",
      receivedAt: "2027-03-01T16:10:00+08:00",
      currency: "CNY",
      unit: "元/吨",
      marketStatus: "available",
    });
    expect(detail).toContain("来源 local-corn");
    expect(detail).toContain("修订 r1");
    expect(detail).toContain("观测 2027-03-01T14:30:00+08:00");
    expect(detail).toContain("状态 可用");
    expect(detail).toContain("CNY 元/吨");
    expect(providerPriceDetail({ amount: "1", usage: "reference", source: "manual" })).toBe("");
  });
});

describe("buildMarketQueryTargets", () => {
  it("起点日期生成起点采购价与起点期货价两个目标", () => {
    const targets = buildMarketQueryTargets(sampleDraft(), {
      businessDate: "2027-03-01",
      futuresPriceType: "futures_close",
      spotRegion: "吉林",
      spotQuoteBasis: "含税到厂",
    });
    expect(targets.map((item) => item.key)).toEqual([
      "initial.spot_start",
      "initial.futures_start",
    ]);
    expect(targets[0]?.item).toEqual({
      instrument: "corn",
      priceType: "spot_quote",
      region: "吉林",
      quoteBasis: "含税到厂",
    });
    expect(targets[0]?.usage).toBe("reference");
    expect(targets[1]?.item).toEqual({ instrument: "C2705", priceType: "futures_close" });
    expect(targets[1]?.usage).toBe("reference");
  });

  it("点价日生成各参与情景的点价期货价与采购价目标", () => {
    const draft = sampleDraft();
    const targets = buildMarketQueryTargets(draft, {
      businessDate: "2027-03-30",
      futuresPriceType: "futures_settlement",
      spotRegion: "吉林",
      spotQuoteBasis: "含税到厂",
    });
    expect(targets).toHaveLength(4);
    expect(targets.map((item) => item.key)).toEqual([
      "scenario.example-rise.pricing_futures",
      "scenario.example-rise.future_spot.0.2027-03-30",
      "scenario.example-fall.pricing_futures",
      "scenario.example-fall.future_spot.0.2027-03-30",
    ]);
    expect(targets[0]?.item.priceType).toBe("futures_settlement");
    expect(targets[0]?.usage).toBe("assumption");
    expect(targets[1]?.target).toEqual({
      kind: "scenario_future_spot",
      scenarioId: "example-rise",
      date: "2027-03-30",
    });
  });

  it("跳过未参与比较的情景，空日期不生成目标", () => {
    const draft = sampleDraft();
    const scenarios = draft.scenarios.map((item, index) =>
      index === 0 ? { ...item, selected: false } : item,
    );
    const targets = buildMarketQueryTargets(
      { ...draft, scenarios },
      {
        businessDate: "2027-03-30",
        futuresPriceType: "futures_close",
        spotRegion: "吉林",
        spotQuoteBasis: "含税到厂",
      },
    );
    expect(targets.every((item) => item.key.includes("example-fall"))).toBe(true);
    expect(
      buildMarketQueryTargets(draft, {
        businessDate: " ",
        futuresPriceType: "futures_close",
        spotRegion: "吉林",
        spotQuoteBasis: "含税到厂",
      }),
    ).toEqual([]);
  });
});

describe("isCurrentMarketTarget", () => {
  it("拒绝将旧合约报价采用到已经修改过的草稿目标", () => {
    const draft = sampleDraft();
    const queried = buildMarketQueryTargets(draft, {
      businessDate: "2027-03-01",
      futuresPriceType: "futures_close",
      spotRegion: "吉林",
      spotQuoteBasis: "含税到厂",
    })[1]!;
    const current = buildMarketQueryTargets(
      { ...draft, initialState: { ...draft.initialState, futuresContractCode: "C2709" } },
      {
        businessDate: "2027-03-01",
        futuresPriceType: "futures_close",
        spotRegion: "吉林",
        spotQuoteBasis: "含税到厂",
      },
    );

    expect(isCurrentMarketTarget(queried, current)).toBe(false);
  });
});

describe("quoteToPrice 与 adoptMarketQuote", () => {
  const initialTarget = buildMarketQueryTargets(sampleDraft(), {
    businessDate: "2027-03-01",
    futuresPriceType: "futures_close",
    spotRegion: "吉林",
    spotQuoteBasis: "含税到厂",
  })[0]!;

  it("可用报价保留供应商来源、类型与元数据", () => {
    const price = quoteToPrice(availableQuote(), initialTarget, "local-corn");
    expect(price).toEqual({
      amount: "2380.00",
      usage: "reference",
      source: "provider",
      priceType: "spot_quote",
      dataSourceId: "local-corn",
      providerQuoteId: "q-1",
      instrument: "corn",
      region: "吉林",
      quoteBasis: "含税到厂",
      currency: "CNY",
      unit: "元/吨",
      observedAt: "2027-03-01T14:30:00+08:00",
      availableAt: "2027-03-01T14:35:00+08:00",
      receivedAt: "2027-03-01T16:10:00+08:00",
      revision: "spot-20270301-r1",
      marketStatus: "available",
    });
  });

  it("过期旧价明确按假设记录，缺价与无法映射不能采用", () => {
    const stale = quoteToPrice(availableQuote({ status: "stale" }), initialTarget, "local-corn");
    expect(stale?.usage).toBe("assumption");
    expect(stale?.source).toBe("provider");
    expect(stale?.marketStatus).toBe("stale");
    expect(providerPriceDetail(stale!)).toContain("状态 已过期");
    expect(
      quoteToPrice(availableQuote({ status: "missing", amount: "" }), initialTarget, "s"),
    ).toBeNull();
    expect(quoteToPrice(availableQuote({ status: "unmappable" }), initialTarget, "s")).toBeNull();
    expect(quoteToPrice(availableQuote({ priceType: "bad" }), initialTarget, "s")).toBeNull();
  });

  it("报价的商品、类型和现货口径不匹配查询目标时不能写入草稿", () => {
    expect(
      quoteToPrice(availableQuote({ instrument: "other-corn" }), initialTarget, "local-corn"),
    ).toBeNull();
    expect(
      quoteToPrice(availableQuote({ priceType: "futures_close" }), initialTarget, "local-corn"),
    ).toBeNull();
    expect(
      quoteToPrice(availableQuote({ region: "黑龙江" }), initialTarget, "local-corn"),
    ).toBeNull();
  });

  it("采用报价写回目标位置且不修改原草稿", () => {
    const draft = sampleDraft();
    const next = adoptMarketQuote(draft, initialTarget, availableQuote(), "local-corn");
    expect(next).not.toBe(draft);
    expect(draft.initialState.spotStart.source).toBe("example");
    expect(next.initialState.spotStart).toMatchObject({
      amount: "2380.00",
      source: "provider",
      dataSourceId: "local-corn",
      revision: "spot-20270301-r1",
    });

    const targets = buildMarketQueryTargets(draft, {
      businessDate: "2027-03-30",
      futuresPriceType: "futures_close",
      spotRegion: "吉林",
      spotQuoteBasis: "含税到厂",
    });
    const futuresTarget = targets[0]!;
    const withFutures = adoptMarketQuote(
      draft,
      futuresTarget,
      availableQuote({
        instrument: "C2705",
        priceType: "futures_close",
        region: "",
        quoteBasis: "",
        amount: "2450.00",
        revision: "close-20270330-r1",
      }),
      "local-corn",
    );
    expect(withFutures.scenarios[0]?.pricingFutures).toMatchObject({
      amount: "2450.00",
      usage: "assumption",
      priceType: "futures_close",
      revision: "close-20270330-r1",
    });
    expect(withFutures.scenarios[1]?.pricingFutures?.source).toBe("example");
  });

  it("目标不存在时原样返回草稿", () => {
    const draft = sampleDraft();
    const missingTarget = {
      key: "missing",
      label: "不存在的目标",
      item: { instrument: "corn", priceType: "spot_quote" as const },
      target: { kind: "scenario_pricing_futures" as const, scenarioId: "missing" },
      usage: "assumption" as const,
    };
    expect(adoptMarketQuote(draft, missingTarget, availableQuote(), "local-corn")).toBe(draft);
  });
});
