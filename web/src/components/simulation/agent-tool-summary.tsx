import type {
  AgentScenarioSummary,
  AgentToolResult,
  AgentToolSummary,
} from "@/api/workbench-agent";
import { StatusChip } from "@/components/simulation/field";

function valueOrDash(value: string | number | undefined): string {
  return value === undefined || value === "" ? "—" : String(value);
}

function quoteStatusLabel(status: string): string {
  switch (status) {
    case "available":
      return "可用";
    case "stale":
      return "已过期";
    case "missing":
      return "缺价";
    case "unmappable":
      return "无法映射";
    default:
      return status || "未知";
  }
}

function entryStatusLabel(status: string): string {
  switch (status) {
    case "valid":
      return "可计算";
    case "constraint_violation":
      return "违反约束";
    case "missing_or_invalid_input":
      return "输入缺失或无效";
    default:
      return status || "未知";
  }
}

function ScenarioResults({ scenarios }: { scenarios: AgentScenarioSummary[] }) {
  if (scenarios.length === 0) {
    return <p className="text-xs text-muted-foreground">没有可展示的情景结果。</p>;
  }

  return (
    <div className="space-y-2">
      {scenarios.map((scenario, scenarioIndex) => (
        <section
          key={`${scenario.scenarioId}-${scenarioIndex}`}
          className="rounded-md bg-muted/35 px-2.5 py-2"
        >
          <p className="text-xs font-medium">情景：{scenario.scenarioId || "未命名"}</p>
          {scenario.entries.length === 0 ? (
            <p className="mt-1 text-xs text-muted-foreground">没有方案结果。</p>
          ) : (
            <ul className="mt-1.5 space-y-1.5">
              {scenario.entries.map((entry, entryIndex) => (
                <li
                  key={`${entry.strategyId}-${entryIndex}`}
                  className="flex flex-wrap items-start gap-x-2 gap-y-1 text-xs"
                >
                  <span className="font-medium">方案 {entry.strategyId || "未命名"}</span>
                  <span>{entryStatusLabel(entry.status)}</span>
                  {entry.rank !== null && <span className="tabular-nums">排名 {entry.rank}</span>}
                  {entry.grossProfit !== null && (
                    <span className="tabular-nums">预计毛利 {entry.grossProfit} 元</span>
                  )}
                  {entry.baselineDelta !== null && (
                    <span className="tabular-nums">对照差 {entry.baselineDelta} 元</span>
                  )}
                  {entry.grossProfit === null && entry.failureReasons.length > 0 && (
                    <span className="basis-full text-muted-foreground">
                      失败原因：{entry.failureReasons.join("；")}
                    </span>
                  )}
                  {entry.grossProfit === null && entry.failureReasons.length === 0 && (
                    <span className="basis-full text-muted-foreground">未提供失败原因。</span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
    </div>
  );
}

function switchPointStatusLabel(status: string): string {
  switch (status) {
    case "crossing":
      return "区间内存在切换点";
    case "boundary_tie":
      return "边界持平";
    case "always_tied":
      return "区间内始终持平";
    case "no_crossing":
      return "区间内无切换点";
    case "unavailable":
      return "无法分析";
    default:
      return status || "未知";
  }
}

function SummaryContent({ summary }: { summary: AgentToolSummary }) {
  switch (summary.kind) {
    case "context":
      return (
        <div className="space-y-2">
          <dl className="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-2">
            <div>
              <dt className="inline text-muted-foreground">draft_revision：</dt>
              <dd className="inline tabular-nums">{valueOrDash(summary.draftRevision)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">run_id：</dt>
              <dd className="inline break-all">{valueOrDash(summary.runId)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">rule_version：</dt>
              <dd className="inline break-all">{valueOrDash(summary.ruleVersion)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">输入摘要：</dt>
              <dd className="inline tabular-nums">
                {summary.scenarioCount} 个情景 · {summary.strategyCount} 个方案
              </dd>
            </div>
          </dl>
          {summary.scenarios.length > 0 && <ScenarioResults scenarios={summary.scenarios} />}
        </div>
      );

    case "market_quotes":
      return (
        <div className="space-y-2">
          <p className="text-xs">
            来源：{summary.sourceName || summary.dataSourceId || "未知来源"}
            {summary.businessDate ? ` · 业务日 ${summary.businessDate}` : ""}
            {summary.asOf ? ` · 截至 ${summary.asOf}` : ""}
          </p>
          {summary.quotes.length === 0 ? (
            <p className="text-xs text-muted-foreground">没有可展示的报价。</p>
          ) : (
            <ul className="space-y-1.5">
              {summary.quotes.map((quote, index) => (
                <li
                  key={`${quote.instrument}-${index}`}
                  className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-md bg-muted/35 px-2.5 py-2 text-xs"
                >
                  <span className="font-medium">{quote.instrument || "未命名标的"}</span>
                  <span>{quoteStatusLabel(quote.status)}</span>
                  <span className="tabular-nums">
                    价格 {quote.amount ? `${quote.amount} ${quote.unit || ""}`.trim() : "—"}
                  </span>
                  {quote.message && (
                    <span className="basis-full text-muted-foreground">{quote.message}</span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      );

    case "proposal":
      return (
        <div className="space-y-1.5 text-xs">
          <p>
            proposal_ref：<span className="break-all">{valueOrDash(summary.proposalRef)}</span>
          </p>
          <p>
            base_run_id：<span className="break-all">{valueOrDash(summary.baseRunId)}</span>
          </p>
          <p className="tabular-nums">draft_revision：{valueOrDash(summary.draftRevision)}</p>
          <p className="text-muted-foreground">
            变化：{summary.changes.length > 0 ? summary.changes.join("；") : "未提供变化摘要"}
          </p>
        </div>
      );

    case "run":
      return (
        <div className="space-y-2">
          <dl className="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-2">
            <div>
              <dt className="inline text-muted-foreground">run_id：</dt>
              <dd className="inline break-all">{valueOrDash(summary.runId)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">base_run_id：</dt>
              <dd className="inline break-all">{valueOrDash(summary.baseRunId)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">draft_revision：</dt>
              <dd className="inline tabular-nums">{valueOrDash(summary.draftRevision)}</dd>
            </div>
            <div>
              <dt className="inline text-muted-foreground">rule_version：</dt>
              <dd className="inline break-all">{valueOrDash(summary.ruleVersion)}</dd>
            </div>
          </dl>
          {summary.changes.length > 0 && (
            <p className="text-xs text-muted-foreground">变化：{summary.changes.join("；")}</p>
          )}
          <ScenarioResults scenarios={summary.scenarios} />
          {summary.switchPoint !== null && (
            <section className="rounded-md bg-muted/35 px-2.5 py-2 text-xs">
              <p className="font-medium">
                切换点：{switchPointStatusLabel(summary.switchPoint.status)}
              </p>
              <p className="mt-1 text-muted-foreground">
                情景 {summary.switchPoint.scenarioId || "—"} · 方案{" "}
                {summary.switchPoint.strategyAId || "—"}与 {summary.switchPoint.strategyBId || "—"}
              </p>
              {(summary.switchPoint.lowerPrice || summary.switchPoint.upperPrice) && (
                <p className="mt-1 tabular-nums">
                  区间 {summary.switchPoint.lowerPrice || "—"}–
                  {summary.switchPoint.upperPrice || "—"} 元/吨
                  {summary.switchPoint.purchaseDate ? ` · ${summary.switchPoint.purchaseDate}` : ""}
                </p>
              )}
              {summary.switchPoint.tiePrice && (
                <p className="mt-1 tabular-nums">持平价 {summary.switchPoint.tiePrice} 元/吨</p>
              )}
              {summary.switchPoint.adjacentBelowPrice && summary.switchPoint.adjacentAbovePrice && (
                <p className="mt-1 tabular-nums">
                  相邻可输入价 {summary.switchPoint.adjacentBelowPrice} /{" "}
                  {summary.switchPoint.adjacentAbovePrice} 元/吨
                </p>
              )}
              {summary.switchPoint.dominantStrategyId && (
                <p className="mt-1">区间内占优：方案 {summary.switchPoint.dominantStrategyId}</p>
              )}
              {(summary.switchPoint.belowStrategyId || summary.switchPoint.aboveStrategyId) && (
                <p className="mt-1">
                  低价侧：{summary.switchPoint.belowStrategyId || "—"} · 高价侧：
                  {summary.switchPoint.aboveStrategyId || "—"}
                </p>
              )}
              {summary.switchPoint.failureReasons.length > 0 && (
                <p className="mt-1 text-muted-foreground">
                  失败原因：{summary.switchPoint.failureReasons.join("；")}
                </p>
              )}
            </section>
          )}
        </div>
      );

    case "unknown":
      return <p className="text-xs text-muted-foreground">{summary.message}</p>;
  }
}

/** Agent 请求加载态的独立可访问状态播报。 */
export function AgentLoadingStatus({ loading }: { loading: boolean }) {
  return (
    <div
      role="status"
      aria-live="polite"
      aria-busy={loading}
      className="min-h-4 text-xs text-muted-foreground"
    >
      {loading ? "Agent 正在分析当前问题…" : ""}
    </div>
  );
}

/** 展示单次 Agent 工具调用的结构化摘要，不暴露原始 JSON payload。 */
export function AgentToolSummaryCard({ tool }: { tool: AgentToolResult }) {
  return (
    <div className="rounded-lg border border-border p-3 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <p className="font-medium">{tool.name}</p>
        <StatusChip
          label={tool.status === "ok" ? "成功" : "失败"}
          tone={tool.status === "ok" ? "success" : "danger"}
        />
        <span className="text-xs tabular-nums text-muted-foreground">{tool.durationMs} ms</span>
      </div>
      {tool.status === "error" && (
        <p className="mt-2 text-xs text-destructive">
          {tool.error || "工具执行失败，未提供原因。"}
        </p>
      )}
      {tool.status === "ok" && (
        <div className="mt-2">
          <SummaryContent summary={tool.summary} />
        </div>
      )}
    </div>
  );
}
