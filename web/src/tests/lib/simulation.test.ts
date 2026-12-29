import { describe, expect, it } from "bun:test";

import type {
  SimulationDraft,
  SimulationRunOutcome,
  SimulationStrategy,
  SimulationSwitchPointOutcome,
} from "@/api/simulation";
import {
  appendRunRecord,
  applyRunError,
  applyRunResult,
  assembleRunInput,
  baselineDeltaText,
  buildReplayInput,
  createFreshSimulationCase,
  describeRunFreshness,
  failureText,
  findStrategyByAction,
  formatAmount,
  formatSignedAmount,
  formatSignedYuanAmount,
  formatYuanAmount,
  mergeGeneratedStrategies,
  missingSpotPrices,
  parseTierInput,
  participationReason,
  runRevisionText,
  selectLatestRun,
  selectResultRun,
  sourceLabel,
  summarizeSwitchPoint,
  type SimulationRunRecord,
} from "@/lib/simulation";
import {
  CORN_SAMPLE_BASELINE_ACTION,
  CORN_SAMPLE_SWITCH_ACTION,
  cornSampleDraft,
  cornSampleTierInput,
} from "@/lib/simulation-sample";

/** 一个方案行。 */
function strategy(overrides: Partial<SimulationStrategy> & { id: string }): SimulationStrategy {
  return {
    name: overrides.id,
    batches: [],
    targetHedgeTons: "0",
    selected: true,
    ...overrides,
  };
}

/** 样例草稿加上样例的两个方案：A 立即采购、B 分批采购。 */
function sampleDraft(): SimulationDraft {
  const draft = cornSampleDraft();
  return {
    ...draft,
    strategies: [
      strategy({
        id: "A",
        name: "立即采购",
        batches: [{ date: "2027-03-01", tons: "7000" }],
      }),
      strategy({
        id: "B",
        name: "分批采购",
        batches: [
          { date: "2027-03-01", tons: "3500" },
          { date: "2027-03-30", tons: "3500" },
        ],
        targetHedgeTons: "3500",
      }),
    ],
  };
}

describe("金额格式化", () => {
  it("按千分位分组并保留两位小数", () => {
    expect(formatAmount("1090000.00")).toBe("1,090,000.00");
    expect(formatAmount("-1910000.00")).toBe("-1,910,000.00");
    expect(formatAmount("250000.5")).toBe("250,000.5");
    expect(formatAmount("")).toBe("—");
    expect(formatAmount("abc")).toBe("—");
  });

  it("毛利差带正负号，零不带方向", () => {
    expect(formatSignedAmount("840000.00")).toBe("+840,000.00");
    expect(formatSignedAmount("-840000.00")).toBe("-840,000.00");
    expect(formatSignedAmount("0.00")).toBe("0.00");
    expect(formatSignedAmount("-0.00")).toBe("0.00");
  });

  it("金额按业务口径四舍五入到元展示", () => {
    expect(formatYuanAmount("1090000.49")).toBe("1,090,000");
    expect(formatYuanAmount("1090000.50")).toBe("1,090,001");
    expect(formatYuanAmount("-1910000.50")).toBe("-1,910,001");
    expect(formatSignedYuanAmount("840000.50")).toBe("+840,001");
    expect(formatSignedYuanAmount("-0.49")).toBe("0");
  });
});

describe("价格来源标签", () => {
  it("区分示例、人工、供应商与 Agent 来源", () => {
    expect(sourceLabel("example")).toBe("示例");
    expect(sourceLabel("manual")).toBe("人工输入");
    expect(sourceLabel("provider")).toBe("供应商");
    expect(sourceLabel("agent", "reference")).toBe("Agent建议");
    expect(sourceLabel("agent", "assumption")).toBe("Agent假设");
  });
});

