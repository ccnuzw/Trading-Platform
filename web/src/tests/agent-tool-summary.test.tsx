import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";

import type { AgentToolResult } from "@/api/workbench-agent";
import {
  AgentLoadingStatus,
  AgentToolSummaryCard,
} from "@/components/simulation/agent-tool-summary";

function renderTool(tool: AgentToolResult): string {
  return renderToStaticMarkup(<AgentToolSummaryCard tool={tool} />);
}

describe("AgentToolSummaryCard", () => {
  it("renders market quote source, status, and price without raw JSON", () => {
    const html = renderTool({
      name: "query_market_quotes",
      status: "ok",
      durationMs: 5,
      changes: [],
      summary: {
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
      },
    });

    expect(html).toContain("本地行情");
    expect(html).toContain("可用");
    expect(html).toContain("2380.00");
    expect(html).not.toContain("{&quot;");
  });

  it("renders run identifiers and scenario strategy results", () => {
    const html = renderTool({
      name: "run_simulation",
      status: "ok",
      durationMs: 8,
      changes: ["future_spot 2400"],
      runId: "run-2",
      ruleVersion: "corn_basis_sale_v1",
      summary: {
        kind: "run",
        runId: "run-2",
        baseRunId: "run-1",
        draftRevision: 9,
        ruleVersion: "corn_basis_sale_v1",
        changes: ["future_spot 2400"],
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
                strategyId: "broken",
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
          adjacentBelowPrice: null,
          adjacentAbovePrice: null,
          belowStrategyId: "baseline",
          aboveStrategyId: "hedged",
          dominantStrategyId: null,
          failureReasons: [],
        },
      },
    });

    expect(html).toContain("run-2");
    expect(html).toContain("run-1");
    expect(html).toContain("draft_revision");
    expect(html).toContain("corn_basis_sale_v1");
    expect(html).toContain("排名 1");
    expect(html).toContain("预计毛利 1090000.00 元");
    expect(html).toContain("对照差 25000.00 元");
    expect(html).toContain("切换点：区间内存在切换点");
    expect(html).toContain("持平价 2230.00 元/吨");
    expect(html).toContain("低价侧：baseline");
    expect(html).toContain("高价侧：hedged");
    expect(html).toContain("缺少采购价");
  });

  it("renders an independent accessible loading announcement", () => {
    const loadingHtml = renderToStaticMarkup(<AgentLoadingStatus loading />);
    expect(loadingHtml).toContain('role="status"');
    expect(loadingHtml).toContain('aria-live="polite"');
    expect(loadingHtml).toContain('aria-busy="true"');
    expect(loadingHtml).toContain("Agent 正在分析当前问题");

    const idleHtml = renderToStaticMarkup(<AgentLoadingStatus loading={false} />);
    expect(idleHtml).toContain('role="status"');
    expect(idleHtml).toContain('aria-busy="false"');
  });

  it("renders a safe fallback for unknown payload summaries", () => {
    const html = renderTool({
      name: "future_tool",
      status: "ok",
      durationMs: 1,
      changes: [],
      summary: { kind: "unknown", message: "暂不支持展示此工具的结构化结果。" },
    });

    expect(html).toContain("暂不支持展示此工具的结构化结果。");
  });
});
