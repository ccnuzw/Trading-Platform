import { BookOpenIcon, CircleDashedIcon, Layers3Icon } from "lucide-react";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

const ITEMS = [
  {
    title: "训练对象",
    description: "明确采购、套保、库存与风险管理训练面向的角色、目标和评价口径。",
    icon: BookOpenIcon,
  },
  {
    title: "场景体系",
    description: "定义商品、合约、企业约束、行情状态、事件和时间推进方式。",
    icon: Layers3Icon,
  },
  {
    title: "模拟闭环",
    description: "确定动作、结算、风险快照、评分、回放和复盘的数据合同。",
    icon: CircleDashedIcon,
  },
] as const;

/** 训练体系尚未落地前的产品占位页。 */
export function TrainingPlanningPage() {
  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-5">
      <div className="space-y-2">
        <h2 className="text-2xl font-semibold tracking-tight">训练规划</h2>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          当前先确定训练对象、场景结构和评价方式，不提前固化具体商品或单一玩法。
        </p>
      </div>

      <div className="grid gap-3 md:grid-cols-3">
        {ITEMS.map((item) => (
          <Card key={item.title}>
            <CardHeader>
              <item.icon className="mb-2 size-5 text-muted-foreground" aria-hidden />
              <CardTitle>{item.title}</CardTitle>
              <CardDescription>{item.description}</CardDescription>
            </CardHeader>
          </Card>
        ))}
      </div>

      <Card>
        <CardHeader>
          <CardTitle>当前状态</CardTitle>
          <CardDescription>总体设计确认前，本仓库不接入具体交易模拟业务。</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-sm leading-relaxed text-muted-foreground">
            后续实现应从可复现行情、确定性交易规则、经营约束和结构化复盘开始，再逐步扩展场景库与训练运营能力。
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
