import { ApiError, http, type Envelope } from "@/utils/requests";
import type { SimulationRunInput, SimulationRunOutcome } from "@/api/simulation";
import { toAgentRunRequest } from "@/api/simulation";

/** Agent 工具结果中的单个情景 / 方案摘要。 */
export interface AgentScenarioEntrySummary {
  /** 方案标识。 */
  strategyId: string;
  /** 后端计算状态；未知状态原样保留用于展示。 */
  status: string;
  /** 有效项名次；无排名时为空。 */
  rank: number | null;
  /** 有效项预计毛利，单位元；无有效毛利时为空。 */
  grossProfit: string | null;
  /** 相对对照方案的预计毛利差；不可比较时为空。 */
  baselineDelta: string | null;
  /** 不可计算时的用户可读原因。 */
  failureReasons: string[];
}

/** Agent 工具结果中的情景摘要。 */
export interface AgentScenarioSummary {
  /** 情景标识。 */
  scenarioId: string;
  /** 情景下的方案结果。 */
  entries: AgentScenarioEntrySummary[];
}

/** Agent 运行结果中的切换点摘要。 */
export interface AgentSwitchPointSummary {
  /** 切换点计算状态。 */
  status: string;
  /** 被分析的情景标识。 */
  scenarioId: string;
  /** 两个被比较的方案标识。 */
  strategyAId: string;
  strategyBId: string;
  /** 被变化价格的采购日及分析区间。 */
  purchaseDate: string;
  lowerPrice: string;
  upperPrice: string;
  /** 可用的持平价或相邻可输入价格。 */
  tiePrice: string | null;
  adjacentBelowPrice: string | null;
  adjacentAbovePrice: string | null;
  /** 区间两侧或全区间占优方案。 */
  belowStrategyId: string | null;
  aboveStrategyId: string | null;
  dominantStrategyId: string | null;
  /** 无法分析时的用户可读原因。 */
  failureReasons: string[];
}

/** Agent 行情工具中的单条报价摘要。 */
export interface AgentQuoteSummary {
  /** 行情标的。 */
  instrument: string;
  /** 标准化行情状态。 */
  status: string;
  /** 标准化价格；缺价时为空。 */
  amount: string;
  /** 计价单位。 */
  unit: string;
  /** 状态说明。 */
  message: string;
}

/** 已识别的 Agent 工具结构化摘要。 */
export type AgentToolSummary =
  | {
      kind: "context";
      draftRevision?: number;
      runId?: string;
      ruleVersion?: string;
      scenarioCount: number;
      strategyCount: number;
      scenarios: AgentScenarioSummary[];
    }
  | {
      kind: "market_quotes";
      dataSourceId: string;
      sourceName: string;
      businessDate: string;
      asOf: string;
      quotes: AgentQuoteSummary[];
    }
  | {
      kind: "proposal";
      proposalRef: string;
      baseRunId?: string;
      draftRevision?: number;
      changes: string[];
    }
  | {
      kind: "run";
      runId?: string;
      baseRunId?: string;
      draftRevision?: number;
      ruleVersion?: string;
      changes: string[];
      scenarios: AgentScenarioSummary[];
      switchPoint: AgentSwitchPointSummary | null;
    }
  | {
      kind: "unknown";
      message: string;
    };

/** Agent 工具执行结果；data 仅保留兼容用途，页面消费 summary。 */
export interface AgentToolResult {
  /** 服务端注册的工具名。 */
  name: string;
  /** 工具成功或失败。 */
  status: "ok" | "error";
  /** 后端结构化工具输出；不要直接用于用户界面。 */
  data?: unknown;
  /** API 层归一化后的可展示摘要。 */
  summary: AgentToolSummary;
  /** 安全的失败提示。 */
  error?: string;
  /** 失败类别：参数、引用、冲突、超时、上游或预算。 */
  errorType?:
    | "invalid_arguments"
    | "reference_unavailable"
    | "conflict"
    | "timeout"
    | "upstream_unavailable"
    | "budget_exceeded";
  /** 工具耗时，毫秒。 */
  durationMs: number;
  /** 关联的结构化运行标识。 */
  runId?: string;
  /** 本次实际执行规则版本。 */
  ruleVersion?: string;
  /** 相对基础快照的字段摘要。 */
  changes: string[];
}

/** 工作台 Agent 的答复与工具运行结果。 */
export interface WorkbenchAgentResponse {
  /** 模型解释文本，不作为计算数据源。 */
  answer: string;
  /** 实际使用的模型标识。 */
  model: string;
  /** 结构化工具执行轨迹。 */
  tools: AgentToolResult[];
}

interface BackendToolResult {
  name?: string;
  status?: string;
  data?: unknown;
  error?: string;
  error_type?: string;
  duration_ms?: number;
}

interface BackendResponse {
  answer?: string;
  model?: string;
  tools?: BackendToolResult[] | null;
}

interface ToolDataFields {
  runId?: string;
  ruleVersion?: string;
  changes: string[];
}

