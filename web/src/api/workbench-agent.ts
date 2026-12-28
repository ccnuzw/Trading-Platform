import { ApiError, http, type Envelope } from "@/utils/requests";
import type { SimulationRunInput, SimulationRunOutcome } from "@/api/simulation";
import { toAgentRunRequest } from "@/api/simulation";

/** Agent 工具执行结果；data 保留后端结构化行情或推演数据。 */
export interface AgentToolResult {
  /** 服务端注册的工具名。 */
  name: string;
  /** 工具成功或失败。 */
  status: "ok" | "error";
  /** 后端结构化工具输出。 */
  data?: unknown;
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
