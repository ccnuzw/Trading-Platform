import { afterEach, describe, expect, it } from "bun:test";

import { runSimulation, type SimulationRunInput } from "@/api/simulation";
import { buildReplayInput, type SimulationRunRecord } from "@/lib/simulation";
import { http } from "@/utils/requests";

const originalPost = http.post.bind(http);

afterEach(() => {
  http.post = originalPost;
});

/** 把 post 响应固定成后端信封并记录请求体。 */
function stubPost(payload: unknown, bodies: unknown[] = []): void {
  http.post = (async (_url: string, data?: unknown) => {
    bodies.push(data);
    return { data: { code: 0, msg: "ok", data: payload } };
  }) as typeof http.post;
}

/** 带供应商价格的后端初始状态。 */
const backendState = {
  start_date: "2027-03-01",
  pricing_start_date: "2027-03-01",
  pricing_deadline: "2027-03-30",
  delivery_deadline: "2027-04-30",
  sale_tons: 10000,
  contract_basis: "30",
  purchased_tons: 3000,
  purchased_unit_cost: "2350",
  spot_start: {
    amount: "2380.00",
    business_date: "2027-03-01",
    price_type: "spot_quote",
    usage: "reference",
    source: "provider",
    data_source_id: "local-corn",
    provider_quote_id: "q-1",
    instrument: "corn",
    region: "吉林",
    quote_basis: "含税到厂",
    currency: "CNY",
    unit: "元/吨",
    observed_at: "2027-03-01T14:30:00+08:00",
    available_at: "2027-03-01T14:35:00+08:00",
    received_at: "2027-03-01T16:10:00+08:00",
    revision: "spot-20270301-r1",
    market_status: "available",
  },
  futures_start: {
    amount: "2300",
    business_date: "2027-03-01",
    price_type: "futures_reference",
    usage: "reference",
    source: "example",
  },
  futures_contract_code: "C2705",
  contract_multiplier: 10,
};

/** 带供应商未来采购价的后端情景。 */
const backendScenario = {
  id: "rise",
  name: "上涨",
  pricing_date: "2027-03-30",
  future_spot_prices: {
    "2027-03-30": {
      amount: "2470.00",
      business_date: "2027-03-30",
      price_type: "spot_quote",
      usage: "assumption",
      source: "provider",
      data_source_id: "local-corn",
      provider_quote_id: "q-2",
      instrument: "corn",
      region: "吉林",
      quote_basis: "含税到厂",
      currency: "CNY",
      unit: "元/吨",
      observed_at: "2027-03-30T14:30:00+08:00",
      available_at: "2027-03-30T14:35:00+08:00",
      received_at: "2027-03-30T14:36:00+08:00",
      revision: "spot-20270330-r1",
      market_status: "available",
    },
  },
  pricing_futures: {
    amount: "2450",
    business_date: "2027-03-30",
    price_type: "futures_close",
    usage: "assumption",
    source: "provider",
    data_source_id: "local-corn",
    instrument: "C2705",
    currency: "CNY",
    unit: "元/吨",
    market_status: "available",
  },
};

/** 带供应商价格的运行输入。 */
const providerInput: SimulationRunInput = {
  draftRevision: 4,
  initialState: {
    startDate: "2027-03-01",
    pricingStartDate: "2027-03-01",
    pricingDeadline: "2027-03-30",
    deliveryDeadline: "2027-04-30",
    saleTons: "10000",
    contractBasis: "30",
    purchasedTons: "3000",
    purchasedUnitCost: "2350",
    spotStart: {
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
    },
    futuresStart: { amount: "2300", usage: "reference", source: "example" },
    futuresContractCode: "C2705",
    contractMultiplier: "10",
  },
  scenarios: [
    {
      id: "rise",
      name: "上涨",
      pricingDate: "2027-03-30",
      futureSpotPrices: [
        {
          date: "2027-03-30",
          price: {
            amount: "2470.00",
            usage: "assumption",
            source: "provider",
            priceType: "spot_quote",
            dataSourceId: "local-corn",
            providerQuoteId: "q-2",
            instrument: "corn",
            region: "吉林",
            quoteBasis: "含税到厂",
            currency: "CNY",
            unit: "元/吨",
            observedAt: "2027-03-30T14:30:00+08:00",
            availableAt: "2027-03-30T14:35:00+08:00",
            receivedAt: "2027-03-30T14:36:00+08:00",
            revision: "spot-20270330-r1",
            marketStatus: "available",
          },
        },
      ],
      pricingFutures: {
        amount: "2450",
        usage: "assumption",
        source: "provider",
        priceType: "futures_close",
        dataSourceId: "local-corn",
        instrument: "C2705",
        currency: "CNY",
        unit: "元/吨",
        marketStatus: "available",
      },
      selected: true,
    },
  ],
  strategies: [
    {
      id: "A",
      name: "立即采购",
      batches: [{ date: "2027-03-01", tons: "7000" }],
      targetHedgeTons: "0",
      selected: true,
    },
  ],
  baselineStrategyId: null,
  switchPoint: null,
};

