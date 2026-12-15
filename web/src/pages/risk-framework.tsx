import { ActivityIcon, GaugeIcon, ShieldCheckIcon } from "lucide-react";

import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

const DIMENSIONS = [
  {
    title: "市场风险",
    description: "价格、基差、波动率与流动性变化带来的敞口。",
    icon: ActivityIcon,
  },
  { title: "经营约束", description: "库存、采购计划、保证金、现金流与履约压力。", icon: GaugeIcon },
  { title: "风险控制", description: "限额、压力测试、对冲效果与失败条件。", icon: ShieldCheckIcon },
] as const;

/** 风险领域模型尚未落地前的产品占位页。 */
export function RiskFrameworkPage() {
  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-5">
      <div className="space-y-2">
        <h2 className="text-2xl font-semibold tracking-tight">风险框架</h2>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          风险指标必须来自可解释、可重放的确定性计算；模型能力只用于受控解释，不替代核心计算。
        </p>
      </div>

      <div className="grid gap-3 md:grid-cols-3">
        {DIMENSIONS.map((item) => (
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
          <CardTitle>设计边界</CardTitle>
          <CardDescription>
            当前只固定风险管理训练的方向，不提前定义 VaR、保证金模型或特定交易所规则。
          </CardDescription>
        </CardHeader>
      </Card>
    </div>
  );
}
