import { ArrowRightIcon, CheckIcon, CircleDotIcon } from "lucide-react";
import { Link } from "react-router";

import { ChromePill, ChromeSeparator } from "@/components/chrome/chrome";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { version } from "@/constants/app";

const PRINCIPLES = [
  "用可复现的模拟场景训练连续决策",
  "把行情、头寸、现金流和风险拆开观察",
  "用结构化结算和复盘解释决策结果",
  "让商品、企业和市场状态可以组合扩展",
];

const ROADMAP = [
  { title: "确定训练对象", description: "明确学习者、培训者和团队管理者各自要完成的训练任务。" },
  { title: "建立场景模型", description: "定义商品、合约、企业约束、行情因子、事件和时间推进。" },
  { title: "实现模拟运行时", description: "保证动作、结算、风险快照和回放都能确定性重建。" },
];

/** 平台初始化阶段的概览页，说明当前边界和下一步设计入口。 */
export function OverviewPage() {
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-5">
      <section className="grid gap-6 rounded-2xl border border-border bg-card p-6 shadow-sm md:grid-cols-[1.25fr_0.75fr] md:p-8">
        <div className="flex flex-col gap-4">
          <ChromePill className="w-fit px-2.5 py-1">
            <CircleDotIcon className="size-3 text-status-success" />
            <span className="text-[0.72rem] text-muted-foreground">平台初始化期</span>
            <ChromeSeparator />
            <span className="text-[0.72rem] text-muted-foreground tabular-nums">v{version}</span>
          </ChromePill>
          <div className="space-y-3">
            <h2 className="max-w-2xl text-3xl font-semibold tracking-tight md:text-4xl">
              在可复现的市场里，练习每一个经营决定
            </h2>
            <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground md:text-base">
              Trading Platform
              面向采购、套保、库存和风险管理训练。先把场景、规则和复盘设计清楚，再让模拟运行承载真实的决策压力。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <Button size="lg" render={<Link to="/training" />}>
              查看训练规划
              <ArrowRightIcon data-icon="inline-end" />
            </Button>
            <Button size="lg" variant="outline" render={<Link to="/status" />}>
              查看平台状态
            </Button>
          </div>
        </div>

        <div className="flex flex-col justify-between gap-5 rounded-xl border border-border/80 bg-muted/40 p-5">
          <div>
            <p className="text-xs font-medium text-muted-foreground">训练闭环</p>
            <p className="mt-3 text-2xl font-semibold tracking-tight">学习 → 模拟 → 挑战 → 复盘</p>
          </div>
          <p className="text-sm leading-relaxed text-muted-foreground">
            每一次模拟都应当能回答发生了什么、为什么发生，以及在当时信息下还能怎样做。
          </p>
        </div>
      </section>

      <section className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {[
          { label: "当前阶段", value: "0", unit: "设计", hint: "先确认领域与场景边界" },
          { label: "运行基础", value: "2", unit: "端", hint: "backend · web" },
          { label: "业务状态", value: "待定", unit: "—", hint: "尚未接入具体模拟玩法" },
        ].map((item) => (
          <Card key={item.label} className="py-4">
            <CardHeader className="px-4 pb-1">
              <CardDescription className="text-[0.72rem]">{item.label}</CardDescription>
            </CardHeader>
            <CardContent className="px-4">
              <div className="flex items-baseline gap-1">
                <span className="text-2xl font-semibold tabular-nums">{item.value}</span>
                <span className="text-[0.75rem] text-muted-foreground">{item.unit}</span>
              </div>
              <p className="mt-1 text-[0.72rem] text-muted-foreground">{item.hint}</p>
            </CardContent>
          </Card>
        ))}
      </section>

      <section className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-[0.9rem]">平台原则</CardTitle>
            <CardDescription className="text-[0.75rem]">后续模拟业务都要遵守的边界</CardDescription>
          </CardHeader>
          <CardContent>
            <ul className="flex flex-col gap-3">
              {PRINCIPLES.map((item) => (
                <li key={item} className="flex gap-2 text-[0.8rem] leading-relaxed">
                  <CheckIcon className="mt-0.5 size-3.5 shrink-0 text-status-success" />
                  <span className="min-w-0 text-muted-foreground">{item}</span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-[0.9rem]">设计进行中</CardTitle>
            <CardDescription className="text-[0.75rem]">
              具体业务接入前先完成三项确认
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ol className="flex flex-col gap-3">
              {ROADMAP.map((item, index) => (
                <li key={item.title} className="flex gap-3 text-[0.8rem] leading-relaxed">
                  <span className="mt-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-full bg-muted text-[0.65rem] tabular-nums text-muted-foreground">
                    {index + 1}
                  </span>
                  <span className="min-w-0">
                    <strong className="font-medium">{item.title}</strong>
                    <span className="mt-0.5 block text-muted-foreground">{item.description}</span>
                  </span>
                </li>
              ))}
            </ol>
          </CardContent>
        </Card>
      </section>

      <p className="px-1 text-xs leading-relaxed text-muted-foreground">
        当前仓库只提供平台基础能力。真实交易执行、资金托管和实盘行情不属于当前产品边界。
      </p>
    </div>
  );
}
