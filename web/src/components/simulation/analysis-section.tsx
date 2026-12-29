/**
 * 分析区块：切换点分析、毛利拆解、价格来源与计算限制。
 *
 * 切换点参数属于运行输入（改了就递增草稿版本），拆解与价格来源来自结果快照，
 * 两者不混用同一份数据。
 */
import { useState } from "react";

import type {
  SimulationBreakdown,
  SimulationDraft,
  SimulationRunOutcome,
  SimulationSwitchPointOutcome,
} from "@/api/simulation";
import { PriceSourceTag, SimulationField, StatusChip } from "@/components/simulation/field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { providerPriceDetail } from "@/lib/market";
import {
  entriesOfScenario,
  failureText,
  formatAmount,
  formatInteger,
  formatSignedYuanAmount,
  formatYuanAmount,
  sourceLabel,
  summarizeSwitchPoint,
  usageLabel,
} from "@/lib/simulation";

/** 分析区块属性。 */
interface AnalysisSectionProps {
  /** 当前草稿。 */
  draft: SimulationDraft;
  /** 草稿变化回调。 */
  onChange: (next: SimulationDraft) => void;
  /** 展示中的运行结果。 */
  outcome: SimulationRunOutcome | null;
}

/** 选择框样式。 */
const SELECT_CLASS =
  "h-8 min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring dark:bg-input/30";

/** 计算限制：首期规则与未计入项，属于事实说明而不是操作指引。 */
const LIMITS = [
  "采购与销售相关价格、合同基差和已采成本统一按含税口径输入，不做税口径转换。",
  "成交即视为已采；买入采购合同即默认用于本销售合同交付，数量按合同成交数量。",
  "采购价、点价价与套保节点价格必须显式输入，不插值、不猜价、不自动取邻近日期。",
  "套保可按实际建平仓节点记录；移仓拆成旧合约平仓与新合约开仓，损益连续累计。",
  "预计毛利 = 销售收入 − 全部采购成本 + 套保损益；不计运费、仓储、损耗、手续费、滑点、保证金、资金成本、质量扣款或其他费用调整。",
  "金额结果按完整精度计算，业务展示和验收最终四舍五入到人民币元。",
];

/** 一个数值项：标签、数值与单位。 */
function Stat({ label, value, unit }: { label: string; value: string; unit: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5 rounded-lg border border-border px-2.5 py-2">
      <span className="text-[0.7rem] leading-tight text-muted-foreground">{label}</span>
      <span className="text-[0.85rem] font-medium whitespace-nowrap tabular-nums">
        {value}
        <span className="ml-1 text-[0.7rem] font-normal text-muted-foreground">{unit}</span>
      </span>
    </div>
  );
}

/**
 * 毛利拆解：从销售单价到预计毛利，逐步列出收入、成本与套保。
 *
 * @param props.breakdown 金额明细
 * @param props.strategyName 方案名称
 * @param props.scenarioName 情景名称
 * @returns 拆解内容
 */
