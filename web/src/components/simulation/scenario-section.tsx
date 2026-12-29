/**
 * 未来情景区块：情景编辑、示例载入与按变化量展开。
 *
 * 情景是运行输入的一部分：编辑直接改草稿并递增草稿版本，页面据此判断结果是否已过期。
 */
import { PlusIcon, Trash2Icon } from "lucide-react";
import { useRef, useState } from "react";

import {
  expandSimulationScenarios,
  type ScenarioChangeField,
  type SimulationDraft,
  type SimulationExpansionInput,
  type SimulationPrice,
  type SimulationScenario,
  type SimulationScenarioExpansion,
  type SimulationSpotPrice,
  type SimulationVariationInput,
} from "@/api/simulation";
import { PriceSourceTag, SimulationField } from "@/components/simulation/field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { createEmptyScenario, uniqueId } from "@/lib/simulation";
import { cornSampleScenarios } from "@/lib/simulation-sample";

/** 未来情景区块属性。 */
interface ScenarioSectionProps {
  /** 当前草稿。 */
  draft: SimulationDraft;
  /** 草稿变化回调。 */
  onChange: (next: SimulationDraft) => void;
}

/** 选择框样式：与操作审计页保持一致。 */
const SELECT_CLASS =
  "h-8 min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring dark:bg-input/30";

/** 一个情景变体的编辑态：名称与逐项增减。 */
interface VariationDraft {
  /** 变体名称。 */
  name: string;
  /** 逐项增减。 */
  changes: { field: ScenarioChangeField; date: string; delta: string }[];
}

/** 新建一个空的变体编辑块。 */
function emptyVariation(): VariationDraft {
  return { name: "", changes: [{ field: "future_spot", date: "", delta: "" }] };
}

/** 把变体编辑态整理成可提交的显式变化列表。 */
function usableVariations(variations: VariationDraft[]): SimulationVariationInput[] {
  return variations
    .map((item) => ({
      name: item.name.trim(),
      changes: item.changes
        .map((change) => ({ ...change, date: change.date.trim(), delta: change.delta.trim() }))
        .filter((change) => change.date !== "" && change.delta !== ""),
    }))
    .filter((item) => item.name !== "" && item.changes.length > 0);
}

/** 展开请求完成后仍然对应当前草稿时可提交的结果。 */
interface CurrentExpansionAttempt {
  status: "current";
  nextDraft: SimulationDraft;
}

/** 展开请求等待期间输入发生变化时的废弃结果。 */
interface StaleExpansionAttempt {
  status: "stale";
  message: string;
}

type ExpansionAttempt = CurrentExpansionAttempt | StaleExpansionAttempt;

/** 当前可用于判断旧响应是否仍然有效的完整展开上下文。 */
interface ExpansionContext {
  draft: SimulationDraft;
  input: SimulationExpansionInput;
}

/**
 * 用请求发起时的完整输入快照执行展开，并只为仍匹配当前输入的响应生成新草稿。
 *
 * 导出用于组件级异步回归测试；调用方仍负责把 nextDraft 写回 React 状态。
 */
async function expandScenarioDraft(
  input: SimulationExpansionInput,
  getCurrentContext: () => ExpansionContext | null,
  expand: (
    input: SimulationExpansionInput,
  ) => Promise<SimulationScenarioExpansion> = expandSimulationScenarios,
): Promise<ExpansionAttempt> {
  const requestInput = structuredClone(input);
  const requestVersion = JSON.stringify(requestInput);
  const result = await expand(requestInput);
  const current = getCurrentContext();

  if (current === null || JSON.stringify(current.input) !== requestVersion) {
    return {
      status: "stale",
      message: "展开所用的初始状态、基准情景或变体在请求期间已变化，请重新展开",
    };
  }

  const existing = current.draft.scenarios.map((item) => item.id);
  const added = result.scenarios.map((item) => ({
    ...item,
    id: uniqueId(item.id, existing),
  }));

  return {
    status: "current",
    nextDraft: { ...current.draft, scenarios: [...current.draft.scenarios, ...added] },
  };
}

/** 把价格文本包成「人工假设」价格：情景里的未来价一律是假设。 */
function manualAssumption(amount: string): SimulationPrice {
  return { amount, usage: "assumption", source: "manual" };
}

/**
 * 单个情景卡片：名称、点价日、点价日期货价与各采购日价格。
 *
 * @param props.scenario 情景
 * @param props.onUpdate 情景变化回调
 * @param props.onRemove 删除回调
 * @returns 情景卡片
 */
