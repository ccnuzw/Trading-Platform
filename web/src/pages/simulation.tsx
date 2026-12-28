/**
 * 单页推演工作台：初始状态 → 未来情景 → 候选策略 → 结果比较。
 *
 * 状态分三层：
 * - 草稿（draft）：一次运行要提交的输入；任何编辑都递增 draftRevision。
 * - 生成档位（tierInput）：只影响候选搜索范围，不属于运行输入。
 * - 运行记录（runs）：每次提交留一条记录，结果按提交顺序而不是返回顺序展示，
 *   所以较早请求的响应不会覆盖较新的结果。
 */
import { useCallback, useMemo, useRef, useState } from "react";
import { FlaskConicalIcon, PlayIcon, SparklesIcon } from "lucide-react";

import {
  generateSimulationCandidates,
  runSimulation,
  type SimulationCandidateAlias,
  type SimulationCandidateScope,
  type SimulationCandidateSet,
  type SimulationDraft,
  type SimulationInitialState,
  type SimulationRunInput,
  type SimulationTierInput,
} from "@/api/simulation";
import { AnalysisSection } from "@/components/simulation/analysis-section";
import { InitialStateSection } from "@/components/simulation/initial-state-section";
import { MarketSection } from "@/components/simulation/market-section";
import { ResultSection } from "@/components/simulation/result-section";
import { ScenarioSection } from "@/components/simulation/scenario-section";
import { StrategySection, type CandidateLoadState } from "@/components/simulation/strategy-section";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import {
  appendRunRecord,
  applyRunError,
  applyRunResult,
  assembleRunInput,
  buildReplayInput,
  createEmptyDraft,
  createEmptyTierInput,
  findStrategyByAction,
  mergeGeneratedStrategies,
  parseTierInput,
  selectLatestRun,
  selectResultRun,
  type SimulationRunRecord,
} from "@/lib/simulation";
import {
  CORN_SAMPLE_BASELINE_ACTION,
  CORN_SAMPLE_SWITCH_ACTION,
  cornSampleDraft,
  cornSampleSwitchPoint,
  cornSampleTierInput,
} from "@/lib/simulation-sample";
import { askWorkbenchAgent, WorkbenchAgentRequestError } from "@/api/workbench-agent";
import {
  appendWorkbenchAgentRun,
  applyWorkbenchAgentError,
  applyWorkbenchAgentResponse,
  selectLatestWorkbenchAgentResponseRecord,
  selectLatestWorkbenchAgentRun,
  type WorkbenchAgentRunRecord,
} from "@/lib/workbench-agent";

/**
 * 推演工作台页面。
 *
 * @returns 工作台页面
 */