describe("parseTierInput", () => {
  it("拆开逗号分隔的日期与吨数档位", () => {
    const result = parseTierInput(cornSampleTierInput());
    expect(result.error).toBeNull();
    expect(result.tiers).toEqual({
      purchaseDates: ["2027-03-01", "2027-03-30"],
      split: { earlyDate: "2027-03-01", lateDate: "2027-03-30", earlyTonsOptions: [3500] },
      hedgeTonsOptions: [0, 3500],
    });
  });

  it("不给分批日期时只生成单日方案", () => {
    const result = parseTierInput({
      purchaseDates: "2027-03-01，2027-03-30",
      earlyDate: "",
      lateDate: "",
      earlyTonsOptions: "",
      hedgeTonsOptions: "0,3500",
    });
    expect(result.tiers?.split).toBeNull();
    expect(result.tiers?.purchaseDates).toEqual(["2027-03-01", "2027-03-30"]);
  });

  it("日期格式不对、档位非整数或分批缺一边都给出原因", () => {
    expect(
      parseTierInput({
        purchaseDates: "2027/03/01",
        earlyDate: "",
        lateDate: "",
        earlyTonsOptions: "",
        hedgeTonsOptions: "0",
      }).error,
    ).toBe("可采购日期必须是 YYYY-MM-DD，多个日期用逗号分隔");
    expect(
      parseTierInput({
        purchaseDates: "",
        earlyDate: "",
        lateDate: "",
        earlyTonsOptions: "",
        hedgeTonsOptions: "0",
      }).error,
    ).toBe("可采购日期不能为空");
    expect(
      parseTierInput({
        purchaseDates: "2027-03-01",
        earlyDate: "",
        lateDate: "",
        earlyTonsOptions: "",
        hedgeTonsOptions: "0, 三点五",
      }).error,
    ).toBe("套保吨数档位必须是整数吨，多个档位用逗号分隔");
    expect(
      parseTierInput({
        purchaseDates: "2027-03-01",
        earlyDate: "2027-03-01",
        lateDate: "",
        earlyTonsOptions: "3500",
        hedgeTonsOptions: "0",
      }).error,
    ).toBe("分批采购需要同时填写较早和较晚的采购日");
  });
});

describe("assembleRunInput", () => {
  it("只提交参与比较的情景与方案", () => {
    const draft = sampleDraft();
    draft.scenarios[1] = {
      ...(draft.scenarios[1] as SimulationDraft["scenarios"][number]),
      selected: false,
    };
    draft.strategies[1] = { ...(draft.strategies[1] as SimulationStrategy), selected: false };

    const assembly = assembleRunInput(draft, 7);

    expect(assembly.input.draftRevision).toBe(7);
    expect(assembly.input.scenarios.map((item) => item.id)).toEqual(["example-rise"]);
    expect(assembly.input.strategies.map((item) => item.id)).toEqual(["A"]);
    expect(assembly.droppedBaselineId).toBeNull();
    expect(assembly.droppedSwitchPoint).toBe(false);
  });

  it("对照方案未参与比较时不提交对照，并告诉页面被排除了", () => {
    const draft = sampleDraft();
    draft.baselineStrategyId = "B";
    draft.strategies[1] = { ...(draft.strategies[1] as SimulationStrategy), selected: false };

    const assembly = assembleRunInput(draft, 2);

    expect(assembly.input.baselineStrategyId).toBeNull();
    expect(assembly.droppedBaselineId).toBe("B");
  });

  it("切换点参数不完整或引用未参与比较的对象时整项排除", () => {
    const draft = sampleDraft();
    draft.switchPoint = {
      scenarioId: "example-rise",
      strategyAId: "A",
      strategyBId: "B",
      purchaseDate: "2027-03-30",
      lowerPrice: "2100",
      upperPrice: "",
    };
    const incomplete = assembleRunInput(draft, 3);
    expect(incomplete.input.switchPoint).toBeNull();
    expect(incomplete.droppedSwitchPoint).toBe(true);

    draft.switchPoint = {
      scenarioId: "example-rise",
      strategyAId: "A",
      strategyBId: "A",
      purchaseDate: "2027-03-30",
      lowerPrice: "2100",
      upperPrice: "2500",
    };
    const sameStrategy = assembleRunInput(draft, 3);
    expect(sameStrategy.input.switchPoint).toBeNull();
    expect(sameStrategy.droppedSwitchPoint).toBe(true);

    draft.switchPoint = {
      scenarioId: "example-rise",
      strategyAId: "A",
      strategyBId: "B",
      purchaseDate: "2027-03-30",
      lowerPrice: "2100",
      upperPrice: "2500",
    };
    const usable = assembleRunInput(draft, 3);
    expect(usable.input.switchPoint).not.toBeNull();
    expect(usable.droppedSwitchPoint).toBe(false);
  });
});

