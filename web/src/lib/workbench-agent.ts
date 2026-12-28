import type { WorkbenchAgentResponse } from "@/api/workbench-agent";

/** 一次工作台 Agent 请求的本地状态。 */
export interface WorkbenchAgentRunRecord {
  /** 提交顺序号；越大越新。 */
  seq: number;
  /** 用户问题。 */
  question: string;
  /** 请求所属案例代次。 */
  caseEpoch: number;
  /** 请求绑定的草稿修订号。 */
  draftRevision: number;
  /** 请求选择的运行标识；为空表示只基于草稿快照。 */
  selectedRunId: string | null;
  /** 请求状态。 */
  status: "pending" | "ok" | "error";
  /** Agent 结构化答复；失败时仍可为空。 */
  response: WorkbenchAgentResponse | null;
  /** 当前请求失败提示。 */
  error: string | null;
}

/**
 * 追加一条 Agent 请求记录。
 * @param records 现有记录
 * @param seq 新请求序号
 * @param question 用户问题
 * @returns 新记录列表
 */
export function appendWorkbenchAgentRun(
  records: WorkbenchAgentRunRecord[],
  seq: number,
  question: string,
  draftRevision = 0,
  selectedRunId: string | null = null,
  caseEpoch = 1,
): WorkbenchAgentRunRecord[] {
  return [
    ...records,
    {
      seq,
      question,
      caseEpoch,
      draftRevision,
      selectedRunId,
      status: "pending",
      response: null,
      error: null,
    },
  ];
}

/**
 * 把成功响应写回对应请求，不允许旧响应覆盖新请求。
 * @param records 现有记录
 * @param seq 响应所属请求序号
 * @param response Agent 响应
 * @returns 新记录列表
 */
export function applyWorkbenchAgentResponse(
  records: WorkbenchAgentRunRecord[],
  seq: number,
  response: WorkbenchAgentResponse,
  currentCaseEpoch?: number,
): WorkbenchAgentRunRecord[] {
  return records.map((record) =>
    record.seq === seq && (currentCaseEpoch === undefined || record.caseEpoch === currentCaseEpoch)
      ? { ...record, status: "ok", response, error: null }
      : record,
  );
}

/**
 * 把失败写回对应请求；此前成功响应保留在自己的记录中。
 * @param records 现有记录
 * @param seq 失败请求序号
 * @param error 用户可见失败提示
 * @returns 新记录列表
 */
export function applyWorkbenchAgentError(
  records: WorkbenchAgentRunRecord[],
  seq: number,
  error: string,
  response: WorkbenchAgentResponse | null = null,
  currentCaseEpoch?: number,
): WorkbenchAgentRunRecord[] {
  return records.map((record) =>
    record.seq === seq && (currentCaseEpoch === undefined || record.caseEpoch === currentCaseEpoch)
      ? { ...record, status: "error", error, response }
      : record,
  );
}

/**
 * 取最新提交的 Agent 请求。
 * @param records Agent 请求记录
 * @returns 最新记录；没有请求时为 null
 */
export function selectLatestWorkbenchAgentRun(
  records: WorkbenchAgentRunRecord[],
): WorkbenchAgentRunRecord | null {
  return records.reduce<WorkbenchAgentRunRecord | null>(
    (latest, record) => (latest === null || record.seq > latest.seq ? record : latest),
    null,
  );
}

/**
 * 取最新可用的 Agent 结构化答复；当前请求失败不清空此前结果。
 * @param records Agent 请求记录
 * @returns 最新成功答复；没有成功答复时为 null
 */
export function selectLatestWorkbenchAgentResponse(
  records: WorkbenchAgentRunRecord[],
): WorkbenchAgentResponse | null {
  return selectLatestWorkbenchAgentResponseRecord(records)?.response ?? null;
}

/** 开始新案例时仅保留已完成成功答复作为上一案例历史。 */
export function retainCompletedWorkbenchAgentHistory(
  records: WorkbenchAgentRunRecord[],
): WorkbenchAgentRunRecord[] {
  return records.filter((record) => record.status === "ok" && record.response !== null);
}

/** 取最近成功的 Agent 答复及其输入版本关联。 */
export function selectLatestWorkbenchAgentResponseRecord(
  records: WorkbenchAgentRunRecord[],
): WorkbenchAgentRunRecord | null {
  let latest: WorkbenchAgentRunRecord | null = null;
  let latestSeq = -1;
  for (const record of records) {
    if (record.response !== null && record.seq > latestSeq) {
      latest = record;
      latestSeq = record.seq;
    }
  }
  return latest;
}

/** Agent 答复与当前工作台上下文的关系。 */
export type WorkbenchAgentBindingState = "current" | "stale_draft" | "previous_case";

/** 判断一条 Agent 答复是否仍属于当前案例与草稿。 */
export function describeWorkbenchAgentBinding(
  record: WorkbenchAgentRunRecord,
  currentDraftRevision: number,
  currentCaseEpoch: number,
): WorkbenchAgentBindingState {
  if (record.caseEpoch !== currentCaseEpoch) {
    return "previous_case";
  }
  if (record.draftRevision !== currentDraftRevision) {
    return "stale_draft";
  }
  return "current";
}