/** 后端运行结果信封：快照保留供应商元数据。 */
function runPayload() {
  return {
    run_id: "run_provider",
    snapshot: {
      schema_version: 1,
      rule_version: "corn_basis_sale_v1",
      input: {
        schema_version: 1,
        draft_revision: 4,
        case_type: "corn_basis_sale",
        rule_version: "corn_basis_sale_v1",
        initial_state: backendState,
        scenarios: [backendScenario],
        strategies: [
          {
            id: "A",
            name: "立即采购",
            purchase_batches: [{ date: "2027-03-01", tons: 7000 }],
            target_hedge_tons: 0,
          },
        ],
      },
    },
    scenario_results: [],
    strategy_summaries: [],
  };
}

describe("runSimulation 供应商价格快照", () => {
  it("提交并回读供应商价格字段，复算原样携带元数据", async () => {
    const bodies: unknown[] = [];
    stubPost(runPayload(), bodies);

    const outcome = await runSimulation(providerInput);

    expect(bodies[0]).toMatchObject({
      initial_state: {
        spot_start: {
          amount: "2380.00",
          price_type: "spot_quote",
          usage: "reference",
          source: "provider",
          data_source_id: "local-corn",
          provider_quote_id: "q-1",
          instrument: "corn",
          region: "吉林",
          quote_basis: "含税到厂",
          currency: "CNY",
          unit: "元/吨",
          observed_at: "2027-03-01T14:30:00+08:00",
          available_at: "2027-03-01T14:35:00+08:00",
          received_at: "2027-03-01T16:10:00+08:00",
          revision: "spot-20270301-r1",
          market_status: "available",
        },
      },
      scenarios: [
        {
          pricing_futures: {
            source: "provider",
            business_date: "2027-03-30",
            market_status: "available",
          },
          future_spot_prices: {
            "2027-03-30": {
              business_date: "2027-03-30",
              price_type: "spot_quote",
              source: "provider",
              revision: "spot-20270330-r1",
            },
          },
        },
      ],
    });
    expect(outcome.submitted.initialState.spotStart).toMatchObject({
      amount: "2380.00",
      source: "provider",
      priceType: "spot_quote",
      dataSourceId: "local-corn",
      revision: "spot-20270301-r1",
      marketStatus: "available",
    });
    expect(outcome.submitted.scenarios[0]?.futureSpotPrices[0]?.price).toMatchObject({
      source: "provider",
      priceType: "spot_quote",
      revision: "spot-20270330-r1",
      marketStatus: "available",
    });
    expect(outcome.submitted.scenarios[0]?.pricingFutures).toMatchObject({
      source: "provider",
      marketStatus: "available",
    });

    const record: SimulationRunRecord = {
      seq: 1,
      draftRevision: 4,
      input: providerInput,
      status: "ok",
      error: null,
      result: outcome,
    };
    const replayInput = buildReplayInput(record);
    expect(replayInput).not.toBeNull();
    await runSimulation(replayInput!);
    expect(bodies[1]).toMatchObject({
      rule_version: "corn_basis_sale_v1",
      initial_state: {
        spot_start: {
          data_source_id: "local-corn",
          revision: "spot-20270301-r1",
          market_status: "available",
        },
      },
      scenarios: [
        {
          pricing_futures: {
            source: "provider",
            business_date: "2027-03-30",
            market_status: "available",
          },
          future_spot_prices: {
            "2027-03-30": {
              business_date: "2027-03-30",
              revision: "spot-20270330-r1",
              market_status: "available",
            },
          },
        },
      ],
    });
  });

  it("人工价格按位置参考价类型提交且不携带供应商元数据", async () => {
    const bodies: unknown[] = [];
    stubPost(runPayload(), bodies);
    const manualInput: SimulationRunInput = {
      ...providerInput,
      initialState: {
        ...providerInput.initialState,
        spotStart: {
          amount: "2380",
          usage: "reference",
          source: "manual",
          priceType: "spot_quote",
          dataSourceId: "local-corn",
          revision: "spot-20270301-r1",
          marketStatus: "stale",
        },
      },
    };
    await runSimulation(manualInput);
    const body = bodies[0] as { initial_state: { spot_start: Record<string, unknown> } };
    expect(body.initial_state.spot_start).toEqual({
      amount: "2380",
      business_date: "2027-03-01",
      price_type: "spot_reference",
      usage: "reference",
      source: "manual",
    });
  });

  it("过期报价的 stale 状态与假设用途随快照回读并复算保留", async () => {
    const bodies: unknown[] = [];
    const staleInput: SimulationRunInput = {
      ...providerInput,
      initialState: {
        ...providerInput.initialState,
        spotStart: {
          ...providerInput.initialState.spotStart,
          usage: "assumption",
          marketStatus: "stale",
        },
      },
      scenarios: [
        {
          ...providerInput.scenarios[0]!,
          futureSpotPrices: [
            {
              date: "2027-03-30",
              price: {
                ...providerInput.scenarios[0]!.futureSpotPrices[0]!.price!,
                usage: "assumption",
                marketStatus: "stale",
              },
            },
          ],
          pricingFutures: {
            amount: "2450",
            usage: "assumption",
            source: "provider",
            priceType: "futures_close",
            dataSourceId: "local-corn",
            instrument: "C2705",
            currency: "CNY",
            unit: "元/吨",
            marketStatus: "stale",
          },
        },
      ],
    };
    const payload = runPayload();
    payload.snapshot.input.initial_state.spot_start = {
      ...payload.snapshot.input.initial_state.spot_start,
      usage: "assumption",
      market_status: "stale",
    };
    payload.snapshot.input.scenarios[0]!.future_spot_prices["2027-03-30"] = {
      ...payload.snapshot.input.scenarios[0]!.future_spot_prices["2027-03-30"],
      usage: "assumption",
      market_status: "stale",
    };
    payload.snapshot.input.scenarios[0]!.pricing_futures = {
      amount: "2450",
      business_date: "2027-03-30",
      price_type: "futures_close",
      usage: "assumption",
      source: "provider",
      data_source_id: "local-corn",
      instrument: "C2705",
      currency: "CNY",
      unit: "元/吨",
      market_status: "stale",
    };
    stubPost(payload, bodies);

    const outcome = await runSimulation(staleInput);
    expect(bodies[0]).toMatchObject({
      initial_state: {
        spot_start: { source: "provider", usage: "assumption", market_status: "stale" },
      },
      scenarios: [
        {
          pricing_futures: {
            source: "provider",
            business_date: "2027-03-30",
            usage: "assumption",
            market_status: "stale",
          },
          future_spot_prices: {
            "2027-03-30": {
              source: "provider",
              business_date: "2027-03-30",
              usage: "assumption",
              market_status: "stale",
            },
          },
        },
      ],
    });
    expect(outcome.submitted.initialState.spotStart).toMatchObject({
      usage: "assumption",
      marketStatus: "stale",
    });
    expect(outcome.submitted.scenarios[0]?.pricingFutures).toMatchObject({
      source: "provider",
      usage: "assumption",
      marketStatus: "stale",
    });
    expect(outcome.submitted.scenarios[0]?.futureSpotPrices[0]?.price).toMatchObject({
      source: "provider",
      usage: "assumption",
      marketStatus: "stale",
    });

    const record: SimulationRunRecord = {
      seq: 1,
      draftRevision: 4,
      input: staleInput,
      status: "ok",
      error: null,
      result: outcome,
    };
    const replayInput = buildReplayInput(record);
    expect(replayInput).not.toBeNull();
    await runSimulation(replayInput!);
    expect(bodies[1]).toMatchObject({
      initial_state: { spot_start: { market_status: "stale", usage: "assumption" } },
      scenarios: [
        {
          pricing_futures: {
            source: "provider",
            business_date: "2027-03-30",
            usage: "assumption",
            market_status: "stale",
          },
          future_spot_prices: {
            "2027-03-30": {
              source: "provider",
              business_date: "2027-03-30",
              usage: "assumption",
              market_status: "stale",
            },
          },
        },
      ],
    });
  });
});