function isAgentErrorType(
  value: string | undefined,
): value is NonNullable<AgentToolResult["errorType"]> {
  return (
    value === "invalid_arguments" ||
    value === "reference_unavailable" ||
    value === "conflict" ||
    value === "timeout" ||
    value === "upstream_unavailable" ||
    value === "budget_exceeded"
  );
}

/** Agent 请求失败但包含已完成工具结果。 */
export class WorkbenchAgentRequestError extends Error {
  /** 失败前已完成的结构化结果。 */
  readonly partialResponse: WorkbenchAgentResponse;

  constructor(message: string, partialResponse: WorkbenchAgentResponse) {
    super(message);
    this.name = "WorkbenchAgentRequestError";
    this.partialResponse = partialResponse;
  }
}

function hasAgentTools(value: unknown): value is BackendResponse {
  if (value === null || typeof value !== "object") return false;
  const tools = (value as BackendResponse).tools;
  return Array.isArray(tools) && tools.length > 0;
}

function mapResponse(raw: BackendResponse): WorkbenchAgentResponse {
  return {
    answer: raw.answer ?? "",
    model: raw.model ?? "",
    tools: (raw.tools ?? []).map((tool) => {
      const fields = readToolData(tool.data);
      return {
        name: tool.name ?? "unknown",
        status: tool.status === "ok" ? "ok" : "error",
        data: tool.data,
        summary: summarizeToolData(tool.name ?? "unknown", tool.data),
        error: tool.error,
        errorType: isAgentErrorType(tool.error_type) ? tool.error_type : undefined,
        durationMs: tool.duration_ms ?? 0,
        runId: fields.runId,
        ruleVersion: fields.ruleVersion,
        changes: fields.changes,
      };
    }),
  };
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function readString(record: Record<string, unknown>, key: string): string {
  return typeof record[key] === "string" ? record[key] : "";
}

function hasAnyKey(record: Record<string, unknown>, keys: string[]): boolean {
  return keys.some((key) => Object.hasOwn(record, key));
}

function readOptionalNumber(record: Record<string, unknown>, key: string): number | undefined {
  return typeof record[key] === "number" && Number.isFinite(record[key]) ? record[key] : undefined;
}

function readChanges(record: Record<string, unknown>): string[] {
  return Array.isArray(record.changes)
    ? record.changes.filter((item): item is string => typeof item === "string")
    : [];
}

function readIssueMessages(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((issueValue) => {
    const issue = asRecord(issueValue);
    const message = issue === null ? "" : readString(issue, "message");
    return message ? [message] : [];
  });
}

function readScenarioSummaries(value: unknown): AgentScenarioSummary[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item) => {
    const scenario = asRecord(item);
    if (scenario === null) return [];
    const entries = Array.isArray(scenario.entries)
      ? scenario.entries.flatMap((entryValue) => {
          const entry = asRecord(entryValue);
          if (entry === null) return [];
          const breakdown = asRecord(entry.breakdown);
          const failureReasons = readIssueMessages(entry.issues);
          return [
            {
              strategyId: readString(entry, "strategy_id"),
              status: readString(entry, "status") || "unknown",
              rank:
                typeof entry.rank === "number" && Number.isFinite(entry.rank) ? entry.rank : null,
              grossProfit:
                breakdown === null ? null : readString(breakdown, "gross_profit") || null,
              baselineDelta: readString(entry, "baseline_delta") || null,
              failureReasons,
            },
          ];
        })
      : [];
    return [{ scenarioId: readString(scenario, "scenario_id"), entries }];
  });
}

function readSwitchPointSummary(value: unknown): AgentSwitchPointSummary | null {
  const record = asRecord(value);
  if (record === null) return null;
  if (!hasAnyKey(record, ["status", "scenario_id", "strategy_a_id", "strategy_b_id"])) {
    return null;
  }
  return {
    status: readString(record, "status") || "unknown",
    scenarioId: readString(record, "scenario_id"),
    strategyAId: readString(record, "strategy_a_id"),
    strategyBId: readString(record, "strategy_b_id"),
    purchaseDate: readString(record, "purchase_date"),
    lowerPrice: readString(record, "lower_price"),
    upperPrice: readString(record, "upper_price"),
    tiePrice: readString(record, "tie_price") || null,
    adjacentBelowPrice: readString(record, "adjacent_below_price") || null,
    adjacentAbovePrice: readString(record, "adjacent_above_price") || null,
    belowStrategyId: readString(record, "below_strategy_id") || null,
    aboveStrategyId: readString(record, "above_strategy_id") || null,
    dominantStrategyId: readString(record, "dominant_strategy_id") || null,
    failureReasons: readIssueMessages(record.issues),
  };
}