function Breakdown({
  breakdown,
  strategyName,
  scenarioName,
}: {
  breakdown: SimulationBreakdown;
  strategyName: string;
  scenarioName: string;
}) {
  return (
    <div className="flex flex-col gap-2.5">
      <p className="text-[0.75rem] text-muted-foreground">
        {scenarioName} · {strategyName}
      </p>
      <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2 lg:grid-cols-[repeat(4,minmax(0,1fr))]">
        <Stat label="销售单价" value={formatAmount(breakdown.saleUnitPrice)} unit="元/吨" />
        <Stat label="销售收入" value={formatYuanAmount(breakdown.saleRevenue)} unit="元" />
        <Stat label="已成交采购成本" value={formatYuanAmount(breakdown.purchasedCost)} unit="元" />
        <Stat
          label="新增采购成本"
          value={formatYuanAmount(breakdown.plannedPurchaseCost)}
          unit="元"
        />
        <Stat
          label="全部采购成本"
          value={formatYuanAmount(breakdown.totalPurchaseCost)}
          unit="元"
        />
        <Stat label="套保手数" value={formatInteger(breakdown.hedgeLots)} unit="手" />
        <Stat label="套保损益" value={formatSignedYuanAmount(breakdown.hedgePnl)} unit="元" />
        <Stat label="预计毛利" value={formatYuanAmount(breakdown.grossProfit)} unit="元" />
        <Stat label="未覆盖销售吨数" value={formatInteger(breakdown.uncoveredTons)} unit="吨" />
      </div>

      <div className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
        {breakdown.plannedPurchases.length === 0 ? (
          <p>本次方案没有新增采购批次</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {breakdown.plannedPurchases.map((item) => (
              <li key={`${item.date}-${item.tons}`} className="flex flex-wrap items-center gap-1.5">
                <span className="text-foreground">{item.date}</span>
                <span className="tabular-nums">{formatInteger(item.tons)} 吨</span>
                <span aria-hidden>×</span>
                <span className="tabular-nums">{formatAmount(item.price)} 元/吨</span>
                <span aria-hidden>=</span>
                <span className="tabular-nums">{formatYuanAmount(item.cost)} 元</span>
              </li>
            ))}
          </ul>
        )}
        {breakdown.hedge.actions.length > 0 ? (
          <ul className="flex flex-col gap-1" aria-label="套保节点明细">
            {breakdown.hedge.actions.map((action, index) => (
              <li
                key={`${action.date}-${action.contractCode}-${index}`}
                className="flex flex-wrap gap-1.5"
              >
                <span>{action.date}</span>
                <span>{action.contractCode}</span>
                <span>{action.action === "open" ? "开空" : "平空"}</span>
                <span className="tabular-nums">{formatInteger(action.lots)} 手</span>
                <span className="tabular-nums">{formatAmount(action.price)} 元/吨</span>
                <span className="tabular-nums">
                  实现损益 {formatSignedYuanAmount(action.realizedPnl)} 元
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="flex flex-wrap items-center gap-1.5">
            <span>套保 {breakdown.hedge.contractCode || "—"}</span>
            <span className="tabular-nums">
              {formatInteger(breakdown.hedge.lots)} 手 · 覆盖{" "}
              {formatInteger(breakdown.hedge.coveredTons)} 吨
            </span>
            <span className="tabular-nums">
              {breakdown.hedge.openDate} {formatAmount(breakdown.hedge.openReferencePrice)} 元/吨
              开仓 →{breakdown.hedge.closeDate} {formatAmount(breakdown.hedge.closeReferencePrice)}{" "}
              元/吨平仓
            </span>
          </p>
        )}
      </div>
    </div>
  );
}

/**
 * 切换点结论。
 *
 * @param props.result 切换点结果
 * @param props.nameOf 按方案标识取名称
 * @returns 结论
 */
function SwitchPointOutcomeView({
  result,
  nameOf,
}: {
  result: SimulationSwitchPointOutcome;
  nameOf: (strategyId: string) => string;
}) {
  const summary = summarizeSwitchPoint(result, nameOf);
  return (
    <div
      className={
        summary.available
          ? "flex flex-col gap-1 rounded-lg bg-muted/40 px-3 py-2"
          : "flex flex-col gap-1 rounded-lg bg-destructive/5 px-3 py-2"
      }
    >
      <div className="flex flex-wrap items-center gap-2">
        <StatusChip
          label={summary.available ? "切换点" : "无法分析"}
          tone={summary.available ? "success" : "danger"}
        />
        <span className="text-[0.78rem]">{summary.headline}</span>
      </div>
      {summary.details.length > 0 && (
        <ul className="flex flex-col gap-0.5 text-[0.72rem] leading-relaxed text-muted-foreground">
          {summary.details.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      )}
      <p className="text-[0.72rem] text-muted-foreground">
        分析区间 {formatAmount(result.lowerPrice)}–{formatAmount(result.upperPrice)} 元/吨 · 采购日{" "}
        {result.purchaseDate} · 原情景排名仍按原输入计算
      </p>
    </div>
  );
}

/**
 * 分析区块。
 *
 * @param props 区块属性
 * @returns 切换点、拆解、价格来源与计算限制
 */
export function AnalysisSection({ draft, onChange, outcome }: AnalysisSectionProps) {
  const [pickScenario, setPickScenario] = useState("");
  const [pickStrategy, setPickStrategy] = useState("");

  const submittedScenarios = outcome?.submitted.scenarios ?? [];
  const submittedStrategies = outcome?.submitted.strategies ?? [];
  const submittedName = (id: string) =>
    submittedStrategies.find((item) => item.id === id)?.name || id;

  const activeScenarioId = submittedScenarios.some((item) => item.id === pickScenario)
    ? pickScenario
    : (submittedScenarios[0]?.id ?? "");
  const activeStrategyId = submittedStrategies.some((item) => item.id === pickStrategy)
    ? pickStrategy
    : (submittedStrategies[0]?.id ?? "");
  const entry = outcome
    ? (entriesOfScenario(outcome, activeScenarioId).find(
        (item) => item.strategyId === activeStrategyId,
      ) ?? null)
    : null;

  const scenarioOptions = draft.scenarios.filter((item) => item.selected);
  const strategyOptions = draft.strategies.filter((item) => item.selected);

  const switchPoint = draft.switchPoint;
  const patchSwitchPoint = (patch: Partial<NonNullable<SimulationDraft["switchPoint"]>>) => {
    if (switchPoint === null) {
      return;
    }
    onChange({ ...draft, switchPoint: { ...switchPoint, ...patch } });
  };

  const addSwitchPoint = () => {
    const scenario = scenarioOptions[0] ?? draft.scenarios[0];
    const strategies = strategyOptions;
    onChange({
      ...draft,
      switchPoint: {
        scenarioId: scenario?.id ?? "",
        strategyAId: strategies[0]?.id ?? "",
        strategyBId: strategies[1]?.id ?? "",
        purchaseDate: "",
        lowerPrice: "",
        upperPrice: "",
      },
    });
  };

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">分析与口径</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            切换点比较同一情景中的两个固定方案；拆解与价格来源取自运行快照，金额显示到元
          </p>
        </div>
        {switchPoint === null ? (
          <Button size="sm" variant="outline" onClick={addSwitchPoint}>
            添加切换点分析
          </Button>
        ) : (
          <Button
            size="sm"
            variant="outline"
            onClick={() => onChange({ ...draft, switchPoint: null })}
          >
            移除切换点分析
          </Button>
        )}
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        {switchPoint !== null && (
          <section className="flex flex-col gap-2.5">
            <h4 className="text-[0.85rem] font-medium">切换点分析</h4>
            <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(6,minmax(0,1fr))]">
              <label className="flex min-w-0 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                情景
                <select
                  className={SELECT_CLASS}
                  value={switchPoint.scenarioId}
                  onChange={(event) => patchSwitchPoint({ scenarioId: event.target.value })}
                >
                  {scenarioOptions.length === 0 && <option value="">没有参与比较的情景</option>}
                  {scenarioOptions.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name || item.id}
                    </option>
                  ))}
                </select>
              </label>
              <label className="flex min-w-0 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                方案 A
                <select
                  className={SELECT_CLASS}
                  value={switchPoint.strategyAId}
                  onChange={(event) => patchSwitchPoint({ strategyAId: event.target.value })}
                >
                  {strategyOptions.length === 0 && <option value="">没有参与比较的方案</option>}
                  {strategyOptions.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name || item.id}
                    </option>
                  ))}
                </select>
              </label>
              <label className="flex min-w-0 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                方案 B
                <select
                  className={SELECT_CLASS}
                  value={switchPoint.strategyBId}
                  onChange={(event) => patchSwitchPoint({ strategyBId: event.target.value })}
                >
                  {strategyOptions.length === 0 && <option value="">没有参与比较的方案</option>}
                  {strategyOptions.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name || item.id}
                    </option>
                  ))}
                </select>
              </label>
              <SimulationField
                id="sim-switch-date"
                label="被分析的采购日"
                type="date"
                value={switchPoint.purchaseDate}
                onChange={(value) => patchSwitchPoint({ purchaseDate: value })}
              />
              <SimulationField
                id="sim-switch-lower"
                label="价格下限"
                unit="元/吨"
                inputMode="decimal"
                value={switchPoint.lowerPrice}
                onChange={(value) => patchSwitchPoint({ lowerPrice: value })}
              />
              <SimulationField
                id="sim-switch-upper"
                label="价格上限"
                unit="元/吨"
                inputMode="decimal"
                value={switchPoint.upperPrice}
                onChange={(value) => patchSwitchPoint({ upperPrice: value })}
              />
            </div>

            {outcome === null ? (
              <p className="text-[0.75rem] text-muted-foreground">运行后给出切换点结论</p>
            ) : outcome.switchPoint === null ? (
              <p className="text-[0.75rem] text-muted-foreground">本次运行未包含切换点分析</p>
            ) : (
              <SwitchPointOutcomeView result={outcome.switchPoint} nameOf={submittedName} />
            )}
          </section>
        )}

        <section className="flex flex-col gap-2.5">
          <h4 className="text-[0.85rem] font-medium">毛利拆解</h4>
          {outcome === null ? (
            <p className="text-[0.75rem] text-muted-foreground">运行后给出每个组合的金额明细</p>
          ) : (
            <>
              <div className="flex flex-wrap items-end gap-2.5">
                <label className="flex min-w-[8rem] flex-1 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                  情景
                  <select
                    className={SELECT_CLASS}
                    value={activeScenarioId}
                    onChange={(event) => setPickScenario(event.target.value)}
                  >
                    {submittedScenarios.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name || item.id}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="flex min-w-[10rem] flex-[1.4] flex-col gap-1 text-[0.72rem] text-muted-foreground">
                  方案
                  <select
                    className={SELECT_CLASS}
                    value={activeStrategyId}
                    onChange={(event) => setPickStrategy(event.target.value)}
                  >
                    {submittedStrategies.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name || item.id}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              {entry === null ? (
                <p className="text-[0.75rem] text-muted-foreground">该情景下没有这个方案的结果</p>
              ) : entry.breakdown === null ? (
                <div className="flex flex-col gap-1 rounded-lg bg-destructive/5 px-3 py-2">
                  <p className="text-[0.78rem] text-destructive">该组合不可计算</p>
                  <p className="text-[0.72rem] leading-relaxed text-muted-foreground">
                    {failureText(entry) || "未给出原因"}
                  </p>
                </div>
              ) : (
                <Breakdown
                  breakdown={entry.breakdown}
                  strategyName={submittedName(activeStrategyId)}
                  scenarioName={
                    submittedScenarios.find((item) => item.id === activeScenarioId)?.name ||
                    activeScenarioId
                  }
                />
              )}
            </>
          )}
        </section>

        {outcome !== null && (
          <section className="flex flex-col gap-2">
            <h4 className="text-[0.85rem] font-medium">价格来源</h4>
            <ul className="flex flex-col gap-1.5 text-[0.72rem]">
              <li className="flex flex-wrap items-center gap-1.5 rounded-lg border border-border px-2.5 py-2">
                <span className="text-foreground">起点采购参考价</span>
                <span className="tabular-nums">
                  {formatAmount(outcome.submitted.initialState.spotStart.amount)} 元/吨
                </span>
                <PriceSourceTag price={outcome.submitted.initialState.spotStart} />
                {outcome.submitted.initialState.spotStart.source === "provider" && (
                  <span className="text-muted-foreground">
                    {providerPriceDetail(outcome.submitted.initialState.spotStart)}
                  </span>
                )}
              </li>
              <li className="flex flex-wrap items-center gap-1.5 rounded-lg border border-border px-2.5 py-2">
                <span className="text-foreground">起点期货参考价</span>
                <span className="tabular-nums">
                  {formatAmount(outcome.submitted.initialState.futuresStart.amount)} 元/吨
                </span>
                <PriceSourceTag price={outcome.submitted.initialState.futuresStart} />
                {outcome.submitted.initialState.futuresStart.source === "provider" && (
                  <span className="text-muted-foreground">
                    {providerPriceDetail(outcome.submitted.initialState.futuresStart)}
                  </span>
                )}
              </li>
              {outcome.submitted.scenarios.map((scenario) => (
                <li
                  key={scenario.id}
                  className="flex flex-col gap-1 rounded-lg border border-border px-2.5 py-2"
                >
                  <span className="flex flex-wrap items-center gap-1.5">
                    <span className="text-foreground">{scenario.name || scenario.id}</span>
                    <span className="text-muted-foreground">
                      点价日 {scenario.pricingDate || "—"}
                    </span>
                  </span>
                  <span className="flex flex-wrap items-center gap-1.5 text-muted-foreground">
                    {(scenario.pricingMethod ?? "customer_trade") === "substitute"
                      ? "代点价采用期货价"
                      : "客户点价实际成交期货价"}
                    <span className="tabular-nums text-foreground">
                      {scenario.pricingFutures
                        ? `${formatAmount(scenario.pricingFutures.amount)} 元/吨`
                        : "缺价"}
                    </span>
                    {scenario.pricingFutures && (
                      <span className="text-muted-foreground">
                        {sourceLabel(scenario.pricingFutures.source, scenario.pricingFutures.usage)}
                        ·{usageLabel(scenario.pricingFutures.usage)}
                      </span>
                    )}
                    {scenario.pricingFutures?.source === "provider" && (
                      <span className="text-muted-foreground">
                        {providerPriceDetail(scenario.pricingFutures)}
                      </span>
                    )}
                  </span>
                  {scenario.futureSpotPrices.map((item) => (
                    <span
                      key={item.date}
                      className="flex flex-wrap items-center gap-1.5 text-muted-foreground"
                    >
                      {item.date || "未填日期"} 采购参考价
                      <span className="tabular-nums text-foreground">
                        {item.price ? `${formatAmount(item.price.amount)} 元/吨` : "缺价"}
                      </span>
                      {item.price && (
                        <span>
                          {sourceLabel(item.price.source, item.price.usage)}·
                          {usageLabel(item.price.usage)}
                        </span>
                      )}
                      {item.price?.source === "provider" && (
                        <span className="text-muted-foreground">
                          {providerPriceDetail(item.price)}
                        </span>
                      )}
                    </span>
                  ))}
                </li>
              ))}
            </ul>
          </section>
        )}

        <section className="flex flex-col gap-2">
          <h4 className="text-[0.85rem] font-medium">计算限制</h4>
          <ul className="flex list-disc flex-col gap-1 pl-4 text-[0.72rem] leading-relaxed text-muted-foreground">
            {LIMITS.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
        </section>
      </CardContent>
    </Card>
  );
}