export function SimulationPage() {
  const [draft, setDraft] = useState<SimulationDraft>(() => createEmptyDraft());
  const [draftRevision, setDraftRevision] = useState(1);
  const [runs, setRuns] = useState<SimulationRunRecord[]>([]);
  const [tierInput, setTierInput] = useState<SimulationTierInput>(() => createEmptyTierInput());
  const [candidateScope, setCandidateScope] = useState<SimulationCandidateScope | null>(null);
  const [candidateAliases, setCandidateAliases] = useState<SimulationCandidateAlias[]>([]);
  const [candidateState, setCandidateState] = useState<CandidateLoadState>("idle");
  const [candidateError, setCandidateError] = useState("");
  const [sampleLoading, setSampleLoading] = useState(false);
  const [agentQuestion, setAgentQuestion] = useState("");
  const [agentRuns, setAgentRuns] = useState<WorkbenchAgentRunRecord[]>([]);
  const agentSeqRef = useRef(0);
  const tierInputRef = useRef(tierInput);
  tierInputRef.current = tierInput;

  /** 最新草稿：异步回调结束后要基于它合并结果，不能用闭包里的旧值。 */
  const draftRef = useRef(draft);
  draftRef.current = draft;
  /** 草稿版本的真源：状态供渲染，ref 供异步回调取到递增后的准确值。 */
  const revisionRef = useRef(1);
  /** 上一次生成的候选标识：重新生成时只替换这些项。 */
  const generatedIdsRef = useRef<string[]>([]);
  /** 提交顺序号：结果按它比较新旧，而不是按响应到达顺序。 */
  const seqRef = useRef(0);
  /** 只允许最后一次候选生成请求更新工作台。 */
  const candidateSeqRef = useRef(0);

  const bumpRevision = useCallback(() => {
    revisionRef.current += 1;
    setDraftRevision(revisionRef.current);
  }, []);

  const updateTierInput = useCallback((next: SimulationTierInput) => {
    tierInputRef.current = next;
    setTierInput(next);
  }, []);

  /** 改草稿：更新内容并递增草稿版本。 */
  const editDraft = useCallback(
    (updater: (prev: SimulationDraft) => SimulationDraft) => {
      setDraft((prev) => updater(prev));
      bumpRevision();
    },
    [bumpRevision],
  );

  /** 用一份完整草稿替换当前草稿，并递增草稿版本。 */
  const replaceDraft = useCallback(
    (next: SimulationDraft) => {
      setDraft(next);
      draftRef.current = next;
      bumpRevision();
    },
    [bumpRevision],
  );

  const submitRun = useCallback(async (input: SimulationRunInput) => {
    const seq = seqRef.current + 1;
    seqRef.current = seq;
    setRuns((prev) => appendRunRecord(prev, seq, input));
    try {
      const result = await runSimulation(input);
      setRuns((prev) => applyRunResult(prev, seq, result));
    } catch (error) {
      const message = error instanceof Error ? error.message : "推演运行失败，请稍后重试";
      setRuns((prev) => applyRunError(prev, seq, message));
    }
  }, []);

  const generate = useCallback(
    async (
      rawTiers: SimulationTierInput,
      initialState: SimulationInitialState,
    ): Promise<SimulationCandidateSet | null> => {
      const seq = candidateSeqRef.current + 1;
      candidateSeqRef.current = seq;
      const parsed = parseTierInput(rawTiers);
      if (parsed.tiers === null) {
        setCandidateState("error");
        setCandidateError(parsed.error ?? "生成档位无法解析");
        return null;
      }
      setCandidateState("loading");
      setCandidateError("");
      try {
        const result = await generateSimulationCandidates({
          initialState,
          tiers: parsed.tiers,
        });
        if (candidateSeqRef.current !== seq) {
          return null;
        }
        if (JSON.stringify(tierInputRef.current) !== JSON.stringify(rawTiers)) {
          setCandidateState("error");
          setCandidateError("生成档位已变化，请重新生成候选");
          return null;
        }
        setCandidateState("ok");
        return result;
      } catch (error) {
        if (candidateSeqRef.current !== seq) {
          return null;
        }
        if (JSON.stringify(tierInputRef.current) !== JSON.stringify(rawTiers)) {
          setCandidateState("error");
          setCandidateError("生成档位已变化，请重新生成候选");
          return null;
        }
        setCandidateState("error");
        setCandidateError(error instanceof Error ? error.message : "生成候选失败，请稍后重试");
        return null;
      }
    },
    [],
  );

  const handleGenerate = useCallback(() => {
    void (async () => {
      const initialState = draftRef.current.initialState;
      const result = await generate(tierInput, initialState);
      if (result === null) {
        return;
      }
      const current = draftRef.current;
      if (current.initialState !== initialState) {
        setCandidateState("error");
        setCandidateError("初始状态已变化，未应用这次候选结果");
        return;
      }
      const merged = mergeGeneratedStrategies(
        current.strategies,
        generatedIdsRef.current,
        result.strategies,
      );
      generatedIdsRef.current = merged.generatedIds;
      setCandidateScope(result.scope);
      setCandidateAliases(result.aliases);
      const ids = new Set(merged.strategies.map((item) => item.id));
      replaceDraft({
        ...current,
        strategies: merged.strategies,
        baselineStrategyId:
          current.baselineStrategyId !== null && ids.has(current.baselineStrategyId)
            ? current.baselineStrategyId
            : null,
      });
    })();
  }, [generate, replaceDraft, tierInput]);

  const handleLoadSample = useCallback(() => {
    void (async () => {
      setSampleLoading(true);
      try {
        const tiers = cornSampleTierInput();
        updateTierInput(tiers);
        const base = cornSampleDraft();
        replaceDraft(base);
        generatedIdsRef.current = [];
        const result = await generate(tiers, base.initialState);
        if (result === null) {
          return;
        }
        if (draftRef.current.initialState !== base.initialState) {
          setCandidateState("error");
          setCandidateError("初始状态已变化，未应用这次候选结果");
          return;
        }
        const merged = mergeGeneratedStrategies([], [], result.strategies);
        generatedIdsRef.current = merged.generatedIds;
        setCandidateScope(result.scope);
        setCandidateAliases(result.aliases);

        const baselineId = findStrategyByAction(merged.strategies, CORN_SAMPLE_BASELINE_ACTION);
        const switchStrategyId = findStrategyByAction(merged.strategies, CORN_SAMPLE_SWITCH_ACTION);
        const riseScenario =
          base.scenarios.find((item) => item.name === "上涨") ?? base.scenarios[0];
        const next: SimulationDraft = {
          ...base,
          strategies: merged.strategies,
          baselineStrategyId: baselineId,
          switchPoint:
            riseScenario && baselineId && switchStrategyId
              ? cornSampleSwitchPoint(riseScenario.id, baselineId, switchStrategyId)
              : null,
        };
        replaceDraft(next);
        const assembly = assembleRunInput(next, revisionRef.current);
        if (assembly.input.scenarios.length > 0 && assembly.input.strategies.length > 0) {
          await submitRun(assembly.input);
        }
      } finally {
        setSampleLoading(false);
      }
    })();
  }, [generate, replaceDraft, submitRun, updateTierInput]);

  const assembly = useMemo(() => assembleRunInput(draft, draftRevision), [draft, draftRevision]);
  const canRun = assembly.input.scenarios.length > 0 && assembly.input.strategies.length > 0;

  const handleRun = useCallback(() => {
    if (!canRun) {
      return;
    }
    void submitRun(assembly.input);
  }, [assembly.input, canRun, submitRun]);

  const latestRun = selectLatestRun(runs);
  const resultRun = selectResultRun(runs);
  const pending = latestRun !== null && latestRun.status === "pending";

  const handleAskAgent = useCallback(async () => {
    const question = agentQuestion.trim();
    if (!question) return;
    const seq = agentSeqRef.current + 1;
    agentSeqRef.current = seq;
    const selected = resultRun?.status === "ok" ? resultRun.result : null;
    const input = assembly.input;
    const selectedForCurrentDraft =
      selected !== null &&
      resultRun?.draftRevision === draftRevision &&
      latestRun?.seq === resultRun.seq
        ? selected
        : null;
    setAgentRuns((prev) =>
      appendWorkbenchAgentRun(
        prev,
        seq,
        question,
        draftRevision,
        selectedForCurrentDraft?.runId ?? null,
      ),
    );
    try {
      const response = await askWorkbenchAgent(
        question,
        input,
        draftRevision,
        selectedForCurrentDraft,
      );
      setAgentRuns((prev) => applyWorkbenchAgentResponse(prev, seq, response));
    } catch (error) {
      const message =
        error instanceof Error ? error.message : "Agent 暂时不可用；可直接运行工作台推演";
      const partial = error instanceof WorkbenchAgentRequestError ? error.partialResponse : null;
      setAgentRuns((prev) => applyWorkbenchAgentError(prev, seq, message, partial));
    }
  }, [agentQuestion, assembly.input, draftRevision, latestRun, resultRun]);

  const latestAgentRun = selectLatestWorkbenchAgentRun(agentRuns);
  const agentResponseRecord = selectLatestWorkbenchAgentResponseRecord(agentRuns);
  const agentResponse = agentResponseRecord?.response ?? null;
  const agentState =
    latestAgentRun?.status === "pending"
      ? "loading"
      : latestAgentRun?.status === "error"
        ? "error"
        : "idle";
  const agentError = latestAgentRun?.error ?? "";

  const handleReplay = useCallback(() => {
    const current = selectResultRun(runs);
    if (current === null) {
      return;
    }
    const input = buildReplayInput(current);
    if (input !== null) {
      void submitRun(input);
    }
  }, [runs, submitRun]);

  return (
    <div className="mx-auto flex w-full max-w-[1200px] flex-col gap-4">
      <Card>
        <CardContent className="flex flex-wrap items-start justify-between gap-3 pt-4">
          <div className="flex min-w-0 items-start gap-3">
            <span
              aria-hidden
              className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground"
            >
              <FlaskConicalIcon className="size-4" />
            </span>
            <div className="min-w-0">
              <h2 className="text-base font-medium">推演工作台</h2>
              <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
                单笔玉米基差销售：初始状态 → 未来情景 → 候选策略 → 结果比较
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button variant="outline" disabled={sampleLoading} onClick={handleLoadSample}>
              <SparklesIcon />
              {sampleLoading ? "载入中…" : "载入玉米示例"}
            </Button>
            <Button
              disabled={!canRun || pending}
              title={canRun ? "提交当前草稿" : "需要情景与候选方案"}
              onClick={handleRun}
            >
              <PlayIcon />
              {pending ? "运行中…" : "运行比较"}
            </Button>
          </div>
        </CardContent>
      </Card>

      <InitialStateSection
        state={draft.initialState}
        onChange={(next) => editDraft((prev) => ({ ...prev, initialState: next }))}
      />

      <ScenarioSection draft={draft} onChange={(next) => editDraft(() => next)} />

      <MarketSection draft={draft} onChange={(next) => editDraft(() => next)} />

      <StrategySection
        draft={draft}
        onChange={(next) => editDraft(() => next)}
        tierInput={tierInput}
        onTierInputChange={updateTierInput}
        scope={candidateScope}
        aliases={candidateAliases}
        state={candidateState}
        error={candidateError}
        onGenerate={handleGenerate}
      />

      <ResultSection
        record={resultRun}
        latest={latestRun}
        draftRevision={draftRevision}
        onRun={handleRun}
        onReplay={handleReplay}
        canRun={canRun}
        excluded={{
          baseline: assembly.droppedBaselineId !== null,
          switchPoint: assembly.droppedSwitchPoint,
        }}
      />

      <Card>
        <CardContent className="space-y-3 pt-4">
          <div>
            <h3 className="text-sm font-semibold">工作台 Agent</h3>
            <p className="text-xs text-muted-foreground">
              基于当前草稿或已选运行分析；试算不会修改草稿。
            </p>
          </div>
          <label className="flex flex-col gap-1 text-sm" htmlFor="agent-question">
            问题
            <textarea
              id="agent-question"
              value={agentQuestion}
              onChange={(event) => setAgentQuestion(event.target.value)}
              maxLength={8000}
              className="min-h-20 rounded-lg border border-input bg-background px-3 py-2"
            />
          </label>
          <Button
            disabled={!agentQuestion.trim() || agentState === "loading"}
            onClick={() => void handleAskAgent()}
          >
            {agentState === "loading" ? "分析中…" : "询问 Agent"}
          </Button>
          {agentState === "error" && (
            <p role="alert" className="text-sm text-destructive">
              {agentError} 可调整问题后重试，或直接运行工作台推演。
            </p>
          )}
          {agentResponse && (
            <div className="space-y-3" aria-live="polite">
              <p className="text-xs text-muted-foreground">
                对应草稿版本 {agentResponseRecord?.draftRevision}
                {agentResponseRecord?.selectedRunId
                  ? ` · 运行 ${agentResponseRecord.selectedRunId}`
                  : " · 使用草稿输入"}
                {agentResponseRecord?.draftRevision !== draftRevision ? " · 当前草稿已变化" : ""}
              </p>
              <p className="whitespace-pre-wrap text-sm">{agentResponse.answer}</p>
              <p className="text-xs text-muted-foreground">模型：{agentResponse.model}</p>
              {agentResponse.tools.map((tool, index) => (
                <div
                  key={`${tool.name}-${index}`}
                  className="rounded-lg border border-border p-3 text-sm"
                >
                  <p className="font-medium">
                    {tool.name} · {tool.status === "ok" ? `${tool.durationMs} ms` : tool.error}
                  </p>
                  {tool.changes.length > 0 && (
                    <p className="mt-1 text-xs text-muted-foreground">
                      变化：{tool.changes.join("；")}
                    </p>
                  )}
                  {tool.runId && (
                    <p className="mt-1 text-xs">
                      run_id：<code>{tool.runId}</code>
                    </p>
                  )}
                  {tool.ruleVersion && (
                    <p className="mt-1 text-xs">
                      rule_version：<code>{tool.ruleVersion}</code>
                    </p>
                  )}
                  {tool.data !== undefined && (
                    <pre className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words text-xs">
                      {JSON.stringify(tool.data, null, 2)}
                    </pre>
                  )}
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <AnalysisSection
        draft={draft}
        onChange={(next) => editDraft(() => next)}
        outcome={resultRun?.result ?? null}
      />
    </div>
  );
}
