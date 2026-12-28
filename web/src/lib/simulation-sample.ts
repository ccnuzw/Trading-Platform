/**
 * 玉米采购与套保推演的手算验收样例。
 *
 * 数值与 docs/design/玉米采购与套保推演/玉米采购与套保推演.md 的「手算验收样例」一致：
 * 销售 10,000 吨、合同基差 +30、已采 3,000 吨成本 2,350、起点 2027-03-01、
 * 点价窗口至 2027-03-30、交付 2027-04-30、现货 2,380、期货 2,300、合约 C2705、乘数 10。
 *
 * 方案 A 与 B 不写死在这里：它们由候选生成档位展开得到，再按动作匹配成对照与切换点。
 */
import type {
  SimulationDraft,
  SimulationInitialState,
  SimulationScenario,
  SimulationSwitchPointRequest,
  SimulationTierInput,
} from "@/api/simulation";
import type { StrategyAction } from "@/lib/simulation";

/** 样例的推演起始日，也是起点价格与起点采购的业务日期。 */
export const CORN_SAMPLE_START_DATE = "2027-03-01";

/** 样例的点价日。 */
export const CORN_SAMPLE_PRICING_DATE = "2027-03-30";

/**
 * 样例初始状态。
 *
 * @returns 初始状态
 */
export function cornSampleInitialState(): SimulationInitialState {
  return {
    startDate: CORN_SAMPLE_START_DATE,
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
  };
}

/**
 * 样例的两个情景：上涨与下跌。
 *
 * 两个情景都在 2027-03-30 点价，只在点价日的采购价与期货价上不同。
 *
 * @returns 情景列表
 */
export function cornSampleScenarios(): SimulationScenario[] {
  return [
    {
      id: "example-rise",
      name: "上涨",
      pricingDate: CORN_SAMPLE_PRICING_DATE,
      futureSpotPrices: [
        {
          date: CORN_SAMPLE_PRICING_DATE,
          price: { amount: "2470", usage: "assumption", source: "example" },
        },
      ],
      pricingFutures: { amount: "2450", usage: "assumption", source: "example" },
      selected: true,
    },
    {
      id: "example-fall",
      name: "下跌",
      pricingDate: CORN_SAMPLE_PRICING_DATE,
      futureSpotPrices: [
        {
          date: CORN_SAMPLE_PRICING_DATE,
          price: { amount: "2290", usage: "assumption", source: "example" },
        },
      ],
      pricingFutures: { amount: "2150", usage: "assumption", source: "example" },
      selected: true,
    },
  ];
}

/**
 * 样例的候选生成档位：采购日 2027-03-01 与 2027-03-30、首批 3,500 吨、套保 0 与 3,500 吨。
 *
 * 展开后正好六个候选：两个单日日期 × 两个套保档位，加上分批档位 × 两个套保档位。
 *
 * @returns 档位原始输入
 */
export function cornSampleTierInput(): SimulationTierInput {
  return {
    purchaseDates: "2027-03-01, 2027-03-30",
    earlyDate: "2027-03-01",
    lateDate: "2027-03-30",
    earlyTonsOptions: "3500",
    hedgeTonsOptions: "0, 3500",
  };
}

/**
 * 样例草稿：初始状态与两个情景，方案留待按档位生成。
 *
 * @returns 样例草稿
 */
export function cornSampleDraft(): SimulationDraft {
  return {
    initialState: cornSampleInitialState(),
    scenarios: cornSampleScenarios(),
    strategies: [],
    baselineStrategyId: null,
    switchPoint: null,
  };
}

/** 样例方案 A 的动作：起点采购 7,000 吨、不套保。 */
export const CORN_SAMPLE_BASELINE_ACTION: StrategyAction = {
  batches: [{ date: "2027-03-01", tons: 7000 }],
  targetHedgeTons: 0,
};

/** 样例方案 B 的动作：起点与点价日各 3,500 吨、目标套保 3,500 吨。 */
export const CORN_SAMPLE_SWITCH_ACTION: StrategyAction = {
  batches: [
    { date: "2027-03-01", tons: 3500 },
    { date: "2027-03-30", tons: 3500 },
  ],
  targetHedgeTons: 3500,
};

/** 样例切换点分析区间：2027-03-30 的采购价 2,100 至 2,500 元/吨。 */
export const CORN_SAMPLE_SWITCH_RANGE = {
  purchaseDate: CORN_SAMPLE_PRICING_DATE,
  lowerPrice: "2100",
  upperPrice: "2500",
} as const;

/**
 * 样例的切换点参数。
 *
 * @param scenarioId 被分析的情景标识
 * @param strategyAId 方案 A 标识
 * @param strategyBId 方案 B 标识
 * @returns 切换点参数
 */
export function cornSampleSwitchPoint(
  scenarioId: string,
  strategyAId: string,
  strategyBId: string,
): SimulationSwitchPointRequest {
  return {
    scenarioId,
    strategyAId,
    strategyBId,
    purchaseDate: CORN_SAMPLE_SWITCH_RANGE.purchaseDate,
    lowerPrice: CORN_SAMPLE_SWITCH_RANGE.lowerPrice,
    upperPrice: CORN_SAMPLE_SWITCH_RANGE.upperPrice,
  };
}
