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
import { FilePlus2Icon, FlaskConicalIcon, PlayIcon, SparklesIcon } from "lucide-react";
import { toast } from "sonner";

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
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { StatusChip } from "@/components/simulation/field";
import {
  appendRunRecord,
  applyRunError,
  applyRunResult,
  assembleRunInput,
  buildReplayInput,
  createEmptyDraft,
  createEmptyTierInput,
  createFreshSimulationCase,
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
import {
  createMockSimulationDraft,
  MOCK_SIMULATION_FIXTURES,
  type MockSimulationFixtureId,
} from "@/lib/simulation-mock-fixtures";
import { askWorkbenchAgent, WorkbenchAgentRequestError } from "@/api/workbench-agent";
import {
  appendWorkbenchAgentRun,
  applyWorkbenchAgentError,
  applyWorkbenchAgentResponse,
  describeWorkbenchAgentBinding,
  retainCompletedWorkbenchAgentHistory,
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
  const [newCaseDialogOpen, setNewCaseDialogOpen] = useState(false);
  const [caseEpoch, setCaseEpoch] = useState(1);
  const [mockFixtureToLoad, setMockFixtureToLoad] = useState<MockSimulationFixtureId | null>(null);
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
  /** 案例代次：开始下一案例后，旧案例的异步结果一律丢弃。 */
  const caseEpochRef = useRef(1);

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
    const epoch = caseEpochRef.current;
    const seq = seqRef.current + 1;
    seqRef.current = seq;
    setRuns((prev) => appendRunRecord(prev, seq, input));
    try {
      const result = await runSimulation(input);
      if (caseEpochRef.current === epoch) {
        setRuns((prev) => applyRunResult(prev, seq, result));
      }
    } catch (error) {
      if (caseEpochRef.current !== epoch) {
        return;
      }
      const message = error instanceof Error ? error.message : "推演运行失败，请稍后重试";
      setRuns((prev) => applyRunError(prev, seq, message));
    }
  }, []);

  const generate = useCallback(
    async (
      rawTiers: SimulationTierInput,
      initialState: SimulationInitialState,
    ): Promise<SimulationCandidateSet | null> => {
      const epoch = caseEpochRef.current;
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
        if (candidateSeqRef.current !== seq || caseEpochRef.current !== epoch) {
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
        if (candidateSeqRef.current !== seq || caseEpochRef.current !== epoch) {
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

  const handleLoadMockFixture = useCallback(() => {
    if (mockFixtureToLoad === null) {
      return;
    }
    const fixtureId = mockFixtureToLoad;
    const nextDraft = createMockSimulationDraft(fixtureId);
    const nextTierInput = createEmptyTierInput();

    caseEpochRef.current += 1;
    setCaseEpoch(caseEpochRef.current);
    candidateSeqRef.current += 1;
    seqRef.current = 0;
    generatedIdsRef.current = [];
    revisionRef.current = 1;
    draftRef.current = nextDraft;
    tierInputRef.current = nextTierInput;

    setDraft(nextDraft);
    setDraftRevision(1);
    setTierInput(nextTierInput);
    setRuns([]);
    setCandidateScope(null);
    setCandidateAliases([]);
    setCandidateState("idle");
    setCandidateError("");
    setAgentRuns(retainCompletedWorkbenchAgentHistory);
    setAgentQuestion("");
    setMockFixtureToLoad(null);
    toast.success(fixtureId + " 已载入", {
      description:
        "已作为新案例载入；上一案例 Agent 答复仅保留为历史。点“运行比较”后才会提交推演。",
    });
  }, [mockFixtureToLoad]);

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
    const epoch = caseEpochRef.current;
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
        epoch,
      ),
    );
    try {
      const response = await askWorkbenchAgent(
        question,
        input,
        draftRevision,
        selectedForCurrentDraft,
      );
      if (caseEpochRef.current === epoch) {
        setAgentRuns((prev) =>
          applyWorkbenchAgentResponse(prev, seq, response, caseEpochRef.current),
        );
      }
    } catch (error) {
      if (caseEpochRef.current !== epoch) {
        return;
      }
      const message =
        error instanceof Error ? error.message : "Agent 暂时不可用；可直接运行工作台推演";
      const partial = error instanceof WorkbenchAgentRequestError ? error.partialResponse : null;
      setAgentRuns((prev) =>
        applyWorkbenchAgentError(prev, seq, message, partial, caseEpochRef.current),
      );
    }
  }, [agentQuestion, assembly.input, draftRevision, latestRun, resultRun]);

  const currentAgentRuns = agentRuns.filter((record) => record.caseEpoch === caseEpoch);
  const latestAgentRun = selectLatestWorkbenchAgentRun(currentAgentRuns);
  const agentResponseRecord = selectLatestWorkbenchAgentResponseRecord(agentRuns);
  const agentResponse = agentResponseRecord?.response ?? null;
  const agentBinding =
    agentResponseRecord === null
      ? null
      : describeWorkbenchAgentBinding(agentResponseRecord, draftRevision, caseEpoch);
  const agentState =
    latestAgentRun?.status === "pending"
      ? "loading"
      : latestAgentRun?.status === "error"
        ? "error"
        : "idle";
  const agentError = latestAgentRun?.error ?? "";

  const handleStartNextCase = useCallback(() => {
    caseEpochRef.current += 1;
    setCaseEpoch(caseEpochRef.current);
    candidateSeqRef.current += 1;
    seqRef.current = 0;
    generatedIdsRef.current = [];
    const fresh = createFreshSimulationCase();
    revisionRef.current = fresh.draftRevision;

    draftRef.current = fresh.draft;
    tierInputRef.current = fresh.tierInput;
    setDraft(fresh.draft);
    setDraftRevision(fresh.draftRevision);
    setTierInput(fresh.tierInput);
    setRuns([]);
    setCandidateScope(null);
    setCandidateAliases([]);
    setCandidateState("idle");
    setCandidateError("");
    setMockFixtureToLoad(null);
    setAgentQuestion("");
    setNewCaseDialogOpen(false);
    toast.success("已开始下一案例", {
      description: "草稿、候选与运行结果已清空；上一案例 Agent 答复会明确标记，不作为当前解释。",
    });
  }, []);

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
            <StatusChip label={`当前草稿 v${draftRevision}`} />
            <Button variant="outline" onClick={() => setNewCaseDialogOpen(true)}>
              <FilePlus2Icon />
              开始下一案例
            </Button>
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

      <Card className="border border-status-warning/40 bg-status-warning/5">
        <CardContent className="flex flex-col gap-3 pt-4">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
              <h3 className="text-[0.95rem] font-medium">试用任务卡</h3>
              <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
                选择后确认载入本地虚构草稿，再由你决定是否运行比较。
              </p>
            </div>
            <StatusChip label="MOCK / 仅试用" tone="warning" />
          </div>
          <div className="grid gap-2 sm:grid-cols-3">
            {MOCK_SIMULATION_FIXTURES.map((fixture) => (
              <div
                key={fixture.id}
                className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-border bg-card p-3"
              >
                <div className="min-w-0">
                  <h4 className="text-[0.8rem] font-medium">{fixture.id}</h4>
                  <p className="mt-0.5 text-[0.75rem]">{fixture.title}</p>
                  <p className="mt-1 text-[0.72rem] leading-relaxed text-muted-foreground">
                    {fixture.summary}
                  </p>
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={"预览并载入 " + fixture.id + " 虚构试用草稿"}
                  onClick={() => setMockFixtureToLoad(fixture.id)}
                >
                  预览并载入
                </Button>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <InitialStateSection
        key={`initial-${caseEpoch}`}
        state={draft.initialState}
        onChange={(next) => editDraft((prev) => ({ ...prev, initialState: next }))}
      />

      <ScenarioSection
        key={`scenario-${caseEpoch}`}
        draft={draft}
        onChange={(next) => editDraft(() => next)}
      />

      <MarketSection
        key={`market-${caseEpoch}`}
        draft={draft}
        onChange={(next) => editDraft(() => next)}
      />

      <StrategySection
        key={`strategy-${caseEpoch}`}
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
          {agentResponse && agentResponseRecord && (
            <div className="space-y-3" aria-live="polite">
              <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                <StatusChip
                  label={
                    agentBinding === "previous_case"
                      ? "上一案例答复"
                      : agentBinding === "stale_draft"
                        ? "答复已过期"
                        : agentResponseRecord.selectedRunId
                          ? "基于运行结果"
                          : "基于当前草稿"
                  }
                  tone={agentBinding === "current" ? "success" : "warning"}
                />
                <span className="tabular-nums">草稿 v{agentResponseRecord.draftRevision}</span>
                {agentResponseRecord.selectedRunId ? (
                  <>
                    <span aria-hidden>·</span>
                    <span title={agentResponseRecord.selectedRunId}>
                      运行 {agentResponseRecord.selectedRunId}
                    </span>
                  </>
                ) : (
                  <>
                    <span aria-hidden>·</span>
                    <span>未绑定运行结果</span>
                  </>
                )}
              </div>
              {agentBinding === "stale_draft" && (
                <p className="rounded-lg bg-status-warning/10 px-3 py-2 text-xs leading-relaxed">
                  这条答复来自草稿 v{agentResponseRecord.draftRevision}，当前草稿是 v{draftRevision}
                  。输入已变化，请勿把它当作当前草稿或当前结果的解释。
                </p>
              )}
              {agentBinding === "previous_case" && (
                <p className="rounded-lg bg-status-warning/10 px-3 py-2 text-xs leading-relaxed">
                  这条答复属于上一案例，不能作为当前案例的解释。
                </p>
              )}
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
        key={`analysis-${caseEpoch}`}
        draft={draft}
        onChange={(next) => editDraft(() => next)}
        outcome={resultRun?.result ?? null}
      />

      <Dialog open={newCaseDialogOpen} onOpenChange={setNewCaseDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>开始下一案例</DialogTitle>
            <DialogDescription>
              当前草稿、候选方案、运行结果和 Agent
              上下文都会从工作台清空。此操作不会修改服务端数据或计算规则。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setNewCaseDialogOpen(false)}>
              取消
            </Button>
            <Button variant="destructive" onClick={handleStartNextCase}>
              清空并开始下一案例
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={mockFixtureToLoad !== null}
        onOpenChange={(open) => !open && setMockFixtureToLoad(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>载入 MOCK 试用草稿</DialogTitle>
            <DialogDescription>
              {mockFixtureToLoad}{" "}
              是虚构数据，仅供试用。确认后会替换当前页面草稿；请先确认当前录入内容可以丢弃。
              载入不会运行推演，也不会查询行情供应商。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setMockFixtureToLoad(null)}>
              取消
            </Button>
            <Button onClick={handleLoadMockFixture}>替换当前草稿</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
