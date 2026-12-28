/**
 * Canonical MOCK-CORN UAT cards for isolated workbench rehearsals.
 *
 * Keep this input aligned with the backend UAT fixture and the acceptance report.
 * Loading a card only returns a local draft. It never invokes simulation or market APIs.
 */
import type { SimulationDraft } from "@/api/simulation";

/** Stable identifiers shared with the canonical UAT fixture. */
export type MockSimulationFixtureId = "MOCK-CORN-01" | "MOCK-CORN-02" | "MOCK-CORN-03";

/** A visible card label and its local draft. */
export interface MockSimulationFixture {
  /** Canonical UAT case ID. */
  id: MockSimulationFixtureId;
  /** Short description shown on the workbench card. */
  title: string;
  /** What the participant can examine after loading. */
  summary: string;
  /** Exact workbench input for the canonical case. */
  draft: SimulationDraft;
}

const manualReference = (amount: string) => ({
  amount,
  usage: "reference" as const,
  source: "manual" as const,
});

const manualAssumption = (amount: string) => ({
  amount,
  usage: "assumption" as const,
  source: "manual" as const,
});

/** Canonical inputs used by the three Mock UAT cards. */
export const MOCK_SIMULATION_FIXTURES: readonly MockSimulationFixture[] = [
  {
    id: "MOCK-CORN-01",
    title: "正常可算 · 无套保与部分套保",
    summary: "一笔采购计划，比较 0 吨与 300 吨目标套保。",
    draft: {
      initialState: {
        startDate: "2031-01-10",
        pricingStartDate: "2031-01-10",
        pricingDeadline: "2031-01-20",
        deliveryDeadline: "2031-01-25",
        saleTons: "1000",
        contractBasis: "20.00",
        purchasedTons: "200",
        purchasedUnitCost: "2200.00",
        spotStart: manualReference("2250.00"),
        futuresStart: manualReference("2300.00"),
        futuresContractCode: "MOCK-FUTURES",
        contractMultiplier: "10",
      },
      scenarios: [
        {
          id: "mock-rise",
          name: "MOCK 情景",
          pricingDate: "2031-01-20",
          futureSpotPrices: [{ date: "2031-01-20", price: manualAssumption("2300.00") }],
          pricingFutures: manualAssumption("2320.00"),
          selected: true,
        },
      ],
      strategies: [
        {
          id: "mock-no-hedge",
          name: "MOCK 无套保",
          batches: [
            { date: "2031-01-10", tons: "400" },
            { date: "2031-01-20", tons: "400" },
          ],
          targetHedgeTons: "0",
          selected: true,
        },
        {
          id: "mock-partial-hedge",
          name: "MOCK 部分套保",
          batches: [
            { date: "2031-01-10", tons: "400" },
            { date: "2031-01-20", tons: "400" },
          ],
          targetHedgeTons: "300",
          selected: true,
        },
      ],
      baselineStrategyId: null,
      switchPoint: null,
    },
  },
  {
    id: "MOCK-CORN-02",
    title: "已采购满额 · 同日点价",
    summary: "采购批次为空，比较 1,200 吨与 1,199 吨套保目标。",
    draft: {
      initialState: {
        startDate: "2031-02-05",
        pricingStartDate: "2031-02-05",
        pricingDeadline: "2031-02-05",
        deliveryDeadline: "2031-02-20",
        saleTons: "1200",
        contractBasis: "-20.00",
        purchasedTons: "1200",
        purchasedUnitCost: "2100.00",
        spotStart: manualReference("2080.00"),
        futuresStart: manualReference("2150.00"),
        futuresContractCode: "MOCK-FUTURES",
        contractMultiplier: "10",
      },
      scenarios: [
        {
          id: "mock-same-day",
          name: "MOCK 同日点价",
          pricingDate: "2031-02-05",
          futureSpotPrices: [],
          pricingFutures: null,
          selected: true,
        },
      ],
      strategies: [
        {
          id: "mock-fully-hedged",
          name: "MOCK 全覆盖目标",
          batches: [],
          targetHedgeTons: "1200",
          selected: true,
        },
        {
          id: "mock-fractional-lot",
          name: "MOCK 非整手目标",
          batches: [],
          targetHedgeTons: "1199",
          selected: true,
        },
      ],
      baselineStrategyId: null,
      switchPoint: null,
    },
  },
  {
    id: "MOCK-CORN-03",
    title: "缺采购价 · 越过交付截止",
    summary: "分别载入缺价与越期方案，两个组合都不应显示金额。",
    draft: {
      initialState: {
        startDate: "2031-03-01",
        pricingStartDate: "2031-03-01",
        pricingDeadline: "2031-03-15",
        deliveryDeadline: "2031-03-20",
        saleTons: "1000",
        contractBasis: "15.00",
        purchasedTons: "200",
        purchasedUnitCost: "2100.00",
        spotStart: manualReference("2120.00"),
        futuresStart: manualReference("2100.00"),
        futuresContractCode: "MOCK-FUTURES",
        contractMultiplier: "10",
      },
      scenarios: [
        {
          id: "mock-missing",
          name: "MOCK 缺价",
          pricingDate: "2031-03-15",
          futureSpotPrices: [],
          pricingFutures: manualAssumption("2140.00"),
          selected: true,
        },
      ],
      strategies: [
        {
          id: "mock-missing-price",
          name: "MOCK 缺采购价",
          batches: [{ date: "2031-03-15", tons: "800" }],
          targetHedgeTons: "200",
          selected: true,
        },
        {
          id: "mock-late-purchase",
          name: "MOCK 越期采购",
          batches: [{ date: "2031-03-21", tons: "800" }],
          targetHedgeTons: "0",
          selected: true,
        },
      ],
      baselineStrategyId: null,
      switchPoint: null,
    },
  },
];

/** Return an independent draft so editing one loaded card cannot mutate its source data. */
export function createMockSimulationDraft(id: MockSimulationFixtureId): SimulationDraft {
  const fixture = MOCK_SIMULATION_FIXTURES.find((item) => item.id === id);
  if (!fixture) {
    throw new Error("未知 Mock 试用任务卡 " + id);
  }
  return structuredClone(fixture.draft);
}
