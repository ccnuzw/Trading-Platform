/**
 * 候选策略区块：按日期与档位生成候选，并展示去重结果与每个方案的参与状态。
 *
 * 生成档位只影响候选搜索范围，不属于运行输入；方案列表才是运行输入的一部分，
 * 所以改档位不递增草稿版本，改方案会。
 */
import { PlusIcon, Trash2Icon } from "lucide-react";

import type {
  SimulationCandidateAlias,
  SimulationCandidateScope,
  SimulationDraft,
  SimulationHedgeAction,
  SimulationStrategy,
  SimulationTierInput,
} from "@/api/simulation";
import { SimulationField } from "@/components/simulation/field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  createEmptyStrategy,
  formatInteger,
  participationReason,
  uniqueId,
} from "@/lib/simulation";

/** 候选生成的状态。 */
export type CandidateLoadState = "idle" | "loading" | "ok" | "error";

/** 候选策略区块属性。 */
interface StrategySectionProps {
  /** 当前草稿。 */
  draft: SimulationDraft;
  /** 草稿变化回调。 */
  onChange: (next: SimulationDraft) => void;
  /** 生成档位的原始输入。 */
  tierInput: SimulationTierInput;
  /** 档位输入变化回调。 */
  onTierInputChange: (next: SimulationTierInput) => void;
  /** 最近一次生成的范围。 */
  scope: SimulationCandidateScope | null;
  /** 最近一次生成的去重关联。 */
  aliases: SimulationCandidateAlias[];
  /** 最近一次生成的状态。 */
  state: CandidateLoadState;
  /** 最近一次生成的错误提示。 */
  error: string;
  /** 生成候选回调。 */
  onGenerate: () => void;
}

/**
 * 一个方案行：名称、批次、套保吨数、参与比较与对照选择。
 *
 * @param props.strategy 方案
 * @param props.isBaseline 是否被选为对照
 * @param props.reason 未参与比较的原因；参与比较时为 null
 * @param props.onUpdate 方案变化回调
 * @param props.onRemove 删除回调
 * @param props.onSelectBaseline 选为对照回调
 * @returns 方案行
 */