describe("mergeGeneratedStrategies", () => {
  it("替换上一次生成的候选，保留手工方案与已有勾选", () => {
    const current = [
      strategy({ id: "manual", name: "手工方案" }),
      strategy({ id: "single-1", name: "旧候选", selected: false }),
    ];
    const candidates = [
      strategy({ id: "single-1", name: "新候选 1" }),
      strategy({ id: "single-2", name: "新候选 2" }),
    ];

    const merged = mergeGeneratedStrategies(current, ["single-1"], candidates);

    expect(merged.strategies.map((item) => item.id)).toEqual(["manual", "single-1", "single-2"]);
    expect(merged.strategies[1]?.selected).toBe(false);
    expect(merged.strategies[2]?.selected).toBe(true);
    expect(merged.generatedIds).toEqual(["single-1", "single-2"]);
  });
});

describe("findStrategyByAction", () => {
  it("按合并同日后的动作匹配样例方案 A 与 B", () => {
    const draft = sampleDraft();
    expect(findStrategyByAction(draft.strategies, CORN_SAMPLE_BASELINE_ACTION)).toBe("A");
    expect(findStrategyByAction(draft.strategies, CORN_SAMPLE_SWITCH_ACTION)).toBe("B");
  });

  it("同一天拆成两批也算同一个动作", () => {
    const strategies = [
      strategy({
        id: "split-same-day",
        batches: [
          { date: "2027-03-01", tons: "2000" },
          { date: "2027-03-01", tons: "5000" },
        ],
      }),
    ];
    expect(findStrategyByAction(strategies, CORN_SAMPLE_BASELINE_ACTION)).toBe("split-same-day");
  });

  it("动作不同就返回 null", () => {
    const strategies = [
      strategy({
        id: "hedged",
        batches: [{ date: "2027-03-01", tons: "7000" }],
        targetHedgeTons: "3500",
      }),
    ];
    expect(findStrategyByAction(strategies, CORN_SAMPLE_BASELINE_ACTION)).toBeNull();
  });
});

