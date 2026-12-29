/**
 * 结果比较区块：运行状态、各情景排名与跨情景毛利范围。
 *
 * 结果来自某一次运行，绑定提交时的草稿版本；草稿继续编辑后仍展示原结果，并标为上一版本。
 */
import { RefreshCwIcon } from "lucide-react";

import type { SimulationRunOutcome, SimulationStrategyEntry } from "@/api/simulation";
import { StatusChip } from "@/components/simulation/field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  baselineDeltaText,
  describeRunFreshness,
  entryStatusLabel,
  formatYuanAmount,
  issueText,
  runRevisionText,
  type RunFreshness,
  type SimulationRunRecord,
} from "@/lib/simulation";

/** 结果比较区块属性。 */
interface ResultSectionProps {
  /** 展示中的运行记录：最新一条有结果的记录。 */
  record: SimulationRunRecord | null;
  /** 最新提交的记录：含进行中与失败。 */
  latest: SimulationRunRecord | null;
  /** 当前草稿版本。 */
  draftRevision: number;
  /** 重新运行回调：提交当前草稿。 */
  onRun: () => void;
  /** 按快照复算回调：沿用原快照与规则版本。 */
  onReplay: () => void;
  /** 当前草稿是否有可运行的情景与方案。 */
  canRun: boolean;
  /** 草稿里存在但因未参与比较而被排除的引用。 */
  excluded: { baseline: boolean; switchPoint: boolean };
}

/**
 * 一个有效组合的结果行。
 *
 * @param props.entry 组合结果
 * @param props.name 方案名称
 * @param props.isBaseline 是否对照方案
 * @param props.rank 名次
 * @returns 结果行
 */
function ValidRow({
  entry,
  name,
  isBaseline,
  rank,
}: {
  entry: SimulationStrategyEntry;
  name: string;
  isBaseline: boolean;
  rank: number | null;
}) {
  return (
    <li className="grid gap-x-3 gap-y-1 rounded-lg border border-border px-2.5 py-2 sm:grid-cols-[4.5rem_minmax(0,1fr)_9.5rem_minmax(0,11rem)] sm:items-center">
      <span className="text-[0.72rem] text-muted-foreground tabular-nums">
        {rank !== null ? `第 ${rank} 名` : "未排名"}
      </span>
      <span className="flex min-w-0 flex-wrap items-center gap-1.5">
        <span className="min-w-0 text-[0.8rem] font-medium">{name}</span>
        {isBaseline && <StatusChip label="对照" />}
      </span>
      <span className="text-[0.85rem] font-medium whitespace-nowrap tabular-nums">
        {formatYuanAmount(entry.breakdown?.grossProfit ?? "")}
        <span className="ml-1 text-[0.72rem] font-normal text-muted-foreground">元</span>
      </span>
      <span className="text-[0.72rem] leading-relaxed text-muted-foreground">
        {baselineDeltaText(entry)}
      </span>
    </li>
  );
}

/**
 * 一个无效组合的结果行：不填零，只给状态与失败原因。
 *
 * @param props.entry 组合结果
 * @param props.name 方案名称
 * @returns 结果行
 */
function InvalidRow({ entry, name }: { entry: SimulationStrategyEntry; name: string }) {
  const tone = entry.status === "constraint_violation" ? "warning" : "danger";
  return (
    <li className="flex flex-col gap-1.5 rounded-lg border border-dashed border-border px-2.5 py-2">
      <span className="flex min-w-0 flex-wrap items-center gap-1.5">
        <span className="min-w-0 text-[0.8rem] font-medium">{name}</span>
        <StatusChip label={entryStatusLabel(entry.status)} tone={tone} />
      </span>
      {entry.issues.length > 0 ? (
        <ul
          className="flex list-disc flex-col gap-0.5 pl-4 text-[0.72rem] leading-relaxed text-foreground"
          aria-label={`${name} 失败原因`}
        >
          {entry.issues.map((issue, index) => (
            <li key={`${issue.reason}-${issue.field}-${issue.date ?? ""}-${index}`}>
              {issueText(issue)}
            </li>
          ))}
        </ul>
      ) : (
        <span className="text-[0.72rem] leading-relaxed text-muted-foreground">未给出原因</span>
      )}
    </li>
  );
}

/**
 * 结果比较区块。
 *
 * @param props 区块属性
 * @returns 排名、范围与运行状态
 */
