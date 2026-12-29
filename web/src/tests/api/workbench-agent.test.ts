import { afterEach, describe, expect, it } from "bun:test";
import { ApiError } from "@/utils/api-error";
import {
  askWorkbenchAgent,
  summarizeToolData,
  WorkbenchAgentRequestError,
} from "@/api/workbench-agent";
import { cornSampleDraft } from "@/lib/simulation-sample";
import { assembleRunInput } from "@/lib/simulation";
import { http } from "@/utils/requests";

const originalPost = http.post.bind(http);
afterEach(() => {
  http.post = originalPost;
});

describe("summarizeToolData", () => {
  it("summarizes simulation context metadata and selected-run results", () => {
    expect(
      summarizeToolData("get_simulation_context", {
        draft_revision: 6,
        run_id: "run-context",
        rule_version: "corn_basis_sale_v1",
        scenario_results: [
          {
            scenario_id: "rise",
            entries: [
              {
                strategy_id: "baseline",
                status: "valid",
                rank: 1,
                breakdown: { gross_profit: "80000.00" },
              },
            ],
          },
        ],
      }),
    ).toMatchObject({
      kind: "context",
      draftRevision: 6,
      runId: "run-context",
      ruleVersion: "corn_basis_sale_v1",
      scenarioCount: 1,
      scenarios: [
        {
          scenarioId: "rise",
          entries: [
            {
              strategyId: "baseline",
              status: "valid",
              rank: 1,
              grossProfit: "80000.00",
            },
          ],
        },
      ],
    });
  });

  it("summarizes market source, status, and price", () => {
    expect(
      summarizeToolData("query_market_quotes", {
        quote_ref: "quote-1",
        result: {
          data_source_id: "local",
          source_name: "本地行情",
          business_date: "2027-03-01",
          quotes: [
            {
              instrument: "corn",
              status: "available",
              amount: "2380.00",
              unit: "元/吨",
            },
          ],
        },
      }),
    ).toEqual({
      kind: "market_quotes",
      dataSourceId: "local",
      sourceName: "本地行情",
      businessDate: "2027-03-01",
      asOf: "",
      quotes: [
        {
          instrument: "corn",
          status: "available",
          amount: "2380.00",
          unit: "元/吨",
          message: "",
        },
      ],
    });
  });

  it("summarizes proposal metadata and changes", () => {
    expect(
      summarizeToolData("propose_simulation_changes", {
        proposal_ref: "proposal-1",
        base_run_id: "run-base",
        draft_revision: 7,
        changes: ["future_spot 2400"],
      }),
    ).toMatchObject({
      kind: "proposal",
      proposalRef: "proposal-1",
      baseRunId: "run-base",
      draftRevision: 7,
      changes: ["future_spot 2400"],
    });
  });

  it("summarizes run metadata, baseline delta, switch point, and failure reasons", () => {
    expect(
      summarizeToolData("run_simulation", {
        run_id: "run-2",
        base_run_id: "run-1",
        draft_revision: 8,
        rule_version: "corn_basis_sale_v1",
        result: {
          scenario_results: [
            {
              scenario_id: "rise",
              entries: [
                {
                  strategy_id: "hedged",
                  status: "valid",
                  rank: 1,
                  breakdown: { gross_profit: "1090000.00" },
                  baseline_delta: "25000.00",
                },
                {
                  strategy_id: "invalid",
                  status: "missing_or_invalid_input",
                  issues: [{ message: "缺少采购价" }],
                },
              ],
            },
          ],
          switch_point_result: {
            status: "crossing",
            scenario_id: "rise",
            strategy_a_id: "hedged",
            strategy_b_id: "baseline",
            purchase_date: "2027-03-30",
            lower_price: "2100.00",
            upper_price: "2500.00",
            tie_price: "2230.00",
            below_strategy_id: "baseline",
            above_strategy_id: "hedged",
          },
        },
      }),
    ).toMatchObject({
      kind: "run",
      runId: "run-2",
      baseRunId: "run-1",
      draftRevision: 8,
      ruleVersion: "corn_basis_sale_v1",
      scenarios: [
        {
          scenarioId: "rise",
          entries: [
            {
              strategyId: "hedged",
              status: "valid",
              rank: 1,
              grossProfit: "1090000.00",
              baselineDelta: "25000.00",
              failureReasons: [],
            },
            {
              strategyId: "invalid",
              status: "missing_or_invalid_input",
              rank: null,
              grossProfit: null,
              baselineDelta: null,
              failureReasons: ["缺少采购价"],
            },
          ],
        },
      ],
      switchPoint: {
        status: "crossing",
        scenarioId: "rise",
        strategyAId: "hedged",
        strategyBId: "baseline",
        purchaseDate: "2027-03-30",
        lowerPrice: "2100.00",
        upperPrice: "2500.00",
        tiePrice: "2230.00",
        belowStrategyId: "baseline",
        aboveStrategyId: "hedged",
      },
    });
  });

  it("keeps switch point failure reasons without inventing values", () => {
    expect(
      summarizeToolData("run_simulation", {
        run_id: "run-3",
        result: {
          switch_point_result: {
            status: "unavailable",
            scenario_id: "rise",
            strategy_a_id: "a",
            strategy_b_id: "b",
            issues: [{ message: "切换点所需采购价缺失" }],
          },
        },
      }),
    ).toMatchObject({
      kind: "run",
      switchPoint: {
        status: "unavailable",
        tiePrice: null,
        dominantStrategyId: null,
        failureReasons: ["切换点所需采购价缺失"],
      },
    });
  });

  it("safely degrades unknown or malformed payloads", () => {
    expect(summarizeToolData("run_simulation", "bad")).toEqual({
      kind: "unknown",
      message: "工具返回了无法识别的结果结构。",
    });
    expect(summarizeToolData("run_simulation", {})).toEqual({
      kind: "unknown",
      message: "推演工具返回了无法识别的结果结构。",
    });
    expect(summarizeToolData("future_tool", { nested: true })).toEqual({
      kind: "unknown",
      message: "暂不支持展示此工具的结构化结果。",
    });
  });
});

