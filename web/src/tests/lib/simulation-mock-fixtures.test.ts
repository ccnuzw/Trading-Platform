import { describe, expect, it } from "bun:test";

import {
  createMockSimulationDraft,
  MOCK_SIMULATION_FIXTURES,
  type MockSimulationFixtureId,
} from "@/lib/simulation-mock-fixtures";

type CanonicalExpected = {
  scenario_id: string;
  strategy_id: string;
  status: string;
  gross_profit?: string;
  hedge_lots?: number;
  date?: string;
};

type CanonicalOrder = {
  mock_id: MockSimulationFixtureId;
  request: unknown;
  expected: CanonicalExpected[];
};

type CanonicalFixture = {
  orders: CanonicalOrder[];
};

const canonicalFixture = (await Bun.file(
  new URL(
    "../../../../backend/internal/tests/service/simulation/testdata/mock-corn-orders.json",
    import.meta.url,
  ),
).json()) as CanonicalFixture;

function canonicalPrice(
  price: { amount: string; usage: string; source: string },
  date: string,
  priceType: "spot_reference" | "futures_reference",
): {
  amount: string;
  business_date: string;
  price_type: "spot_reference" | "futures_reference";
  usage: string;
  source: string;
} {
  return {
    amount: price.amount,
    business_date: date,
    price_type: priceType,
    usage: price.usage,
    source: price.source,
  };
}

function draftRequest(draft: (typeof MOCK_SIMULATION_FIXTURES)[number]["draft"]) {
  const state = draft.initialState;
  return {
    schema_version: 1,
    draft_revision: 1,
    case_type: "corn_basis_sale",
    initial_state: {
      start_date: state.startDate,
      pricing_start_date: state.pricingStartDate,
      pricing_deadline: state.pricingDeadline,
      delivery_deadline: state.deliveryDeadline,
      sale_tons: Number(state.saleTons),
      contract_basis: state.contractBasis,
      purchased_tons: Number(state.purchasedTons),
      purchased_unit_cost: state.purchasedUnitCost,
      spot_start: canonicalPrice(state.spotStart, state.startDate, "spot_reference"),
      futures_start: canonicalPrice(state.futuresStart, state.startDate, "futures_reference"),
      futures_contract_code: state.futuresContractCode,
      contract_multiplier: Number(state.contractMultiplier),
    },
    scenarios: draft.scenarios.map((scenario) => ({
      id: scenario.id,
      name: scenario.name,
      pricing_date: scenario.pricingDate,
      ...(scenario.futureSpotPrices.length > 0
        ? {
            future_spot_prices: Object.fromEntries(
              scenario.futureSpotPrices.map((item) => [
                item.date,
                item.price === null
                  ? null
                  : canonicalPrice(item.price, item.date, "spot_reference"),
              ]),
            ),
          }
        : {}),
      ...(scenario.pricingFutures
        ? {
            pricing_futures: canonicalPrice(
              scenario.pricingFutures,
              scenario.pricingDate,
              "futures_reference",
            ),
          }
        : {}),
    })),
    strategies: draft.strategies.map((strategy) => ({
      id: strategy.id,
      name: strategy.name,
      purchase_batches: strategy.batches.map((batch) => ({
        date: batch.date,
        tons: Number(batch.tons),
      })),
      target_hedge_tons: Number(strategy.targetHedgeTons),
    })),
  };
}

describe("MOCK-CORN 试用任务卡", () => {
  it("与 backend canonical fixture 的完整运行输入一致", () => {
    expect(MOCK_SIMULATION_FIXTURES.map((fixture) => fixture.id)).toEqual(
      canonicalFixture.orders.map((order) => order.mock_id as MockSimulationFixtureId),
    );

    for (const fixture of MOCK_SIMULATION_FIXTURES) {
      const canonical = canonicalFixture.orders.find((order) => order.mock_id === fixture.id);
      if (!canonical) {
        throw new Error("缺少 canonical fixture " + fixture.id);
      }
      expect<unknown>(draftRequest(fixture.draft)).toEqual(canonical.request);
    }
  });

  it("与验收报告的毛利、套保边界和两种失败结果一致", async () => {
    const report = await Bun.file(
      new URL("../../../../docs/uat/corn-order-acceptance.md", import.meta.url),
    ).text();
    const first = canonicalFixture.orders.find((order) => order.mock_id === "MOCK-CORN-01");
    const second = canonicalFixture.orders.find((order) => order.mock_id === "MOCK-CORN-02");
    const third = canonicalFixture.orders.find((order) => order.mock_id === "MOCK-CORN-03");

    const firstValid = first?.expected.filter((entry) => "gross_profit" in entry) ?? [];
    const secondValid = second?.expected.filter((entry) => "gross_profit" in entry) ?? [];
    expect(firstValid.map((entry) => entry.gross_profit)).toEqual(["80000.00", "74000.00"]);
    expect(secondValid.map((entry) => entry.gross_profit)).toEqual(["36000.00", "36000.00"]);
    expect(secondValid.map((entry) => entry.hedge_lots)).toEqual([120, 119]);
    expect(third?.expected.map((entry) => entry.status)).toEqual([
      "missing_or_invalid_input",
      "constraint_violation",
    ]);
    const missingPrice = third?.expected.find(
      (entry) => entry.strategy_id === "mock-missing-price",
    );
    const outOfRange = third?.expected.find((entry) => entry.strategy_id === "mock-late-purchase");
    expect(missingPrice && "date" in missingPrice ? missingPrice.date : null).toBe("2031-03-15");
    expect(outOfRange && "date" in outOfRange ? outOfRange.date : null).toBe("2031-03-21");

    expect(report).toContain("2,340,000 / 2,260,000 / 0 / 80,000 / 1,000");
    expect(report).toContain("2,340,000 / 2,260,000 / −6,000 / 74,000 / 700");
    expect(report).toContain("2,556,000 / 2,520,000 / 0 / 36,000 / 120 / 0");
    expect(report).toContain("2,556,000 / 2,520,000 / 0 / 36,000 / 119 / 10");
    expect(report).toContain("2031-01-10 / 2031-01-10 至 2031-01-20 / 2031-01-25");
    expect(report).toContain("2031-02-05；窗口仅该日；交付截止 2031-02-20");
    expect(report).toContain("2031-03-01 / 2031-03-01 至 2031-03-15 / 2031-03-15 / 2031-03-20");
    expect(report).toContain("缺采购价 |");
    expect(report).toContain("越期采购 |");
    expect(report).toContain("金额不返回（不是 0）");
    expect(report).toContain("金额不返回；通过（Mock 约束优先断言）");
  });

  it("每次载入返回独立草稿，不修改 canonical 卡片", () => {
    const first = createMockSimulationDraft("MOCK-CORN-01");
    first.initialState.saleTons = "1";
    first.strategies[0]!.batches[0]!.tons = "1";

    const next = createMockSimulationDraft("MOCK-CORN-01");
    expect(next.initialState.saleTons).toBe("1000");
    expect(next.strategies[0]?.batches[0]?.tons).toBe("400");
  });
});