/** 把四项已知工具 payload 收敛成页面可安全展示的摘要。 */
export function summarizeToolData(name: string, value: unknown): AgentToolSummary {
  const record = asRecord(value);
  if (record === null) {
    return { kind: "unknown", message: "工具返回了无法识别的结果结构。" };
  }

  if (name === "get_simulation_context") {
    if (
      !hasAnyKey(record, [
        "draft_revision",
        "run_id",
        "rule_version",
        "initial_state",
        "scenarios",
        "strategies",
        "scenario_results",
      ])
    ) {
      return { kind: "unknown", message: "上下文工具返回了无法识别的结果结构。" };
    }
    const scenarios = readScenarioSummaries(record.scenario_results);
    return {
      kind: "context",
      draftRevision: readOptionalNumber(record, "draft_revision"),
      runId: readString(record, "run_id") || undefined,
      ruleVersion: readString(record, "rule_version") || undefined,
      scenarioCount: Array.isArray(record.scenarios) ? record.scenarios.length : scenarios.length,
      strategyCount: Array.isArray(record.strategies) ? record.strategies.length : 0,
      scenarios,
    };
  }

  if (name === "query_market_quotes") {
    const result = asRecord(record.result);
    if (result === null) {
      return { kind: "unknown", message: "行情工具返回了无法识别的结果结构。" };
    }
    const quotes = Array.isArray(result.quotes)
      ? result.quotes.flatMap((quoteValue) => {
          const quote = asRecord(quoteValue);
          if (quote === null) return [];
          return [
            {
              instrument: readString(quote, "instrument"),
              status: readString(quote, "status") || "unknown",
              amount: readString(quote, "amount"),
              unit: readString(quote, "unit"),
              message: readString(quote, "message"),
            },
          ];
        })
      : [];
    return {
      kind: "market_quotes",
      dataSourceId: readString(result, "data_source_id"),
      sourceName: readString(result, "source_name"),
      businessDate: readString(result, "business_date"),
      asOf: readString(result, "as_of"),
      quotes,
    };
  }

  if (name === "propose_simulation_changes") {
    if (!hasAnyKey(record, ["proposal_ref", "changes", "base_run_id", "draft_revision"])) {
      return { kind: "unknown", message: "提案工具返回了无法识别的结果结构。" };
    }
    return {
      kind: "proposal",
      proposalRef: readString(record, "proposal_ref"),
      baseRunId: readString(record, "base_run_id") || undefined,
      draftRevision: readOptionalNumber(record, "draft_revision"),
      changes: readChanges(record),
    };
  }

  if (name === "run_simulation") {
    if (
      !hasAnyKey(record, [
        "run_id",
        "base_run_id",
        "draft_revision",
        "rule_version",
        "changes",
        "result",
      ])
    ) {
      return { kind: "unknown", message: "推演工具返回了无法识别的结果结构。" };
    }
    const result = asRecord(record.result);
    return {
      kind: "run",
      runId: readString(record, "run_id") || undefined,
      baseRunId: readString(record, "base_run_id") || undefined,
      draftRevision: readOptionalNumber(record, "draft_revision"),
      ruleVersion: readString(record, "rule_version") || undefined,
      changes: readChanges(record),
      scenarios: readScenarioSummaries(result?.scenario_results),
      switchPoint: readSwitchPointSummary(result?.switch_point_result),
    };
  }

  return { kind: "unknown", message: "暂不支持展示此工具的结构化结果。" };
}

function readToolData(value: unknown): ToolDataFields {
  if (value === null || typeof value !== "object") return { changes: [] };
  const record = value as Record<string, unknown>;
  const runId = typeof record.run_id === "string" ? record.run_id : undefined;
  const ruleVersion = typeof record.rule_version === "string" ? record.rule_version : undefined;
  const changes = Array.isArray(record.changes)
    ? record.changes.filter((item): item is string => typeof item === "string")
    : [];
  return { runId, ruleVersion, changes };
}

/**
 * 向工作台 Agent 提交当前快照及可选的已选运行。
 * @param question 用户问题
 * @param draft 当前草稿提交形状
 * @param draftRevision 当前草稿修订号
 * @param selectedRun 当前选择的运行
 * @returns Agent 文本答复与结构化工具结果
 */
export async function askWorkbenchAgent(
  question: string,
  draft: SimulationRunInput,
  draftRevision: number,
  selectedRun: SimulationRunOutcome | null,
): Promise<WorkbenchAgentResponse> {
  if (draft.draftRevision !== draftRevision) {
    throw new Error("Agent 请求的草稿修订号与输入快照不匹配");
  }
  if (selectedRun !== null && selectedRun.submitted.draftRevision !== draftRevision) {
    throw new Error("所选运行与当前草稿修订号不匹配");
  }
  if (selectedRun !== null && !selectedRun.snapshotId?.trim()) {
    throw new Error("所选运行缺少快照指纹，请重新运行推演后再询问 Agent");
  }
  let response;
  try {
    response = await http.post<Envelope<BackendResponse>>("/simulation/agent", {
      question,
      draft_revision: draftRevision,
      draft: toAgentRunRequest(draft),
      ...(selectedRun
        ? {
            selected_run: {
              run_id: selectedRun.runId,
              snapshot_id: selectedRun.snapshotId,
              snapshot: {
                input: toAgentRunRequest(selectedRun.submitted),
                rule_version: selectedRun.ruleVersion,
              },
            },
          }
        : {}),
    });
  } catch (error) {
    if (error instanceof ApiError && hasAgentTools(error.data)) {
      throw new WorkbenchAgentRequestError(error.message, mapResponse(error.data));
    }
    throw error;
  }
  return mapResponse(response.data.data ?? {});
}
