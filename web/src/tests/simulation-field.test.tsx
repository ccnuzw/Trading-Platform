import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";

import { PriceSourceTag } from "@/components/simulation/field";

describe("PriceSourceTag", () => {
  it("显示 Agent 建议与 Agent 假设标记且不混淆人工输入", () => {
    const referenceHtml = renderToStaticMarkup(
      <PriceSourceTag price={{ source: "agent", usage: "reference" }} />,
    );
    const assumptionHtml = renderToStaticMarkup(
      <PriceSourceTag price={{ source: "agent", usage: "assumption" }} />,
    );
    const manualHtml = renderToStaticMarkup(
      <PriceSourceTag price={{ source: "manual", usage: "assumption" }} />,
    );

    expect(referenceHtml).toContain("Agent建议");
    expect(referenceHtml).toContain("参考价");
    expect(assumptionHtml).toContain("Agent假设");
    expect(assumptionHtml).toContain("假设");
    expect(referenceHtml).not.toContain("人工输入");
    expect(assumptionHtml).not.toContain("人工输入");
    expect(manualHtml).toContain("人工输入");
    expect(manualHtml).not.toContain("Agent建议");
    expect(manualHtml).not.toContain("Agent假设");
  });

  it("stale 供应商价格明确显示已过期，available 不额外显示过期警告", () => {
    const staleHtml = renderToStaticMarkup(
      <PriceSourceTag price={{ source: "provider", usage: "assumption", marketStatus: "stale" }} />,
    );
    const availableHtml = renderToStaticMarkup(
      <PriceSourceTag
        price={{ source: "provider", usage: "reference", marketStatus: "available" }}
      />,
    );

    expect(staleHtml).toContain("供应商");
    expect(staleHtml).toContain("假设");
    expect(staleHtml).toContain("已过期");
    expect(availableHtml).toContain("供应商");
    expect(availableHtml).toContain("参考价");
    expect(availableHtml).not.toContain("已过期");
  });
});
