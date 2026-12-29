import { afterEach, describe, expect, it } from "bun:test";

import {
  expandSimulationScenarios,
  generateSimulationCandidates,
  parseIntegerText,
  runSimulation,
  toAgentRunRequest,
  type SimulationRunInput,
} from "@/api/simulation";
import { http } from "@/utils/requests";

const originalPost = http.post.bind(http);

afterEach(() => {
  http.post = originalPost;
});

/** 把一次 post 的响应固定成后端信封。 */
function stubPost(payload: unknown, body: unknown[] = []): void {
  http.post = (async (_url: string, data?: unknown) => {
    body.push(data);
    return { data: { code: 0, msg: "ok", data: payload } };
  }) as typeof http.post;
}

/** 玉米样例的初始状态（后端形状）。 */
const backendInitialState = {
  start_date: "2027-03-01",
  pricing_start_date: "2027-03-01",
  pricing_deadline: "2027-03-30",
  delivery_deadline: "2027-04-30",
  sale_tons: 10000,
  contract_basis: "30",
  purchased_tons: 3000,
  purchased_unit_cost: "2350",
  spot_start: {
    amount: "2380",
    business_date: "2027-03-01",
    price_type: "spot_reference",
    usage: "reference",
    source: "example",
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

/** 上涨情景（后端形状）。 */
const backendRiseScenario = {
  id: "rise",
  name: "上涨",
  pricing_date: "2027-03-30",
  future_spot_prices: {
    "2027-03-30": {
      amount: "2470",
      business_date: "2027-03-30",
      price_type: "spot_reference",
      usage: "assumption",
      source: "example",
    },
  },
  pricing_futures: {
    amount: "2450",
    business_date: "2027-03-30",
    price_type: "futures_reference",
    usage: "assumption",
    source: "example",
  },
};

/** 方案 A（后端形状）：起点采购 7,000 吨、不套保。 */
const backendStrategyA = {
  id: "A",
  name: "立即采购",
  purchase_batches: [{ date: "2027-03-01", tons: 7000 }],
  target_hedge_tons: 0,
};

/** 方案 B（后端形状）：起点与点价日各 3,500 吨、目标套保 3,500 吨。 */
const backendStrategyB = {
  id: "B",
  name: "分批采购",
  purchase_batches: [
    { date: "2027-03-01", tons: 3500 },
    { date: "2027-03-30", tons: 3500 },
  ],
  target_hedge_tons: 3500,
};

describe("parseIntegerText", () => {
  it("只接受整数文本", () => {
    expect(parseIntegerText("10000")).toBe(10000);
    expect(parseIntegerText(" -30 ")).toBe(-30);
    expect(parseIntegerText("")).toBeNull();
    expect(parseIntegerText("12.5")).toBeNull();
    expect(parseIntegerText("一万")).toBeNull();
  });
});

describe("generateSimulationCandidates", () => {
  it("按档位组装请求并映射去重结果", async () => {
    const bodies: unknown[] = [];
    stubPost(
      {
        strategies: [backendStrategyA, backendStrategyB],
        scope: {
          purchase_dates: ["2027-03-01", "2027-03-30"],
          split_early_date: "2027-03-01",
          split_late_date: "2027-03-30",
          early_tons_options: [3500],
          hedge_tons_options: [0, 3500],
          generated_count: 6,
          candidate_count: 6,
          duplicate_count: 0,
        },
        dedup: [{ strategy_id: "dup-1", representative_id: "A", name: "重复的立即采购" }],
      },
      bodies,
    );

    const result = await generateSimulationCandidates({
      initialState: {
        startDate: "2027-03-01",
        pricingStartDate: "2027-03-01",
        pricingDeadline: "2027-03-30",
        deliveryDeadline: "2027-04-30",
        saleTons: "10000",
        contractBasis: "30",
        purchasedTons: "3000",
        purchasedUnitCost: "2350",
        spotStart: { amount: "2380", usage: "reference", source: "example" },
        futuresStart: { amount: "2300", usage: "reference", source: "example" },
        futuresContractCode: "C2705",
        contractMultiplier: "10",
      },
      tiers: {
        purchaseDates: ["2027-03-01", "2027-03-30"],
        split: { earlyDate: "2027-03-01", lateDate: "2027-03-30", earlyTonsOptions: [3500] },
        hedgeTonsOptions: [0, 3500],
      },
    });

    expect(bodies[0]).toMatchObject({
      schema_version: 1,
      case_type: "corn_basis_sale",
      purchase_dates: ["2027-03-01", "2027-03-30"],
      hedge_tons_options: [0, 3500],
      split: {
        early_date: "2027-03-01",
        late_date: "2027-03-30",
        early_tons_options: [3500],
      },
    });
    expect(result.scope.generatedCount).toBe(6);
    expect(result.scope.duplicateCount).toBe(0);
    expect(result.strategies.map((item) => item.id)).toEqual(["A", "B"]);
    expect(result.strategies[1]?.batches).toEqual([
      { date: "2027-03-01", tons: "3500" },
      { date: "2027-03-30", tons: "3500" },
    ]);
    expect(result.aliases).toEqual([
      { strategyId: "dup-1", representativeId: "A", name: "重复的立即采购" },
    ]);
  });
});

describe("expandSimulationScenarios", () => {
  it("把缺价日期按 null 提交，并映射展开后的情景", async () => {
    const bodies: unknown[] = [];
    stubPost(
      {
        scenarios: [
          {
            id: "base-v1",
            name: "上涨",
            pricing_date: "2027-03-30",
            future_spot_prices: { "2027-03-30": null },
            pricing_futures: {
              amount: "2450",
              business_date: "2027-03-30",
              price_type: "futures_reference",
              usage: "assumption",
              source: "manual",
            },
          },
        ],
        applied_changes: 1,
      },
      bodies,
    );

    const result = await expandSimulationScenarios({
      initialState: {
        startDate: "2027-03-01",
        pricingStartDate: "2027-03-01",
        pricingDeadline: "2027-03-30",
        deliveryDeadline: "2027-04-30",
        saleTons: "10000",
        contractBasis: "30",
        purchasedTons: "3000",
        purchasedUnitCost: "2350",
        spotStart: { amount: "2380", usage: "reference", source: "example" },
        futuresStart: { amount: "2300", usage: "reference", source: "example" },
        futuresContractCode: "C2705",
        contractMultiplier: "10",
      },
      baseScenario: {
        id: "base",
        name: "基准",
        pricingDate: "2027-03-30",
        futureSpotPrices: [{ date: "2027-03-30", price: null }],
        pricingFutures: { amount: "2400", usage: "assumption", source: "example" },
        selected: true,
      },
      variations: [
        {
          name: "上涨",
          changes: [{ field: "pricing_futures", date: "2027-03-30", delta: "50" }],
        },
      ],
    });

    expect(bodies[0]).toMatchObject({
      base_scenario: {
        id: "base",
        pricing_date: "2027-03-30",
        future_spot_prices: { "2027-03-30": null },
      },
      variations: [{ name: "上涨", changes: [{ field: "pricing_futures", delta: "50" }] }],
    });
    expect(result.appliedChanges).toBe(1);
    expect(result.scenarios[0]?.futureSpotPrices).toEqual([{ date: "2027-03-30", price: null }]);
    expect(result.scenarios[0]?.pricingFutures?.source).toBe("manual");
    expect(result.scenarios[0]?.selected).toBe(true);
  });
});

describe("runSimulation", () => {
  const input: SimulationRunInput = {
    draftRevision: 3,
    initialState: {
      startDate: "2027-03-01",
      pricingStartDate: "2027-03-01",
      pricingDeadline: "2027-03-30",
      deliveryDeadline: "2027-04-30",
      saleTons: "10000",
      contractBasis: "30",
      purchasedTons: "3000",
      purchasedUnitCost: "2350",
      spotStart: { amount: "2380", usage: "reference", source: "example" },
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
            price: { amount: "2470", usage: "assumption", source: "example" },
          },
        ],
        pricingFutures: { amount: "2450", usage: "assumption", source: "example" },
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
      {
        id: "B",
        name: "分批采购",
        batches: [
          { date: "2027-03-01", tons: "3500" },
          { date: "2027-03-30", tons: "3500" },
        ],
        targetHedgeTons: "3500",
        selected: true,
      },
    ],
    baselineStrategyId: "A",
    switchPoint: {
      scenarioId: "rise",
      strategyAId: "A",
      strategyBId: "B",
      purchaseDate: "2027-03-30",
      lowerPrice: "2100",
      upperPrice: "2500",
    },
  };

  it("组装运行请求并映射排名、对照差与切换点", async () => {
    const bodies: unknown[] = [];
    stubPost(
      {
        run_id: "run_0123456789abcdef",
        snapshot_id: "snapshot_0123456789abcdef",
        snapshot: {
          schema_version: 1,
          rule_version: "corn_basis_sale_v1",
          input: {
            schema_version: 1,
            draft_revision: 3,
            case_type: "corn_basis_sale",
            rule_version: "corn_basis_sale_v1",
            initial_state: backendInitialState,
            scenarios: [backendRiseScenario],
            strategies: [backendStrategyA, backendStrategyB],
            baseline_strategy_id: "A",
            switch_point: {
              scenario_id: "rise",
              strategy_a_id: "A",
              strategy_b_id: "B",
              purchase_date: "2027-03-30",
              lower_price: "2100",
              upper_price: "2500",
            },
          },
          strategy_aliases: { B2: "B" },
        },
        scenario_results: [
          {
            scenario_id: "rise",
            best_strategy_ids: ["A"],
            entries: [
              {
                strategy_id: "A",
                status: "valid",
                rank: 1,
                baseline_status: "comparable",
                baseline_delta: "0.00",
                breakdown: {
                  sale_unit_price: "2480.00",
                  sale_revenue: "24800000.00",
                  purchased_cost: "7050000.00",
                  planned_purchase_cost: "16660000.00",
                  total_purchase_cost: "23710000.00",
                  hedge_pnl: "0.00",
                  gross_profit: "1090000.00",
                  hedge_lots: 0,
                  uncovered_tons: 10000,
                  planned_purchases: [
                    { date: "2027-03-01", tons: 7000, price: "2380.00", cost: "16660000.00" },
                  ],
                  hedge: {
                    contract_code: "C2705",
                    contract_multiplier: 10,
                    open_date: "2027-03-01",
                    close_date: "2027-03-30",
                    open_reference_price: "2300.00",
                    close_reference_price: "2450.00",
                    lots: 0,
                    covered_tons: 0,
                  },
                },
              },
              {
                strategy_id: "B",
                status: "valid",
                rank: 2,
                baseline_status: "comparable",
                baseline_delta: "-840000.00",
                breakdown: {
                  sale_unit_price: "2480.00",
                  sale_revenue: "24800000.00",
                  purchased_cost: "7050000.00",
                  planned_purchase_cost: "16975000.00",
                  total_purchase_cost: "24025000.00",
                  hedge_pnl: "-525000.00",
                  gross_profit: "250000.00",
                  hedge_lots: 350,
                  uncovered_tons: 6500,
                  planned_purchases: [
                    { date: "2027-03-01", tons: 3500, price: "2380.00", cost: "8330000.00" },
                    { date: "2027-03-30", tons: 3500, price: "2470.00", cost: "8645000.00" },
                  ],
                  hedge: {
                    contract_code: "C2705",
                    contract_multiplier: 10,
                    open_date: "2027-03-01",
                    close_date: "2027-03-30",
                    open_reference_price: "2300.00",
                    close_reference_price: "2450.00",
                    lots: 350,
                    covered_tons: 3500,
                  },
                },
              },
              {
                strategy_id: "C",
                status: "missing_or_invalid_input",
                issues: [
                  {
                    reason: "missing_price",
                    field: "scenario.future_spot_prices",
                    date: "2027-03-30",
                    strategy_id: "C",
                    scenario_id: "rise",
                    message: "缺少 2027-03-30 的采购参考价",
                  },
                ],
              },
            ],
          },
        ],
        strategy_summaries: [
          {
            strategy_id: "A",
            valid_scenario_count: 1,
            scenario_count: 1,
            min_gross_profit: "1090000.00",
            max_gross_profit: "1090000.00",
            gross_profit_range: "0.00",
          },
          {
            strategy_id: "C",
            valid_scenario_count: 0,
            scenario_count: 1,
            missing_scenario_ids: ["rise"],
          },
        ],
        switch_point_result: {
          status: "crossing",
          scenario_id: "rise",
          strategy_a_id: "A",
          strategy_b_id: "B",
          purchase_date: "2027-03-30",
          lower_price: "2100.00",
          upper_price: "2500.00",
          tie_price: "2230.00",
          below_strategy_id: "B",
          above_strategy_id: "A",
        },
      },
      bodies,
    );

    const outcome = await runSimulation(input);

    expect(bodies[0]).toMatchObject({
      schema_version: 1,
      draft_revision: 3,
      case_type: "corn_basis_sale",
      baseline_strategy_id: "A",
      initial_state: { sale_tons: 10000, purchased_unit_cost: "2350" },
      scenarios: [
        {
          id: "rise",
          pricing_date: "2027-03-30",
          future_spot_prices: { "2027-03-30": { amount: "2470", price_type: "spot_reference" } },
          pricing_futures: { amount: "2450", business_date: "2027-03-30" },
        },
      ],
      strategies: [
        { id: "A", purchase_batches: [{ date: "2027-03-01", tons: 7000 }], target_hedge_tons: 0 },
        {
          id: "B",
          purchase_batches: [
            { date: "2027-03-01", tons: 3500 },
            { date: "2027-03-30", tons: 3500 },
          ],
          target_hedge_tons: 3500,
        },
      ],
      switch_point: { purchase_date: "2027-03-30", lower_price: "2100", upper_price: "2500" },
    });
    // 规则版本只在按快照复算时显式携带，正常提交交给服务端选当前版本。
    expect(bodies[0]).not.toHaveProperty("rule_version");

    expect(outcome.runId).toBe("run_0123456789abcdef");
    expect(outcome.snapshotId).toBe("snapshot_0123456789abcdef");
    expect(outcome.ruleVersion).toBe("corn_basis_sale_v1");
    expect(outcome.schemaVersion).toBe(1);
    expect(outcome.strategyAliases).toEqual({ B2: "B" });
    expect(outcome.submitted.draftRevision).toBe(3);
    expect(outcome.submitted.ruleVersion).toBe("corn_basis_sale_v1");
    expect(outcome.submitted.baselineStrategyId).toBe("A");

    const scenario = outcome.scenarios[0];
    expect(scenario?.bestStrategyIds).toEqual(["A"]);
    expect(scenario?.entries[0]?.rank).toBe(1);
    expect(scenario?.entries[0]?.breakdown?.grossProfit).toBe("1090000.00");
    expect(scenario?.entries[1]?.baselineDelta).toBe("-840000.00");
    expect(scenario?.entries[1]?.breakdown?.hedge.lots).toBe(350);
    expect(scenario?.entries[1]?.breakdown?.plannedPurchases).toHaveLength(2);
    // 无效项没有排名与金额明细，转换后统一成 null。
    expect(scenario?.entries[2]?.rank).toBeNull();
    expect(scenario?.entries[2]?.breakdown).toBeNull();
    expect(scenario?.entries[2]?.issues[0]?.message).toBe("缺少 2027-03-30 的采购参考价");

    expect(outcome.summaries[0]?.grossProfitRange).toBe("0.00");
    expect(outcome.summaries[1]?.minGrossProfit).toBeNull();
    expect(outcome.summaries[1]?.missingScenarioIds).toEqual(["rise"]);

    expect(outcome.switchPoint?.status).toBe("crossing");
    expect(outcome.switchPoint?.tiePrice).toBe("2230.00");
    expect(outcome.switchPoint?.belowStrategyId).toBe("B");
  });

  it("映射 v2 代点价、已采截止和显式套保节点", async () => {
    const bodies: unknown[] = [];
    const v2Input: SimulationRunInput = {
      ...input,
      initialState: {
        ...input.initialState,
        purchaseCutoffAt: "2027-03-01T00:00:00+08:00",
        substitutePricingRule: {
          type: "deadline_close_or_next_trading_day",
          description: "",
        },
      },
      scenarios: [
        {
          ...input.scenarios[0]!,
          pricingMethod: "substitute",
          pricingDate: "2027-03-31",
          pricingFutures: {
            amount: "2460",
            usage: "assumption",
            source: "manual",
          },
        },
      ],
      strategies: [
        {
          ...input.strategies[0]!,
          targetHedgeTons: "3500",
          hedgeActions: [
            {
              date: "2027-03-01",
              contractCode: "C2705",
              action: "open",
              direction: "short",
              lots: "350",
              price: { amount: "2300", usage: "assumption", source: "manual" },
            },
            {
              date: "2027-03-31",
              contractCode: "C2705",
              action: "close",
              direction: "short",
              lots: "350",
              price: { amount: "2460", usage: "assumption", source: "manual" },
            },
          ],
        },
      ],
      baselineStrategyId: null,
      switchPoint: null,
    };

    stubPost(
      {
        run_id: "run_v2",
        snapshot_id: "snapshot_v2",
        snapshot: {
          schema_version: 1,
          rule_version: "corn_basis_sale_v2",
          input: {
            schema_version: 1,
            draft_revision: 3,
            case_type: "corn_basis_sale",
            rule_version: "corn_basis_sale_v2",
            initial_state: {
              ...backendInitialState,
              purchase_cutoff_at: "2027-03-01T00:00:00+08:00",
              substitute_pricing_rule: { type: "deadline_close_or_next_trading_day" },
            },
            scenarios: [
              {
                ...backendRiseScenario,
                pricing_method: "substitute",
                pricing_date: "2027-03-31",
                pricing_futures: {
                  ...backendRiseScenario.pricing_futures,
                  amount: "2460",
                  business_date: "2027-03-31",
                  source: "manual",
                },
              },
            ],
            strategies: [
              {
                ...backendStrategyA,
                target_hedge_tons: 0,
                hedge_actions: [
                  {
                    date: "2027-03-01",
                    contract_code: "C2705",
                    action: "open",
                    direction: "short",
                    lots: 350,
                    price: {
                      amount: "2300",
                      business_date: "2027-03-01",
                      price_type: "futures_reference",
                      usage: "assumption",
                      source: "manual",
                    },
                  },
                  {
                    date: "2027-03-31",
                    contract_code: "C2705",
                    action: "close",
                    direction: "short",
                    lots: 350,
                    price: {
                      amount: "2460",
                      business_date: "2027-03-31",
                      price_type: "futures_reference",
                      usage: "assumption",
                      source: "manual",
                    },
                  },
                ],
              },
            ],
          },
        },
        scenario_results: [
          {
            scenario_id: "rise",
            best_strategy_ids: ["A"],
            entries: [
              {
                strategy_id: "A",
                status: "valid",
                rank: 1,
                breakdown: {
                  sale_unit_price: "2490.00",
                  sale_revenue: "24900000.00",
                  purchased_cost: "7050000.00",
                  planned_purchase_cost: "16660000.00",
                  total_purchase_cost: "23710000.00",
                  hedge_pnl: "-560000.00",
                  gross_profit: "630000.00",
                  hedge_lots: 350,
                  uncovered_tons: 6500,
                  planned_purchases: [],
                  hedge: {
                    contract_multiplier: 10,
                    lots: 350,
                    covered_tons: 3500,
                    actions: [
                      {
                        date: "2027-03-01",
                        contract_code: "C2705",
                        action: "open",
                        direction: "short",
                        lots: 350,
                        price: "2300.00",
                        realized_pnl: "0.00",
                      },
                      {
                        date: "2027-03-31",
                        contract_code: "C2705",
                        action: "close",
                        direction: "short",
                        lots: 350,
                        price: "2460.00",
                        realized_pnl: "-560000.00",
                      },
                    ],
                  },
                },
              },
            ],
          },
        ],
        strategy_summaries: [],
      },
      bodies,
    );

    const outcome = await runSimulation(v2Input);

    expect(bodies[0]).toMatchObject({
      initial_state: {
        purchase_cutoff_at: "2027-03-01T00:00:00+08:00",
        substitute_pricing_rule: { type: "deadline_close_or_next_trading_day" },
      },
      scenarios: [{ pricing_method: "substitute", pricing_date: "2027-03-31" }],
      strategies: [
        {
          target_hedge_tons: 0,
          hedge_actions: [
            { action: "open", contract_code: "C2705", lots: 350 },
            { action: "close", contract_code: "C2705", lots: 350 },
          ],
        },
      ],
    });
    expect(outcome.submitted.initialState.purchaseCutoffAt).toBe("2027-03-01T00:00:00+08:00");
    expect(outcome.submitted.scenarios[0]?.pricingMethod).toBe("substitute");
    expect(outcome.submitted.strategies[0]?.hedgeActions).toHaveLength(2);
    expect(outcome.scenarios[0]?.entries[0]?.breakdown?.hedge.actions[1]?.realizedPnl).toBe(
      "-560000.00",
    );
  });

  it("缺失 snapshot_id 时映射为空字符串", async () => {
    stubPost({
      run_id: "run_without_snapshot_id",
      snapshot: {
        schema_version: 1,
        rule_version: "corn_basis_sale_v1",
        input: {
          schema_version: 1,
          draft_revision: 3,
          case_type: "corn_basis_sale",
          rule_version: "corn_basis_sale_v1",
          initial_state: backendInitialState,
          scenarios: [backendRiseScenario],
          strategies: [backendStrategyA],
        },
      },
      scenario_results: [],
      strategy_summaries: [],
    });

    const outcome = await runSimulation(input);

    expect(outcome.snapshotId).toBe("");
  });

  it("按快照复算时显式携带规则版本", async () => {
    const bodies: unknown[] = [];
    stubPost(
      {
        run_id: "run_replay",
        snapshot: {
          schema_version: 1,
          rule_version: "corn_basis_sale_v1",
          input: {
            schema_version: 1,
            draft_revision: 3,
            case_type: "corn_basis_sale",
            rule_version: "corn_basis_sale_v1",
            initial_state: backendInitialState,
            scenarios: [backendRiseScenario],
            strategies: [backendStrategyA],
          },
        },
        scenario_results: [],
        strategy_summaries: [],
      },
      bodies,
    );

    await runSimulation({ ...input, ruleVersion: "corn_basis_sale_v1" });

    expect(bodies[0]).toMatchObject({ rule_version: "corn_basis_sale_v1" });
  });

  it("Agent 价格输入与运行结果保留 agent 来源", async () => {
    const agentInput: SimulationRunInput = {
      ...input,
      initialState: {
        ...input.initialState,
        spotStart: { amount: "2390", usage: "reference", source: "agent" },
      },
      scenarios: [
        {
          ...(input.scenarios[0] as SimulationRunInput["scenarios"][number]),
          futureSpotPrices: [
            {
              date: "2027-03-30",
              price: { amount: "2480", usage: "assumption", source: "agent" },
            },
          ],
          pricingFutures: { amount: "2460", usage: "assumption", source: "agent" },
        },
      ],
    };
    const agentRequest = toAgentRunRequest(agentInput);
    expect(agentRequest).toMatchObject({
      initial_state: { spot_start: { source: "agent", price_type: "spot_reference" } },
      scenarios: [
        {
          future_spot_prices: {
            "2027-03-30": { source: "agent", price_type: "spot_reference" },
          },
          pricing_futures: { source: "agent", price_type: "futures_reference" },
        },
      ],
    });

    stubPost({
      run_id: "run_agent",
      snapshot: {
        schema_version: 1,
        rule_version: "corn_basis_sale_v1",
        input: {
          ...agentRequest,
          rule_version: "corn_basis_sale_v1",
        },
      },
      scenario_results: [],
      strategy_summaries: [],
    });

    const outcome = await runSimulation(agentInput);
    expect(outcome.submitted.initialState.spotStart.source).toBe("agent");
    expect(outcome.submitted.scenarios[0]?.futureSpotPrices[0]?.price?.source).toBe("agent");
    expect(outcome.submitted.scenarios[0]?.pricingFutures?.source).toBe("agent");
  });

  it("拒绝把非法数量文本静默转换为零后提交", async () => {
    const malformedInput = {
      ...input,
      initialState: { ...input.initialState, saleTons: "1.5" },
    };
    await expect(runSimulation(malformedInput)).rejects.toThrow("销售数量必须为安全范围内的整数");
  });
});