function StrategyRow({
  strategy,
  isBaseline,
  reason,
  onUpdate,
  onRemove,
  onSelectBaseline,
}: {
  strategy: SimulationStrategy;
  isBaseline: boolean;
  reason: string | null;
  onUpdate: (next: SimulationStrategy) => void;
  onRemove: () => void;
  onSelectBaseline: () => void;
}) {
  const label = strategy.name || strategy.id;

  const setBatch = (index: number, patch: Partial<{ date: string; tons: string }>) => {
    onUpdate({
      ...strategy,
      batches: strategy.batches.map((batch, position) =>
        position === index ? { ...batch, ...patch } : batch,
      ),
    });
  };

  const hedgeActions = strategy.hedgeActions ?? [];
  const setHedgeAction = (index: number, patch: Partial<SimulationHedgeAction>) => {
    onUpdate({
      ...strategy,
      hedgeActions: hedgeActions.map((action, position) =>
        position === index ? { ...action, ...patch } : action,
      ),
    });
  };

  return (
    <li className="flex flex-col gap-2.5 rounded-lg border border-border p-2.5">
      <div className="flex flex-wrap items-end gap-2.5">
        <label className="flex h-8 items-center gap-1.5 text-[0.72rem] text-muted-foreground">
          <input
            type="checkbox"
            className="size-3.5 accent-primary"
            checked={strategy.selected}
            aria-label={`${label} 参与比较`}
            onChange={(event) => onUpdate({ ...strategy, selected: event.target.checked })}
          />
          参与比较
        </label>
        <SimulationField
          id={`sim-strategy-name-${strategy.id}`}
          label="方案名称"
          value={strategy.name}
          onChange={(value) => onUpdate({ ...strategy, name: value })}
          className="min-w-[9rem] flex-1"
        />
        <label className="flex h-8 items-center gap-1.5 text-[0.72rem] text-muted-foreground">
          <input
            type="radio"
            name="sim-baseline-strategy"
            className="size-3.5 accent-primary"
            checked={isBaseline}
            aria-label={`${label} 作为对照`}
            onChange={onSelectBaseline}
          />
          对照
        </label>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={`删除方案 ${label}`}
          title={`删除方案 ${label}`}
          onClick={onRemove}
        >
          <Trash2Icon />
        </Button>
      </div>

      <div className="flex flex-wrap items-end gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-[0.72rem] leading-tight text-muted-foreground">
            采购批次（日期 · 吨）
          </span>
          <div className="flex flex-wrap items-end gap-1.5">
            {strategy.batches.length === 0 && (
              <span className="text-[0.72rem] leading-8 text-muted-foreground">无新增采购</span>
            )}
            {strategy.batches.map((batch, index) => (
              <div key={index} className="flex items-center gap-1">
                <Input
                  type="date"
                  className="h-8 w-[9.5rem] tabular-nums"
                  aria-label={`${label} 第 ${index + 1} 批采购日`}
                  value={batch.date}
                  onChange={(event) => setBatch(index, { date: event.target.value })}
                />
                <Input
                  className="h-8 w-[5.5rem] tabular-nums"
                  inputMode="numeric"
                  aria-label={`${label} 第 ${index + 1} 批吨数（吨）`}
                  value={batch.tons}
                  onChange={(event) => setBatch(index, { tons: event.target.value })}
                />
                <span className="text-[0.72rem] text-muted-foreground">吨</span>
                <Button
                  size="icon-xs"
                  variant="ghost"
                  aria-label={`删除 ${label} 第 ${index + 1} 批`}
                  title="删除该批次"
                  onClick={() =>
                    onUpdate({
                      ...strategy,
                      batches: strategy.batches.filter((_, position) => position !== index),
                    })
                  }
                >
                  <Trash2Icon />
                </Button>
              </div>
            ))}
            <Button
              size="xs"
              variant="outline"
              aria-label={`为 ${label} 添加采购批次`}
              onClick={() =>
                onUpdate({ ...strategy, batches: [...strategy.batches, { date: "", tons: "" }] })
              }
            >
              <PlusIcon />
              批次
            </Button>
          </div>
        </div>
        {hedgeActions.length === 0 && (
          <SimulationField
            id={`sim-strategy-hedge-${strategy.id}`}
            label="目标套保吨数（简化入口）"
            unit="吨"
            inputMode="numeric"
            value={strategy.targetHedgeTons}
            onChange={(value) => onUpdate({ ...strategy, targetHedgeTons: value })}
            className="w-[10.5rem]"
          />
        )}
      </div>

      <div className="flex flex-col gap-2 rounded-lg bg-muted/30 px-2.5 py-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <p className="text-[0.72rem] text-foreground">显式套保节点</p>
            <p className="text-[0.68rem] leading-relaxed text-muted-foreground">
              用实际建仓、平仓节点表达套保；移仓拆成同日先平旧合约、再开新合约。使用节点后不再使用目标套保吨数。
            </p>
          </div>
          <Button
            size="xs"
            variant="outline"
            onClick={() =>
              onUpdate({
                ...strategy,
                targetHedgeTons: "0",
                hedgeActions: [
                  ...hedgeActions,
                  {
                    date: "",
                    contractCode: "",
                    action: "open",
                    direction: "short",
                    lots: "",
                    price: { amount: "", usage: "assumption", source: "manual" },
                  },
                ],
              })
            }
          >
            <PlusIcon />
            套保节点
          </Button>
        </div>
        {hedgeActions.length > 0 && (
          <ul className="flex flex-col gap-2">
            {hedgeActions.map((action, index) => (
              <li key={index} className="flex flex-wrap items-end gap-1.5">
                <Input
                  type="date"
                  className="h-8 w-[9.5rem] tabular-nums"
                  aria-label={`${label} 第 ${index + 1} 个套保节点日期`}
                  value={action.date}
                  onChange={(event) => setHedgeAction(index, { date: event.target.value })}
                />
                <Input
                  className="h-8 w-[7.5rem] tabular-nums"
                  aria-label={`${label} 第 ${index + 1} 个套保节点合约`}
                  placeholder="C2705"
                  value={action.contractCode}
                  onChange={(event) => setHedgeAction(index, { contractCode: event.target.value })}
                />
                <label className="flex flex-col gap-1 text-[0.68rem] text-muted-foreground">
                  动作
                  <select
                    className="h-8 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
                    value={action.action}
                    onChange={(event) =>
                      setHedgeAction(index, {
                        action: event.target.value === "close" ? "close" : "open",
                      })
                    }
                  >
                    <option value="open">开空</option>
                    <option value="close">平空</option>
                  </select>
                </label>
                <Input
                  className="h-8 w-[5rem] tabular-nums"
                  inputMode="numeric"
                  aria-label={`${label} 第 ${index + 1} 个套保节点手数`}
                  placeholder="手数"
                  value={action.lots}
                  onChange={(event) => setHedgeAction(index, { lots: event.target.value })}
                />
                <Input
                  className="h-8 w-[7rem] tabular-nums"
                  inputMode="decimal"
                  aria-label={`${label} 第 ${index + 1} 个套保节点成交价（元/吨）`}
                  placeholder="成交价"
                  value={action.price.amount}
                  onChange={(event) =>
                    setHedgeAction(index, {
                      price: { amount: event.target.value, usage: "assumption", source: "manual" },
                    })
                  }
                />
                <span className="text-[0.68rem] text-muted-foreground">元/吨</span>
                <Button
                  size="icon-xs"
                  variant="ghost"
                  aria-label={`删除 ${label} 第 ${index + 1} 个套保节点`}
                  onClick={() =>
                    onUpdate({
                      ...strategy,
                      hedgeActions: hedgeActions.filter((_, position) => position !== index),
                    })
                  }
                >
                  <Trash2Icon />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </div>

      {reason !== null && (
        <p
          className="text-[0.72rem] leading-relaxed text-foreground"
          role={strategy.selected ? "status" : undefined}
        >
          {strategy.selected ? "当前不可算：" : "未参与："}
          {reason}
        </p>
      )}
    </li>
  );
}

/**
 * 候选策略区块。
 *
 * @param props 区块属性
 * @returns 档位表单与候选列表
 */
export function StrategySection({
  draft,
  onChange,
  tierInput,
  onTierInputChange,
  scope,
  aliases,
  state,
  error,
  onGenerate,
}: StrategySectionProps) {
  const strategies = draft.strategies;
  const strategyName = (id: string) => strategies.find((item) => item.id === id)?.name || id;

  const setStrategies = (next: SimulationStrategy[]) => onChange({ ...draft, strategies: next });

  const addManual = () => {
    const id = uniqueId(
      "manual",
      strategies.map((item) => item.id),
    );
    setStrategies([...strategies, createEmptyStrategy(id)]);
  };

  const updateStrategy = (index: number, next: SimulationStrategy) => {
    const patch: Partial<SimulationDraft> = {
      strategies: strategies.map((item, position) => (position === index ? next : item)),
    };
    // 取消勾选对照方案时同时清掉对照，避免提交一个未参与比较的对照。
    if (!next.selected && draft.baselineStrategyId === next.id) {
      patch.baselineStrategyId = null;
    }
    onChange({ ...draft, ...patch });
  };

  const removeStrategy = (index: number) => {
    const target = strategies[index];
    const next = strategies.filter((_, position) => position !== index);
    onChange({
      ...draft,
      strategies: next,
      baselineStrategyId:
        target && draft.baselineStrategyId === target.id ? null : draft.baselineStrategyId,
    });
  };

  const selectBaseline = (index: number) => {
    const target = strategies[index];
    if (!target) {
      return;
    }
    // 对照必须参与比较：选为对照时同时勾上参与比较。
    onChange({
      ...draft,
      baselineStrategyId: target.id,
      strategies: strategies.map((item, position) =>
        position === index ? { ...item, selected: true } : item,
      ),
    });
  };

  const tiers = (key: keyof SimulationTierInput) => (value: string) =>
    onTierInputChange({ ...tierInput, [key]: value });

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">候选策略</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            采购买入即默认交付；可用简化套保吨数或显式建平仓节点，显式节点支持移仓
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={addManual}>
            <PlusIcon />
            手工方案
          </Button>
          <Button size="sm" disabled={state === "loading"} onClick={onGenerate}>
            {state === "loading" ? "生成中…" : "生成候选"}
          </Button>
        </div>
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(5,minmax(0,1fr))]">
          <SimulationField
            id="sim-tier-dates"
            label="可采购日期"
            placeholder="2027-03-01, 2027-03-30"
            value={tierInput.purchaseDates}
            onChange={tiers("purchaseDates")}
            className="col-span-2"
          />
          <SimulationField
            id="sim-tier-early-date"
            label="分批较早采购日"
            type="date"
            value={tierInput.earlyDate}
            onChange={tiers("earlyDate")}
          />
          <SimulationField
            id="sim-tier-late-date"
            label="分批较晚采购日"
            type="date"
            value={tierInput.lateDate}
            onChange={tiers("lateDate")}
          />
          <SimulationField
            id="sim-tier-early-tons"
            label="分批首批吨数档位"
            unit="吨"
            placeholder="3500"
            value={tierInput.earlyTonsOptions}
            onChange={tiers("earlyTonsOptions")}
          />
          <SimulationField
            id="sim-tier-hedge-tons"
            label="套保吨数档位"
            unit="吨"
            placeholder="0, 3500"
            value={tierInput.hedgeTonsOptions}
            onChange={tiers("hedgeTonsOptions")}
          />
        </div>

        {state === "error" && error !== "" && (
          <div
            className="flex flex-col items-start gap-2 rounded-lg bg-destructive/5 px-3 py-2"
            role="alert"
          >
            <p className="text-[0.78rem] text-destructive">{error}</p>
            <Button size="xs" variant="outline" onClick={onGenerate}>
              调整档位后重试
            </Button>
          </div>
        )}

        {scope !== null && (
          <div className="flex flex-col gap-1.5 rounded-lg bg-muted/40 px-3 py-2 text-[0.72rem] leading-relaxed text-muted-foreground">
            <p>
              采购日 {scope.purchaseDates.join("、") || "—"}
              {scope.splitEarlyDate && scope.splitLateDate
                ? ` · 分批 ${scope.splitEarlyDate} 首批 ${scope.earlyTonsOptions.map(formatInteger).join("、")} 吨（${scope.splitLateDate} 补齐）`
                : ""}
              {" · "}套保档位 {scope.hedgeTonsOptions.map(formatInteger).join("、")} 吨
            </p>
            <p className="text-foreground">
              展开 {scope.generatedCount} 个 · 去重后 {scope.candidateCount} 个 · 合并{" "}
              {scope.duplicateCount} 个
            </p>
            {aliases.length > 0 && (
              <ul className="flex flex-col gap-1">
                {aliases.map((alias) => (
                  <li key={alias.strategyId}>
                    已合并：{alias.name} → {strategyName(alias.representativeId)}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {strategies.length === 0 ? (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-dashed border-border px-3 py-6">
            <p className="text-[0.85rem]">还没有候选方案</p>
            <p className="text-[0.75rem] text-muted-foreground">
              按采购日与档位生成，或手工新增一个方案。
            </p>
            <div className="flex flex-wrap gap-1.5">
              <Button
                size="xs"
                variant="outline"
                disabled={state === "loading"}
                onClick={onGenerate}
              >
                生成候选
              </Button>
              <Button size="xs" variant="outline" onClick={addManual}>
                手工方案
              </Button>
            </div>
          </div>
        ) : (
          <ul className="flex flex-col gap-2.5">
            {strategies.map((strategy, index) => (
              <StrategyRow
                key={strategy.id}
                strategy={strategy}
                isBaseline={draft.baselineStrategyId === strategy.id}
                reason={participationReason(strategy, draft)}
                onUpdate={(next) => updateStrategy(index, next)}
                onRemove={() => removeStrategy(index)}
                onSelectBaseline={() => selectBaseline(index)}
              />
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
