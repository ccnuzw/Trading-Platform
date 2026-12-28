import { describe, expect, it } from "bun:test";

import type { WorkbenchAgentResponse } from "@/api/workbench-agent";
import {
  appendWorkbenchAgentRun,
  applyWorkbenchAgentError,
  applyWorkbenchAgentResponse,
  selectLatestWorkbenchAgentResponse,
  selectLatestWorkbenchAgentResponseRecord,
  selectLatestWorkbenchAgentRun,
} from "@/lib/workbench-agent";

function response(answer: string): WorkbenchAgentResponse {
  return { answer, model: "fake-model", tools: [] };
}

describe("工作台 Agent 请求状态", () => {
  it("旧响应只更新自己的记录，不覆盖新请求", () => {
    let records = appendWorkbenchAgentRun([], 1, "旧问题");
    records = appendWorkbenchAgentRun(records, 2, "新问题");
    records = applyWorkbenchAgentResponse(records, 1, response("旧答复"));
    expect(selectLatestWorkbenchAgentRun(records)?.seq).toBe(2);
    expect(selectLatestWorkbenchAgentRun(records)?.status).toBe("pending");
    expect(selectLatestWorkbenchAgentResponse(records)?.answer).toBe("旧答复");
  });

  it("HTTP 请求失败时仍保留本次错误 envelope 的已完成工具结果", () => {
    const partial = response("");
    partial.tools = [{ name: "get_simulation_context", status: "ok", durationMs: 3, changes: [] }];
    const records = applyWorkbenchAgentError(
      appendWorkbenchAgentRun([], 1, "问题"),
      1,
      "模型超时",
      partial,
    );
    expect(selectLatestWorkbenchAgentRun(records)?.status).toBe("error");
    expect(selectLatestWorkbenchAgentResponse(records)?.tools[0]?.name).toBe(
      "get_simulation_context",
    );
  });

  it("新请求失败时保留此前成功的结构化结果", () => {
    let records = appendWorkbenchAgentRun([], 1, "第一次");
    records = applyWorkbenchAgentResponse(records, 1, response("可用结果"));
    records = appendWorkbenchAgentRun(records, 2, "第二次");
    records = applyWorkbenchAgentError(records, 2, "模型超时");
    expect(selectLatestWorkbenchAgentRun(records)?.error).toBe("模型超时");
    expect(selectLatestWorkbenchAgentResponse(records)?.answer).toBe("可用结果");
  });

  it("保留成功答复对应的草稿修订号和运行 ID", () => {
    let records = appendWorkbenchAgentRun([], 1, "解释结果", 7, "run-7");
    records = applyWorkbenchAgentResponse(records, 1, response("解释"));
    expect(selectLatestWorkbenchAgentResponseRecord(records)).toMatchObject({
      draftRevision: 7,
      selectedRunId: "run-7",
    });
  });
});
