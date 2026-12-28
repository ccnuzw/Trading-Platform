/**
 * 初始状态区块：销售、合同、已采状态、起点价格与期货合约。
 *
 * 这里每个值都会进入运行快照，所以编辑直接改草稿，不另存一份中间状态。
 */
import type { SimulationInitialState } from "@/api/simulation";
import { PriceSourceTag, SimulationField } from "@/components/simulation/field";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { parseIntegerText } from "@/api/simulation";
import { formatInteger } from "@/lib/simulation";

/** 初始状态区块属性。 */
interface InitialStateSectionProps {
  /** 当前初始状态。 */
  state: SimulationInitialState;
  /** 初始状态变化回调。 */
  onChange: (next: SimulationInitialState) => void;
}

/** 把一段价格文本包成「人工输入」价格：编辑过的值不再是示例。 */
function manualPrice(amount: string) {
  return { amount, usage: "reference" as const, source: "manual" as const };
}

/**
 * 初始状态区块。
 *
 * @param props 区块属性
 * @returns 初始状态表单
 */
export function InitialStateSection({ state, onChange }: InitialStateSectionProps) {
  const saleTons = parseIntegerText(state.saleTons);
  const purchasedTons = parseIntegerText(state.purchasedTons);
  const remainingTons =
    saleTons !== null && purchasedTons !== null ? saleTons - purchasedTons : null;

  /** 改一个字段：其余字段原样保留。 */
  const patch = (next: Partial<SimulationInitialState>) => onChange({ ...state, ...next });

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">初始状态</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            起点价格由所有情景共享，采购批次必须在起始日与交付截止日之间
          </p>
        </div>
        {remainingTons !== null && (
          <p className="text-[0.75rem] text-muted-foreground">
            待采数量
            <span className="ml-1.5 text-[0.95rem] font-medium text-foreground tabular-nums">
              {formatInteger(remainingTons)}
            </span>
            <span className="ml-1">吨</span>
          </p>
        )}
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(4,minmax(0,1fr))]">
          <SimulationField
            id="sim-start-date"
            label="推演起始日"
            type="date"
            value={state.startDate}
            onChange={(value) => patch({ startDate: value })}
          />
          <SimulationField
            id="sim-pricing-start"
            label="点价窗口开始日"
            type="date"
            value={state.pricingStartDate}
            onChange={(value) => patch({ pricingStartDate: value })}
          />
          <SimulationField
            id="sim-pricing-deadline"
            label="点价截止日"
            type="date"
            value={state.pricingDeadline}
            onChange={(value) => patch({ pricingDeadline: value })}
          />
          <SimulationField
            id="sim-delivery-deadline"
            label="交付截止日"
            type="date"
            value={state.deliveryDeadline}
            onChange={(value) => patch({ deliveryDeadline: value })}
          />
        </div>

        <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(4,minmax(0,1fr))]">
          <SimulationField
            id="sim-sale-tons"
            label="销售数量"
            unit="吨"
            inputMode="numeric"
            value={state.saleTons}
            onChange={(value) => patch({ saleTons: value })}
          />
          <SimulationField
            id="sim-contract-basis"
            label="合同基差"
            unit="元/吨"
            inputMode="decimal"
            value={state.contractBasis}
            onChange={(value) => patch({ contractBasis: value })}
          />
          <SimulationField
            id="sim-purchased-tons"
            label="已采购数量"
            unit="吨"
            inputMode="numeric"
            value={state.purchasedTons}
            onChange={(value) => patch({ purchasedTons: value })}
          />
          <SimulationField
            id="sim-purchased-cost"
            label="已采购加权成本"
            unit="元/吨"
            inputMode="decimal"
            value={state.purchasedUnitCost}
            onChange={(value) => patch({ purchasedUnitCost: value })}
          />
        </div>

        <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(4,minmax(0,1fr))]">
          <div className="flex min-w-0 flex-col gap-1">
            <SimulationField
              id="sim-spot-start"
              label="起点采购参考价"
              unit="元/吨"
              inputMode="decimal"
              value={state.spotStart.amount}
              onChange={(value) => patch({ spotStart: manualPrice(value) })}
            />
            <PriceSourceTag price={state.spotStart} />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <SimulationField
              id="sim-futures-start"
              label="起点期货参考价"
              unit="元/吨"
              inputMode="decimal"
              value={state.futuresStart.amount}
              onChange={(value) => patch({ futuresStart: manualPrice(value) })}
            />
            <PriceSourceTag price={state.futuresStart} />
          </div>
          <SimulationField
            id="sim-contract-code"
            label="期货合约代码"
            value={state.futuresContractCode}
            onChange={(value) => patch({ futuresContractCode: value })}
          />
          <SimulationField
            id="sim-multiplier"
            label="合约乘数"
            unit="吨/手"
            inputMode="numeric"
            value={state.contractMultiplier}
            onChange={(value) => patch({ contractMultiplier: value })}
          />
        </div>
      </CardContent>
    </Card>
  );
}
