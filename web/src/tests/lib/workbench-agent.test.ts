import { describe, expect, it } from "bun:test";

import type { WorkbenchAgentResponse } from "@/api/workbench-agent";
import {
  appendWorkbenchAgentRun,
  applyWorkbenchAgentError,
  applyWorkbenchAgentResponse,
  describeWorkbenchAgentBinding,
  retainCompletedWorkbenchAgentHistory,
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
    partial.tools = [
      {
        name: "get_simulation_context",
        status: "ok",
        durationMs: 3,
        changes: [],
        summary: {
          kind: "context",
          draftRevision: 1,
          scenarioCount: 0,
          strategyCount: 0,
          scenarios: [],
        },
      },
    ];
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

  it("草稿编辑后把旧答复明确判为过期，但保留其原始来源", () => {
    let records = appendWorkbenchAgentRun([], 1, "解释结果", 7, "run-7", 3);
    records = applyWorkbenchAgentResponse(records, 1, response("解释"), 3);
    const record = selectLatestWorkbenchAgentResponseRecord(records);
    expect(record).not.toBeNull();
    expect(describeWorkbenchAgentBinding(record!, 8, 3)).toBe("stale_draft");
    expect(record).toMatchObject({ draftRevision: 7, selectedRunId: "run-7", caseEpoch: 3 });
  });

  it("新案例开始后把旧案例答复判为上一案例", () => {
    let records = appendWorkbenchAgentRun([], 1, "旧案例问题", 4, null, 2);
    records = applyWorkbenchAgentResponse(records, 1, response("旧案例答复"), 2);
    const record = selectLatestWorkbenchAgentResponseRecord(records);
    expect(record).not.toBeNull();
    expect(describeWorkbenchAgentBinding(record!, 1, 3)).toBe("previous_case");
  });

  it("新案例只用本案例请求驱动当前状态，同时保留上一案例已完成答复", () => {
    let records = appendWorkbenchAgentRun([], 1, "旧案例问题", 4, null, 2);
    records = applyWorkbenchAgentResponse(records, 1, response("旧案例答复"), 2);
    records = appendWorkbenchAgentRun(records, 2, "旧案例未完成问题", 4, null, 2);

    const currentCaseRecords = records.filter((record) => record.caseEpoch === 3);
    expect(selectLatestWorkbenchAgentRun(currentCaseRecords)).toBeNull();
    expect(selectLatestWorkbenchAgentResponseRecord(records)?.response?.answer).toBe("旧案例答复");
  });

  it("上一案例错误不会成为新案例当前错误状态", () => {
    let records = appendWorkbenchAgentRun([], 1, "旧案例问题", 4, null, 2);
    records = applyWorkbenchAgentError(records, 1, "旧案例失败", null, 2);

    const currentCaseRecords = records.filter((record) => record.caseEpoch === 3);
    expect(selectLatestWorkbenchAgentRun(currentCaseRecords)).toBeNull();
  });

  it("MOCK1 答复在载入 MOCK2 后只作为上一案例历史保留", () => {
    let records = appendWorkbenchAgentRun([], 1, "MOCK1 问题", 3, null, 1);
    records = applyWorkbenchAgentResponse(records, 1, response("MOCK1 答复"), 1);

    const history = retainCompletedWorkbenchAgentHistory(records);
    const record = selectLatestWorkbenchAgentResponseRecord(history);

    expect(record?.response?.answer).toBe("MOCK1 答复");
    expect(describeWorkbenchAgentBinding(record!, 1, 2)).toBe("previous_case");
  });

  it("载入新 MOCK 后旧 pending/error 不会把新案例卡住", () => {
    let records = appendWorkbenchAgentRun([], 1, "已完成", 2, null, 1);
    records = applyWorkbenchAgentResponse(records, 1, response("历史答复"), 1);
    records = appendWorkbenchAgentRun(records, 2, "仍在查询", 2, null, 1);
    records = appendWorkbenchAgentRun(records, 3, "失败查询", 2, null, 1);
    records = applyWorkbenchAgentError(records, 3, "旧案例失败", null, 1);

    const history = retainCompletedWorkbenchAgentHistory(records);
    const currentCaseRecords = history.filter((record) => record.caseEpoch === 2);

    expect(selectLatestWorkbenchAgentRun(currentCaseRecords)).toBeNull();
    expect(history).toHaveLength(1);
    expect(history[0]?.response?.answer).toBe("历史答复");
  });

  it("晚于 caseEpoch 的旧案例响应不得写回记录", () => {
    const pending = appendWorkbenchAgentRun([], 1, "旧案例问题", 4, null, 2);
    const records = applyWorkbenchAgentResponse(pending, 1, response("迟到答复"), 3);
    expect(records[0]?.status).toBe("pending");
    expect(records[0]?.response).toBeNull();
  });
});
