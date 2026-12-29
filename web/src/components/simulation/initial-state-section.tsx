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

const SELECT_CLASS =
  "h-8 min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring dark:bg-input/30";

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
            价格与成本统一按含税口径；成交即视为已采，买入即默认用于本合同交付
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
            label="合同基差（含税口径）"
            unit="元/吨"
            inputMode="decimal"
            value={state.contractBasis}
            onChange={(value) => patch({ contractBasis: value })}
          />
          <SimulationField
            id="sim-purchased-tons"
            label="已成交采购数量"
            unit="吨"
            inputMode="numeric"
            value={state.purchasedTons}
            onChange={(value) => patch({ purchasedTons: value })}
          />
          <SimulationField
            id="sim-purchased-cost"
            label="已成交采购加权成本（含税）"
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
              label="起点采购参考价（含税）"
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

        <label className="flex min-w-0 max-w-[30rem] flex-col gap-1 text-[0.72rem] text-muted-foreground">
          代点价合同规则（无特殊条款时使用默认规则）
          <select
            className={SELECT_CLASS}
            value={state.substitutePricingRule?.type ?? "deadline_close_or_next_trading_day"}
            onChange={(event) =>
              patch({
                substitutePricingRule: {
                  type:
                    event.target.value === "contract_rule"
                      ? "contract_rule"
                      : "deadline_close_or_next_trading_day",
                  description: state.substitutePricingRule?.description ?? "",
                },
              })
            }
          >
            <option value="deadline_close_or_next_trading_day">
              默认：截止日收盘价（非交易日顺延）
            </option>
            <option value="contract_rule">合同另有明确代点价条款</option>
          </select>
        </label>
        {state.substitutePricingRule?.type === "contract_rule" && (
          <SimulationField
            id="sim-substitute-contract-rule"
            label="合同代点价条款描述（仍需提供本次实际采用价格）"
            value={state.substitutePricingRule.description}
            onChange={(description) =>
              patch({
                substitutePricingRule: { type: "contract_rule", description },
              })
            }
          />
        )}

        <div className="rounded-lg bg-muted/40 px-3 py-2 text-[0.72rem] leading-relaxed text-muted-foreground">
          <p>
            已采快照截止：
            {state.purchaseCutoffAt ||
              (state.startDate ? `${state.startDate} 00:00:00 Asia/Shanghai` : "随起始日确定")}
            。 仅纳入截止时点前已成交采购；截止时点当时及之后的成交不计入初始已采。
          </p>
          <p className="mt-1">
            默认逾期代点价规则：点价截止日指定合约官方收盘价；若截止日非交易日，使用其后第一个交易日官方收盘价。实际采用价格与业务日必须由情景显式输入。
          </p>
          <p className="mt-1">
            预计毛利仅包含销售收入 − 全部采购成本 +
            套保损益；首期不计运费、仓储、损耗、手续费、滑点、保证金、资金成本、质量扣款或额外税费调整。
          </p>
        </div>
      </CardContent>
    </Card>
  );
}