describe("缺价与参与状态", () => {
  it("列出方案用到的采购日在哪些情景缺价", () => {
    const draft = sampleDraft();
    const scenario = draft.scenarios[0] as SimulationDraft["scenarios"][number];
    const stripped = {
      ...scenario,
      futureSpotPrices: [{ date: "2027-03-30", price: null }],
    };
    const missing = missingSpotPrices(
      draft.strategies[1] as SimulationStrategy,
      [stripped],
      "2027-03-01",
    );
    expect(missing).toEqual([{ date: "2027-03-30", scenarioNames: ["上涨"] }]);
  });

  it("起点价格由初始状态提供，不算缺价", () => {
    const draft = sampleDraft();
    const scenario = draft.scenarios[0] as SimulationDraft["scenarios"][number];
    const stripped = { ...scenario, futureSpotPrices: [] };
    expect(
      missingSpotPrices(draft.strategies[0] as SimulationStrategy, [stripped], "2027-03-01"),
    ).toEqual([]);
  });

  it("未勾选优先于其他参与状态原因", () => {
    const draft = sampleDraft();
    const unselected = {
      ...(draft.strategies[1] as SimulationStrategy),
      selected: false,
      batches: [{ date: "2027-05-01", tons: "3500" }],
    };
    expect(participationReason(unselected, draft)).toBe("未勾选参与比较");
  });

  it("采购日在起始日前时优先报告起始日约束", () => {
    const draft = sampleDraft();
    const candidate = {
      ...(draft.strategies[1] as SimulationStrategy),
      batches: [{ date: "2027-02-28", tons: "3500" }],
    };
    draft.scenarios[0] = {
      ...(draft.scenarios[0] as SimulationDraft["scenarios"][number]),
      futureSpotPrices: [{ date: "2027-02-28", price: null }],
    };

    expect(participationReason(candidate, draft)).toBe(
      "采购日 2027-02-28 早于推演起始日 2027-03-01",
    );
  });

  it("采购日晚于交付截止时优先报告交付约束", () => {
    const draft = sampleDraft();
    draft.initialState.deliveryDeadline = "2027-03-15";
    draft.scenarios[0] = {
      ...(draft.scenarios[0] as SimulationDraft["scenarios"][number]),
      futureSpotPrices: [{ date: "2027-03-30", price: null }],
    };

    expect(participationReason(draft.strategies[1] as SimulationStrategy, draft)).toBe(
      "采购日 2027-03-30 晚于交付截止日 2027-03-15",
    );
  });

  it("合法日期仍按情景报告缺价", () => {
    const draft = sampleDraft();
    draft.scenarios[0] = {
      ...(draft.scenarios[0] as SimulationDraft["scenarios"][number]),
      futureSpotPrices: [{ date: "2027-03-30", price: null }],
    };

    expect(participationReason(draft.strategies[1] as SimulationStrategy, draft)).toBe(
      "缺少 2027-03-30 采购价（上涨）",
    );
  });

  it("空日期、非正吨数和缺少单侧边界不会误报越期", () => {
    const draft = sampleDraft();
    draft.initialState.deliveryDeadline = "";
    const candidate = {
      ...(draft.strategies[1] as SimulationStrategy),
      batches: [
        { date: "", tons: "3500" },
        { date: "2027-02-28", tons: "0" },
      ],
    };
    expect(participationReason(candidate, draft)).toBeNull();

    draft.initialState.startDate = "";
    draft.initialState.deliveryDeadline = "2027-04-30";
    const afterDeadline = {
      ...candidate,
      batches: [{ date: "2027-05-01", tons: "3500" }],
    };
    expect(participationReason(afterDeadline, draft)).toBe(
      "采购日 2027-05-01 晚于交付截止日 2027-04-30",
    );

    const malformedDate = {
      ...candidate,
      batches: [{ date: "2027-99-99", tons: "3500" }],
    };
    expect(participationReason(malformedDate, draft)).toBe(
      "采购日 2027-99-99 晚于交付截止日 2027-04-30",
    );
  });
});

describe("失败原因与对照差文案", () => {
  it("有效项按对照状态给出毛利差或原因", () => {
    const comparable = {
      strategyId: "B",
      status: "valid" as const,
      issues: [],
      rank: 2,
      breakdown: null,
      baselineStatus: "comparable" as const,
      baselineDelta: "-840000.00",
      baselineIssues: [],
    };
    expect(baselineDeltaText(comparable)).toBe("较对照 -840,000 元");
    expect(
      baselineDeltaText({
        ...comparable,
        baselineStatus: "baseline_unavailable",
        baselineDelta: null,
        baselineIssues: [
          {
            reason: "missing_price",
            field: "scenario.future_spot_prices",
            date: "2027-03-30",
            strategyId: "A",
            scenarioId: "rise",
            message: "缺少 2027-03-30 的采购参考价",
          },
        ],
      }),
    ).toBe("对照不可算：缺少 2027-03-30 的采购参考价（scenario.future_spot_prices · 2027-03-30）");
    expect(
      baselineDeltaText({
        ...comparable,
        baselineStatus: "not_selected",
        baselineDelta: null,
      }),
    ).toBe("未选对照");
  });

  it("无效项给出失败原因，有效项没有失败原因", () => {
    const invalid = {
      strategyId: "C",
      status: "constraint_violation" as const,
      issues: [
        {
          reason: "purchase_date_out_of_range",
          field: "strategy.purchase_batches",
          date: "2027-05-01",
          strategyId: "C",
          scenarioId: "rise",
          message: "采购批次日期超出起始日至交付截止日",
        },
      ],
      rank: null,
      breakdown: null,
      baselineStatus: "not_selected" as const,
      baselineDelta: null,
      baselineIssues: [],
    };
    expect(failureText(invalid)).toBe(
      "采购批次日期超出起始日至交付截止日（strategy.purchase_batches · 2027-05-01）",
    );
    expect(failureText({ ...invalid, status: "valid", issues: [] })).toBe("");

    const missing = {
      ...invalid,
      status: "missing_or_invalid_input" as const,
      issues: [
        {
          reason: "missing_price",
          field: "scenario.future_spot_prices",
          date: "2031-03-15",
          strategyId: "C",
          scenarioId: "rise",
          message: "缺少 2031-03-15 的采购参考价",
        },
      ],
    };
    expect(failureText(missing)).toBe(
      "缺少 2031-03-15 的采购参考价（scenario.future_spot_prices · 2031-03-15）",
    );
  });
});