function ScenarioCard({
  scenario,
  onUpdate,
  onRemove,
}: {
  scenario: SimulationScenario;
  onUpdate: (next: SimulationScenario) => void;
  onRemove: () => void;
}) {
  const label = scenario.name || scenario.id;

  /** 改一项价格：金额清空即视为缺价。 */
  const setSpotPrice = (index: number, amount: string) => {
    const next = scenario.futureSpotPrices.map((item, position) =>
      position === index
        ? { ...item, price: amount.trim() === "" ? null : manualAssumption(amount) }
        : item,
    );
    onUpdate({ ...scenario, futureSpotPrices: next });
  };

  const setSpotDate = (index: number, date: string) => {
    const next = scenario.futureSpotPrices.map((item, position) =>
      position === index ? { ...item, date } : item,
    );
    onUpdate({ ...scenario, futureSpotPrices: next });
  };

  const addSpotDate = () => {
    const next: SimulationSpotPrice[] = [...scenario.futureSpotPrices, { date: "", price: null }];
    onUpdate({ ...scenario, futureSpotPrices: next });
  };

  const removeSpotDate = (index: number) => {
    onUpdate({
      ...scenario,
      futureSpotPrices: scenario.futureSpotPrices.filter((_, position) => position !== index),
    });
  };

  return (
    <li className="flex flex-col gap-3 rounded-lg border border-border p-3">
      <div className="flex flex-wrap items-end gap-2.5">
        <SimulationField
          id={`sim-scenario-name-${scenario.id}`}
          label="情景名称"
          value={scenario.name}
          onChange={(value) => onUpdate({ ...scenario, name: value })}
          className="min-w-[7rem] flex-1"
        />
        <SimulationField
          id={`sim-scenario-pricing-date-${scenario.id}`}
          label={
            (scenario.pricingMethod ?? "customer_trade") === "substitute"
              ? "实际代点价业务日"
              : "客户实际点价日"
          }
          type="date"
          value={scenario.pricingDate}
          onChange={(value) => onUpdate({ ...scenario, pricingDate: value })}
          className="w-[9.5rem]"
        />
        <label className="flex h-8 items-center gap-1.5 text-[0.72rem] text-muted-foreground">
          <input
            type="checkbox"
            className="size-3.5 accent-primary"
            checked={scenario.selected}
            onChange={(event) => onUpdate({ ...scenario, selected: event.target.checked })}
          />
          参与比较
        </label>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={`删除情景 ${label}`}
          title={`删除情景 ${label}`}
          onClick={onRemove}
        >
          <Trash2Icon />
        </Button>
      </div>

      <div className="flex flex-wrap items-end gap-2.5">
        <label className="flex min-w-[10rem] flex-col gap-1 text-[0.72rem] text-muted-foreground">
          点价方式
          <select
            className={SELECT_CLASS}
            value={scenario.pricingMethod ?? "customer_trade"}
            onChange={(event) =>
              onUpdate({
                ...scenario,
                pricingMethod:
                  event.target.value === "substitute" ? "substitute" : "customer_trade",
              })
            }
          >
            <option value="customer_trade">客户正常点价</option>
            <option value="substitute">逾期代点价</option>
          </select>
        </label>
        <div className="flex min-w-[13rem] flex-col gap-1">
          <SimulationField
            id={`sim-scenario-futures-${scenario.id}`}
            label={
              (scenario.pricingMethod ?? "customer_trade") === "substitute"
                ? "代点价采用期货价"
                : "客户点价实际成交期货价"
            }
            unit="元/吨"
            inputMode="decimal"
            placeholder="缺价"
            value={scenario.pricingFutures?.amount ?? ""}
            onChange={(value) =>
              onUpdate({
                ...scenario,
                pricingFutures: value.trim() === "" ? null : manualAssumption(value),
              })
            }
            className="max-w-[13rem]"
          />
          {scenario.pricingFutures ? <PriceSourceTag price={scenario.pricingFutures} /> : null}
        </div>
      </div>
      <p className="text-[0.72rem] leading-relaxed text-muted-foreground">
        {(scenario.pricingMethod ?? "customer_trade") === "substitute"
          ? "默认代点价采用点价截止日指定合约官方收盘价；若截止日非交易日，输入其后第一个交易日官方收盘价，并把实际价格业务日填为点价日。"
          : "正常点价使用客户指令对应的实际成交价；来源不可查时必须作为显式人工或 Agent 假设。"}
      </p>

      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[0.72rem] text-muted-foreground">未来采购参考价</span>
          <Button size="xs" variant="outline" onClick={addSpotDate}>
            <PlusIcon />
            采购日
          </Button>
        </div>
        {scenario.futureSpotPrices.length === 0 && (
          <p className="text-[0.72rem] text-muted-foreground">还没有采购日价格</p>
        )}
        <ul className="flex flex-col gap-2">
          {scenario.futureSpotPrices.map((item, index) => (
            <li key={index} className="flex flex-wrap items-end gap-2">
              <SimulationField
                id={`sim-scenario-spot-date-${scenario.id}-${index}`}
                label="采购日"
                type="date"
                value={item.date}
                onChange={(value) => setSpotDate(index, value)}
                className="w-[9.5rem]"
              />
              <SimulationField
                id={`sim-scenario-spot-price-${scenario.id}-${index}`}
                label="采购参考价"
                unit="元/吨"
                inputMode="decimal"
                placeholder="缺价"
                value={item.price?.amount ?? ""}
                onChange={(value) => setSpotPrice(index, value)}
                className="w-[9rem]"
              />
              {item.price ? <PriceSourceTag price={item.price} /> : null}
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label={`删除采购日 ${item.date || "未填日期"}`}
                title="删除该采购日"
                onClick={() => removeSpotDate(index)}
              >
                <Trash2Icon />
              </Button>
            </li>
          ))}
        </ul>
      </div>
    </li>
  );
}