export function ResultSection({
  record,
  latest,
  draftRevision,
  onRun,
  onReplay,
  canRun,
  excluded,
}: ResultSectionProps) {
  const freshness: RunFreshness = describeRunFreshness(record, latest, draftRevision);
  const outcome: SimulationRunOutcome | null = record?.result ?? null;
  const pending = latest !== null && latest.status === "pending";
  const latestError = latest !== null && latest.status === "error" ? latest.error : null;

  const scenarioName = (id: string) =>
    outcome?.submitted.scenarios.find((item) => item.id === id)?.name || id;
  const strategyName = (id: string) =>
    outcome?.submitted.strategies.find((item) => item.id === id)?.name || id;

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">结果比较</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            每个情景按预计毛利（人民币元）降序排名，同额并列；无效组合不参与排名
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {record !== null && (
            <Button size="sm" variant="outline" onClick={onReplay}>
              <RefreshCwIcon />
              按快照复算
            </Button>
          )}
        </div>
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        {outcome !== null && record !== null && (
          <div className="flex flex-wrap items-center gap-1.5 text-[0.72rem] text-muted-foreground">
            <StatusChip
              label={freshness === "current" ? "结果已同步" : "结果已过期"}
              tone={freshness === "current" ? "success" : "warning"}
            />
            <span className="tabular-nums">
              {runRevisionText(record.draftRevision, draftRevision)}
            </span>
            <span aria-hidden>·</span>
            <span title={outcome.runId}>运行 {outcome.runId.slice(0, 12) || "—"}</span>
            <span aria-hidden>·</span>
            <span>规则 {outcome.ruleVersion || "—"}</span>
            <span aria-hidden>·</span>
            <span>输入格式 v{outcome.schemaVersion}</span>
            {pending && <StatusChip label="正在重新运行" tone="warning" />}
          </div>
        )}

        {freshness === "stale" && (
          <div className="flex flex-col items-start gap-2 rounded-lg bg-status-warning/10 px-3 py-2">
            <p className="text-[0.78rem]">
              结果来自草稿 v{record?.draftRevision}，当前草稿是 v{draftRevision}
              ；当前结果已过期，修改后的输入尚未计算。
            </p>
            <Button size="xs" variant="outline" disabled={!canRun} onClick={onRun}>
              重新运行
            </Button>
          </div>
        )}

        {latestError !== null && (
          <div
            className="flex flex-col items-start gap-2 rounded-lg bg-destructive/5 px-3 py-2"
            role="alert"
          >
            <p className="text-[0.78rem] text-destructive">{latestError}</p>
            <Button size="xs" variant="outline" disabled={!canRun} onClick={onRun}>
              修改输入后重试
            </Button>
          </div>
        )}

        {(excluded.baseline || excluded.switchPoint) && (
          <p className="text-[0.75rem] text-muted-foreground">
            本次未提交：
            {excluded.baseline ? "对照方案" : ""}
            {excluded.baseline && excluded.switchPoint ? "与" : ""}
            {excluded.switchPoint ? "切换点分析" : ""}
            （引用了未参与比较的情景或方案）
          </p>
        )}

        {pending && outcome === null && (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-4 w-32" />
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-16 w-full" />
          </div>
        )}

        {!pending && outcome === null && latestError === null && (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-dashed border-border px-3 py-6">
            <p className="text-[0.85rem]">还没有运行结果</p>
            <p className="text-[0.75rem] text-muted-foreground">
              载入示例或填好初始状态、情景与候选后运行一次。
            </p>
            <Button size="xs" variant="outline" disabled={!canRun} onClick={onRun}>
              运行比较
            </Button>
          </div>
        )}

        {outcome !== null && (
          <>
            <div className="flex flex-col gap-3">
              {outcome.scenarios.map((scenario) => (
                <section key={scenario.scenarioId} className="flex flex-col gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <h4 className="text-[0.85rem] font-medium">
                      {scenarioName(scenario.scenarioId)}
                    </h4>
                    {scenario.bestStrategyIds.length > 1 && (
                      <StatusChip label="并列最优" tone="warning" />
                    )}
                    {scenario.bestStrategyIds.length === 0 && (
                      <StatusChip label="无有效方案" tone="danger" />
                    )}
                    {scenario.bestStrategyIds.length === 1 && (
                      <span className="text-[0.72rem] text-muted-foreground">
                        最优：{strategyName(scenario.bestStrategyIds[0] ?? "")}
                      </span>
                    )}
                  </div>
                  {scenario.entries.length === 0 ? (
                    <p className="text-[0.75rem] text-muted-foreground">该情景没有提交方案</p>
                  ) : (
                    <ul className="flex flex-col gap-1.5">
                      {scenario.entries.map((entry) =>
                        entry.status === "valid" ? (
                          <ValidRow
                            key={entry.strategyId}
                            entry={entry}
                            name={strategyName(entry.strategyId)}
                            isBaseline={outcome.submitted.baselineStrategyId === entry.strategyId}
                            rank={entry.rank}
                          />
                        ) : (
                          <InvalidRow
                            key={entry.strategyId}
                            entry={entry}
                            name={strategyName(entry.strategyId)}
                          />
                        ),
                      )}
                    </ul>
                  )}
                </section>
              ))}
            </div>

            <section className="flex flex-col gap-2">
              <h4 className="text-[0.85rem] font-medium">跨情景毛利范围</h4>
              <ul className="flex flex-col gap-1.5">
                {outcome.summaries.map((summary) => (
                  <li
                    key={summary.strategyId}
                    className="flex flex-col gap-1 rounded-lg border border-border px-2.5 py-2"
                  >
                    <span className="flex min-w-0 flex-wrap items-center gap-1.5">
                      <span className="min-w-0 text-[0.8rem] font-medium">
                        {strategyName(summary.strategyId)}
                      </span>
                      {outcome.submitted.baselineStrategyId === summary.strategyId && (
                        <StatusChip label="对照" />
                      )}
                    </span>
                    {summary.minGrossProfit !== null && summary.maxGrossProfit !== null ? (
                      <span className="text-[0.78rem] tabular-nums">
                        {formatYuanAmount(summary.minGrossProfit)} 至{" "}
                        {formatYuanAmount(summary.maxGrossProfit)}
                        <span className="ml-1 text-[0.72rem] text-muted-foreground">元</span>
                        <span className="ml-2 text-[0.72rem] text-muted-foreground">
                          差额 {formatYuanAmount(summary.grossProfitRange ?? "")} 元
                        </span>
                      </span>
                    ) : (
                      <span className="text-[0.72rem] leading-relaxed text-muted-foreground">
                        覆盖 {summary.validScenarioCount} / {summary.scenarioCount} 个情景；缺少
                        {summary.missingScenarioIds.map(scenarioName).join("、") || "部分情景"}
                        的有效结果
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          </>
        )}
      </CardContent>
    </Card>
  );
}