describe("开始下一案例", () => {
  it("返回独立的空草稿、空档位并从草稿 v1 开始", () => {
    const first = createFreshSimulationCase();
    first.draft.initialState.saleTons = "1000";
    first.tierInput.purchaseDates = "2031-03-01";

    const next = createFreshSimulationCase();
    expect(next.draftRevision).toBe(1);
    expect(next.draft.initialState.saleTons).toBe("");
    expect(next.draft.scenarios).toEqual([]);
    expect(next.draft.strategies).toEqual([]);
    expect(next.draft.baselineStrategyId).toBeNull();
    expect(next.draft.switchPoint).toBeNull();
    expect(next.tierInput.purchaseDates).toBe("");
  });
});

describe("结果版本提示", () => {
  it("明确区分尚无结果、当前结果和过期结果", () => {
    expect(runRevisionText(null, 1)).toBe("当前草稿 v1 · 尚无结果");
    expect(runRevisionText(4, 4)).toBe("当前草稿 v4 · 结果来自 v4");
    expect(runRevisionText(4, 5)).toBe("当前草稿 v5 · 结果来自 v4 · 结果已过期");
  });
});

describe("运行记录的版本与顺序", () => {
  const input = assembleRunInput(sampleDraft(), 4).input;

  it("较早请求的响应不会覆盖较新的结果", () => {
    let records: SimulationRunRecord[] = [];
    records = appendRunRecord(records, 1, input);
    records = appendRunRecord(records, 2, input);
    expect(selectLatestRun(records)?.seq).toBe(2);

    // 新请求先返回，旧请求后返回：展示的仍是新请求的结果。
    const newer = { runId: "run_new" } as SimulationRunOutcome;
    const older = { runId: "run_old" } as SimulationRunOutcome;
    records = applyRunResult(records, 2, newer);
    records = applyRunResult(records, 1, older);

    expect(selectResultRun(records)?.result?.runId).toBe("run_new");
    expect(records.find((item) => item.seq === 1)?.result?.runId).toBe("run_old");
  });

  it("最新提交还在运行或失败时，展示中的结果算上一版本", () => {
    let records: SimulationRunRecord[] = [];
    records = appendRunRecord(records, 1, input);
    records = applyRunResult(records, 1, { runId: "run_1" } as SimulationRunOutcome);

    expect(describeRunFreshness(selectResultRun(records), selectLatestRun(records), 4)).toBe(
      "current",
    );

    records = appendRunRecord(records, 2, input);
    expect(describeRunFreshness(selectResultRun(records), selectLatestRun(records), 4)).toBe(
      "stale",
    );

    records = applyRunError(records, 2, "推演请求已取消或超时");
    expect(selectLatestRun(records)?.status).toBe("error");
    expect(selectResultRun(records)?.seq).toBe(1);
    expect(describeRunFreshness(selectResultRun(records), selectLatestRun(records), 4)).toBe(
      "stale",
    );
  });

  it("草稿版本变了就算上一版本，没有结果时是 none", () => {
    let records: SimulationRunRecord[] = [];
    records = appendRunRecord(records, 1, input);
    records = applyRunResult(records, 1, { runId: "run_1" } as SimulationRunOutcome);

    expect(describeRunFreshness(selectResultRun(records), selectLatestRun(records), 5)).toBe(
      "stale",
    );
    expect(describeRunFreshness(null, selectLatestRun(records), 5)).toBe("none");
  });

  it("同版本复算沿用快照与规则版本", () => {
    let records: SimulationRunRecord[] = [];
    records = appendRunRecord(records, 1, input);
    const outcome = {
      runId: "run_1",
      ruleVersion: "corn_basis_sale_v1",
      schemaVersion: 1,
      submitted: { ...input, draftRevision: 4, ruleVersion: "corn_basis_sale_v1" },
      strategyAliases: {},
      scenarios: [],
      summaries: [],
      switchPoint: null,
    } as SimulationRunOutcome;
    records = applyRunResult(records, 1, outcome);

    const replay = buildReplayInput(records[0] as SimulationRunRecord);
    expect(replay?.ruleVersion).toBe("corn_basis_sale_v1");
    expect(replay?.draftRevision).toBe(4);
    expect(buildReplayInput(appendRunRecord([], 9, input)[0] as SimulationRunRecord)).toBeNull();
  });
});

