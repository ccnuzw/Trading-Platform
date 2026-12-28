import { afterEach, describe, expect, it } from "bun:test";
import { ApiError } from "@/utils/api-error";
import { askWorkbenchAgent, WorkbenchAgentRequestError } from "@/api/workbench-agent";
import { cornSampleDraft } from "@/lib/simulation-sample";
import { assembleRunInput } from "@/lib/simulation";
import { http } from "@/utils/requests";

const originalPost = http.post.bind(http);
afterEach(() => {
  http.post = originalPost;
});

describe("askWorkbenchAgent", () => {
  it("maps run id, rule version, and change summary from structured tool data", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          answer: "ok",
          model: "m",
          tools: [
            {
              name: "run_simulation",
              status: "ok",
              duration_ms: 2,
              data: {
                run_id: "run-1",
                rule_version: "corn_basis_sale_v1",
                changes: ["future_spot 2400"],
              },
            },
          ],
        },
      },
    })) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    const result = await askWorkbenchAgent("分析", input, 4, null);
    expect(result.tools[0]?.runId).toBe("run-1");
    expect(result.tools[0]?.ruleVersion).toBe("corn_basis_sale_v1");
    expect(result.tools[0]?.changes).toEqual(["future_spot 2400"]);
  });

  it("retains tool failure and omits malformed reference metadata", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          tools: [
            { name: "query_market_quotes", status: "error", error: "上游不可用", data: "bad" },
          ],
        },
      },
    })) as typeof http.post;
    const result = await askWorkbenchAgent(
      "查行情",
      assembleRunInput(cornSampleDraft(), 1).input,
      1,
      null,
    );
    expect(result.tools[0]?.status).toBe("error");
    expect(result.tools[0]?.error).toBe("上游不可用");
    expect(result.tools[0]?.runId).toBeUndefined();
  });

  it("maps conflict tool failures without dropping the backend error message", async () => {
    http.post = (async () => ({
      data: {
        code: 0,
        msg: "ok",
        data: {
          tools: [
            {
              name: "run_simulation",
              status: "error",
              error: "草稿版本冲突，请刷新后重试",
              error_type: "conflict",
              duration_ms: 4,
            },
          ],
        },
      },
    })) as typeof http.post;
    const result = await askWorkbenchAgent(
      "重新计算",
      assembleRunInput(cornSampleDraft(), 1).input,
      1,
      null,
    );
    expect(result.tools[0]).toMatchObject({
      status: "error",
      errorType: "conflict",
      error: "草稿版本冲突，请刷新后重试",
    });
  });

  it("preserves structured tools attached to a failed HTTP response", async () => {
    http.post = (async () => {
      throw new ApiError(30004, "模型供应商响应超时", 503, "request-1", {
        answer: "",
        model: "m",
        tools: [
          {
            name: "get_simulation_context",
            status: "ok",
            duration_ms: 3,
            data: { rule_version: "corn_basis_sale_v1" },
          },
        ],
      });
    }) as typeof http.post;
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    try {
      await askWorkbenchAgent("分析", input, 4, null);
      throw new Error("expected Agent partial response error");
    } catch (error) {
      expect(error).toBeInstanceOf(WorkbenchAgentRequestError);
      expect((error as WorkbenchAgentRequestError).partialResponse.tools[0]).toMatchObject({
        name: "get_simulation_context",
        status: "ok",
        ruleVersion: "corn_basis_sale_v1",
      });
    }
  });

  it("rejects a draft revision that does not belong to the submitted snapshot", async () => {
    const input = assembleRunInput(cornSampleDraft(), 4).input;
    await expect(askWorkbenchAgent("分析", input, 5, null)).rejects.toThrow(
      "Agent 请求的草稿修订号与输入快照不匹配",
    );
  });
});