describe("askWorkbenchAgent", () => {
  it("includes snapshot_id for selected runs", async () => {
    let body: unknown;
    http.post = (async (_url: string, data?: unknown) => {
      body = data;
      return { data: { code: 0, msg: "ok", data: { answer: "ok", model: "m", tools: [] } } };
    }) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    const selectedRun = {
      runId: "run-1",
      snapshotId: "snapshot-1",
      ruleVersion: "corn_basis_sale_v1",
      schemaVersion: 1,
      submitted: input,
      strategyAliases: {},
      scenarios: [],
      summaries: [],
      switchPoint: null,
    };

    await askWorkbenchAgent("分析", input, 4, selectedRun);

    expect(body).toMatchObject({
      selected_run: {
        run_id: "run-1",
        snapshot_id: "snapshot-1",
        snapshot: { rule_version: "corn_basis_sale_v1" },
      },
    });
  });

  it("sends Agent price business dates for all three price positions", async () => {
    let body: unknown;
    http.post = (async (_url: string, data?: unknown) => {
      body = data;
      return { data: { code: 0, msg: "ok", data: { answer: "ok", model: "m", tools: [] } } };
    }) as typeof http.post;
    const draft = cornSampleDraft();
    draft.initialState.startDate = "2027-03-01";
    draft.initialState.spotStart = { amount: "2390", usage: "reference", source: "agent" };
    const scenario = draft.scenarios[0]!;
    scenario.pricingDate = "2027-03-30";
    scenario.futureSpotPrices = [
      { date: "2027-04-02", price: { amount: "2480", usage: "assumption", source: "agent" } },
    ];
    scenario.pricingFutures = { amount: "2460", usage: "assumption", source: "agent" };
    draft.scenarios = [scenario];
    const input = assembleRunInput(draft, 4).input;

    await askWorkbenchAgent("分析", input, 4, null);

    expect(body).toMatchObject({
      draft: {
        initial_state: {
          spot_start: { source: "agent", business_date: "2027-03-01" },
        },
        scenarios: [
          {
            future_spot_prices: {
              "2027-04-02": { source: "agent", business_date: "2027-04-02" },
            },
            pricing_futures: { source: "agent", business_date: "2027-03-30" },
          },
        ],
      },
    });
  });

  it("rejects a selected run without snapshot_id before sending the HTTP request", async () => {
    let requestCount = 0;
    http.post = (async () => {
      requestCount += 1;
      return { data: { code: 0, msg: "ok", data: { answer: "ok", model: "m", tools: [] } } };
    }) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    const selectedRun = {
      runId: "run-1",
      snapshotId: "",
      ruleVersion: "corn_basis_sale_v1",
      schemaVersion: 1,
      submitted: input,
      strategyAliases: {},
      scenarios: [],
      summaries: [],
      switchPoint: null,
    };

    await expect(askWorkbenchAgent("分析", input, 4, selectedRun)).rejects.toThrow(
      "所选运行缺少快照指纹，请重新运行推演后再询问 Agent",
    );
    expect(requestCount).toBe(0);
  });

  it("maps run id, rule version, and change summary from structured tool data", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          answer: "ok",
          model: "m",
          tools: [
            {
              name: "run_simulation",
              status: "ok",
              duration_ms: 2,
              data: {
                run_id: "run-1",
                rule_version: "corn_basis_sale_v1",
                changes: ["future_spot 2400"],
              },
            },
          ],
        },
      },
    })) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    const result = await askWorkbenchAgent("分析", input, 4, null);
    expect(result.tools[0]?.runId).toBe("run-1");
    expect(result.tools[0]?.ruleVersion).toBe("corn_basis_sale_v1");
    expect(result.tools[0]?.changes).toEqual(["future_spot 2400"]);
  });

  it("retains tool failure and omits malformed reference metadata", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          tools: [
            { name: "query_market_quotes", status: "error", error: "上游不可用", data: "bad" },
          ],
        },
      },
    })) as typeof http.post;
    const result = await askWorkbenchAgent(
      "查行情",
      assembleRunInput(cornSampleDraft(), 1).input,
      1,
      null,
    );
    expect(result.tools[0]?.status).toBe("error");
    expect(result.tools[0]?.error).toBe("上游不可用");
    expect(result.tools[0]?.runId).toBeUndefined();
  });

  it("maps conflict tool failures without dropping the backend error message", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          tools: [
            {
              name: "run_simulation",
              status: "error",
              error: "草稿版本冲突，请刷新后重试",
              error_type: "conflict",
              duration_ms: 4,
            },
          ],
        },
      },
    })) as typeof http.post;
    const result = await askWorkbenchAgent(
      "重新计算",
      assembleRunInput(cornSampleDraft(), 1).input,
      1,
      null,
    );
    expect(result.tools[0]).toMatchObject({
      status: "error",
      errorType: "conflict",
      error: "草稿版本冲突，请刷新后重试",
    });
  });

  it("preserves structured tools attached to a failed HTTP response", async () => {
    http.post = (async () => {
      throw new ApiError(30004, "模型供应商响应超时", 503, "request-1", {
        answer: "",
        model: "m",
        tools: [
          {
            name: "get_simulation_context",
            status: "ok",
            duration_ms: 3,
            data: { rule_version: "corn_basis_sale_v1" },
          },
        ],
      });
    }) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    try {
      await askWorkbenchAgent("分析", input, 4, null);
      throw new Error("expected Agent partial response error");
    } catch (error) {
      expect(error).toBeInstanceOf(WorkbenchAgentRequestError);
      expect((error as WorkbenchAgentRequestError).partialResponse.tools[0]).toMatchObject({
        name: "get_simulation_context",
        status: "ok",
        ruleVersion: "corn_basis_sale_v1",
      });
    }
  });

  it("rejects a draft revision that does not belong to the submitted snapshot", async () => {
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    await expect(askWorkbenchAgent("分析", input, 5, null)).rejects.toThrow(
      "Agent 请求的草稿修订号与输入快照不匹配",
    );
  });
});