describe("summarizeSwitchPoint", () => {
  const nameOf = (id: string) => (id === "A" ? "立即采购" : "分批采购");
  const base: SimulationSwitchPointOutcome = {
    status: "crossing",
    scenarioId: "rise",
    strategyAId: "A",
    strategyBId: "B",
    purchaseDate: "2027-03-30",
    lowerPrice: "2100.00",
    upperPrice: "2500.00",
    tiePrice: null,
    adjacentBelowPrice: null,
    adjacentAbovePrice: null,
    belowStrategyId: "B",
    aboveStrategyId: "A",
    dominantStrategyId: null,
    issues: [],
  };

  it("区间内有交点时给出临界价与两侧占优方案", () => {
    const summary = summarizeSwitchPoint({ ...base, tiePrice: "2230.00" }, nameOf);
    expect(summary.available).toBe(true);
    expect(summary.headline).toBe("采购价 2,230.00 元/吨 时两方案毛利相同");
    expect(summary.details).toEqual([
      "低于 2,230.00 元/吨 时「分批采购」占优",
      "高于 2,230.00 元/吨 时「立即采购」占优",
    ]);
  });

  it("临界价不能用分表示时报出相邻可输入价", () => {
    const summary = summarizeSwitchPoint(
      { ...base, adjacentBelowPrice: "2230.00", adjacentAbovePrice: "2230.01" },
      nameOf,
    );
    expect(summary.headline).toBe("临界价落在 2,230.00 与 2,230.01 元/吨 之间，不能用分表示");
    expect(summary.details).toEqual([
      "2,230.00 元/吨 时「分批采购」占优",
      "2,230.01 元/吨 时「立即采购」占优",
    ]);
  });

  it("端点持平、始终持平与始终占优各有结论", () => {
    expect(
      summarizeSwitchPoint({ ...base, status: "boundary_tie", tiePrice: "2230.00" }, nameOf)
        .headline,
    ).toBe("区间边界 2,230.00 元/吨 处两方案毛利相同");
    expect(
      summarizeSwitchPoint(
        { ...base, status: "always_tied", belowStrategyId: null, aboveStrategyId: null },
        nameOf,
      ).headline,
    ).toBe("区间 2,100.00–2,500.00 元/吨 内两方案毛利始终相同");
    expect(
      summarizeSwitchPoint(
        {
          ...base,
          status: "no_crossing",
          belowStrategyId: null,
          aboveStrategyId: null,
          dominantStrategyId: "A",
        },
        nameOf,
      ).headline,
    ).toBe("区间 2,100.00–2,500.00 元/吨 内「立即采购」始终占优");
  });

  it("无法分析时列出所缺的字段", () => {
    const summary = summarizeSwitchPoint(
      {
        ...base,
        status: "unavailable",
        belowStrategyId: null,
        aboveStrategyId: null,
        issues: [
          {
            reason: "missing_price",
            field: "scenario.future_spot_prices",
            date: "2027-03-30",
            strategyId: "B",
            scenarioId: "rise",
            message: "缺少 2027-03-30 的采购参考价",
          },
        ],
      },
      nameOf,
    );
    expect(summary.available).toBe(false);
    expect(summary.headline).toBe("无法分析切换点");
    expect(summary.details).toEqual([
      "缺少 2027-03-30 的采购参考价（scenario.future_spot_prices · 2027-03-30）",
    ]);
  });
});