/**
 * 未来情景区块。
 *
 * @param props 区块属性
 * @returns 情景列表与展开面板
 */
export function ScenarioSection({ draft, onChange }: ScenarioSectionProps) {
  const [baseId, setBaseId] = useState("");
  const [variations, setVariations] = useState<VariationDraft[]>([emptyVariation()]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const draftRef = useRef(draft);
  draftRef.current = draft;
  const variationsRef = useRef(variations);
  variationsRef.current = variations;

  const scenarios = draft.scenarios;
  const baseScenario = scenarios.find((item) => item.id === baseId) ?? scenarios[0] ?? null;
  const baseScenarioRef = useRef(baseScenario);
  baseScenarioRef.current = baseScenario;

  const setScenarios = (next: SimulationScenario[]) => onChange({ ...draft, scenarios: next });

  const addScenario = () => {
    const id = uniqueId(
      "scenario",
      scenarios.map((item) => item.id),
    );
    setScenarios([...scenarios, createEmptyScenario(id)]);
  };

  const addExampleScenarios = () => {
    const existing = scenarios.map((item) => item.id);
    const added = cornSampleScenarios().map((item) => ({
      ...item,
      id: uniqueId(item.id, existing),
    }));
    setScenarios([...scenarios, ...added]);
  };

  const updateScenario = (index: number, next: SimulationScenario) => {
    setScenarios(scenarios.map((item, position) => (position === index ? next : item)));
  };

  const removeScenario = (index: number) => {
    setScenarios(scenarios.filter((_, position) => position !== index));
  };

  const updateVariation = (index: number, next: VariationDraft) => {
    setVariations(variations.map((item, position) => (position === index ? next : item)));
  };

  const expand = async () => {
    if (!baseScenario) {
      setError("先载入或新增一个基准情景");
      return;
    }
    const usable = usableVariations(variations);
    if (usable.length === 0) {
      setError("每个变体都要有名称和至少一项价格变化");
      return;
    }
    setLoading(true);
    setError("");
    const requestInput: SimulationExpansionInput = {
      initialState: draft.initialState,
      baseScenario,
      variations: usable,
    };
    try {
      const attempt = await expandScenarioDraft(requestInput, () => {
        const currentBase = baseScenarioRef.current;
        if (!currentBase) {
          return null;
        }
        const currentDraft = draftRef.current;
        return {
          draft: currentDraft,
          input: {
            initialState: currentDraft.initialState,
            baseScenario: currentBase,
            variations: usableVariations(variationsRef.current),
          },
        };
      });
      if (attempt.status === "stale") {
        setError(attempt.message);
        return;
      }
      onChange(attempt.nextDraft);
      setVariations([emptyVariation()]);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "情景展开失败，请稍后重试");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">未来情景</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            正常点价使用实际成交价，逾期可按明确规则代点价；缺价不插值、不猜测邻近价格
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={addExampleScenarios}>
            载入示例情景
          </Button>
          <Button size="sm" variant="outline" onClick={addScenario}>
            <PlusIcon />
            新增情景
          </Button>
        </div>
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        {scenarios.length === 0 ? (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-dashed border-border px-3 py-6">
            <p className="text-[0.85rem]">还没有情景</p>
            <p className="text-[0.75rem] text-muted-foreground">
              至少需要一个情景才能比较；可以载入示例情景或新增一个。
            </p>
            <Button size="xs" variant="outline" onClick={addExampleScenarios}>
              载入示例情景
            </Button>
          </div>
        ) : (
          <ul className="flex flex-col gap-2.5">
            {scenarios.map((scenario, index) => (
              <ScenarioCard
                key={scenario.id}
                scenario={scenario}
                onUpdate={(next) => updateScenario(index, next)}
                onRemove={() => removeScenario(index)}
              />
            ))}
          </ul>
        )}

        <details className="rounded-lg border border-border bg-muted/30 px-3 py-2">
          <summary className="cursor-pointer text-[0.75rem] text-muted-foreground">
            从基准情景按变化量展开
          </summary>
          <div className="mt-3 flex flex-col gap-3">
            <div className="flex flex-wrap items-end gap-2">
              <label className="flex min-w-[8rem] flex-1 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                基准情景
                <select
                  className={SELECT_CLASS}
                  value={baseScenario?.id ?? ""}
                  onChange={(event) => setBaseId(event.target.value)}
                >
                  {scenarios.length === 0 && <option value="">还没有情景</option>}
                  {scenarios.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name || item.id}
                    </option>
                  ))}
                </select>
              </label>
              <Button
                size="sm"
                variant="outline"
                onClick={() => setVariations([...variations, emptyVariation()])}
              >
                <PlusIcon />
                变体
              </Button>
            </div>

            {variations.map((variation, index) => (
              <div
                key={index}
                className="flex flex-col gap-2 rounded-lg border border-border p-2.5"
              >
                <div className="flex flex-wrap items-end gap-2">
                  <SimulationField
                    id={`sim-variation-name-${index}`}
                    label="变体名称"
                    value={variation.name}
                    onChange={(value) => updateVariation(index, { ...variation, name: value })}
                    className="min-w-[7rem] flex-1"
                  />
                  <Button
                    size="icon-xs"
                    variant="ghost"
                    aria-label={`删除变体 ${index + 1}`}
                    title="删除变体"
                    onClick={() =>
                      setVariations(variations.filter((_, position) => position !== index))
                    }
                  >
                    <Trash2Icon />
                  </Button>
                </div>
                <ul className="flex flex-col gap-2">
                  {variation.changes.map((change, changeIndex) => (
                    <li key={changeIndex} className="flex flex-wrap items-end gap-2">
                      <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                        价格项
                        <select
                          className={SELECT_CLASS}
                          value={change.field}
                          onChange={(event) => {
                            const field = event.target.value as ScenarioChangeField;
                            const next = variation.changes.map((item, position) =>
                              position === changeIndex
                                ? {
                                    ...item,
                                    field,
                                    date:
                                      field === "pricing_futures"
                                        ? (baseScenario?.pricingDate ?? "")
                                        : item.date,
                                  }
                                : item,
                            );
                            updateVariation(index, { ...variation, changes: next });
                          }}
                        >
                          <option value="future_spot">未来采购价</option>
                          <option value="pricing_futures">点价日期货价</option>
                        </select>
                      </label>
                      <SimulationField
                        id={`sim-change-date-${index}-${changeIndex}`}
                        label="业务日期"
                        type="date"
                        value={change.date}
                        onChange={(value) => {
                          const next = variation.changes.map((item, position) =>
                            position === changeIndex ? { ...item, date: value } : item,
                          );
                          updateVariation(index, { ...variation, changes: next });
                        }}
                        className="w-[9.5rem]"
                      />
                      <SimulationField
                        id={`sim-change-delta-${index}-${changeIndex}`}
                        label="变化量"
                        unit="元/吨"
                        inputMode="decimal"
                        placeholder="例如 50 或 -80"
                        value={change.delta}
                        onChange={(value) => {
                          const next = variation.changes.map((item, position) =>
                            position === changeIndex ? { ...item, delta: value } : item,
                          );
                          updateVariation(index, { ...variation, changes: next });
                        }}
                        className="w-[9rem]"
                      />
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={`删除第 ${changeIndex + 1} 项变化`}
                        title="删除该变化项"
                        onClick={() =>
                          updateVariation(index, {
                            ...variation,
                            changes: variation.changes.filter(
                              (_, position) => position !== changeIndex,
                            ),
                          })
                        }
                      >
                        <Trash2Icon />
                      </Button>
                    </li>
                  ))}
                </ul>
                <div>
                  <Button
                    size="xs"
                    variant="outline"
                    onClick={() =>
                      updateVariation(index, {
                        ...variation,
                        changes: [
                          ...variation.changes,
                          { field: "future_spot", date: "", delta: "" },
                        ],
                      })
                    }
                  >
                    <PlusIcon />
                    变化项
                  </Button>
                </div>
              </div>
            ))}

            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" disabled={loading} onClick={expand}>
                {loading ? "展开中…" : "展开情景"}
              </Button>
              {error !== "" && (
                <p role="alert" className="text-[0.75rem] text-destructive">
                  {error}
                </p>
              )}
            </div>
          </div>
        </details>
      </CardContent>
    </Card>
  );
}
