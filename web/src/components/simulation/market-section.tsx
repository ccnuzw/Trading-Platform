/**
 * 参考行情区块：选择服务端配置的行情来源，查询当前草稿在指定业务日期的报价，
 * 并把可用报价或过期旧价写入对应价格位置。
 *
 * 报价查询与采用都只改草稿；推演结果仍由运行比较生成新快照，已有结果保留原快照。
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { RefreshCwIcon, SearchIcon } from "lucide-react";

import {
  listMarketSources,
  queryMarketQuotes,
  type MarketQuote,
  type MarketQuoteResult,
  type MarketSource,
} from "@/api/market";
import type { SimulationDraft } from "@/api/simulation";
import { SimulationField, StatusChip } from "@/components/simulation/field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  adoptMarketQuote,
  buildMarketQueryTargets,
  isCurrentMarketTarget,
  marketFailureLabel,
  marketQuoteStatusLabel,
  marketQuoteStatusTone,
  priceTypeLabel,
  type MarketFuturesPriceType,
  type MarketQueryTarget,
} from "@/lib/market";
import { formatAmount } from "@/lib/simulation";
import { ApiError } from "@/utils/requests";

/** 参考行情区块属性。 */
interface MarketSectionProps {
  /** 当前草稿。 */
  draft: SimulationDraft;
  /** 草稿变化回调。 */
  onChange: (next: SimulationDraft) => void;
}

/** 来源加载状态。 */
type SourcesState = "loading" | "ok" | "error";

/** 报价查询状态。 */
type QueryState = "idle" | "loading" | "ok" | "error";

/** 一次查询的结果及其对应的查询目标。 */
interface QuerySnapshot {
  /** 标准化报价结果。 */
  result: MarketQuoteResult;
  /** 发起查询时的目标列表，用于按 queryIndex 找回目标。 */
  targets: MarketQueryTarget[];
}

/** 选择框样式：与工作台其他区块保持一致。 */
const SELECT_CLASS =
  "h-8 min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring dark:bg-input/30";

/**
 * 参考行情区块。
 *
 * @param props 区块属性
 * @returns 行情查询表单与结果
 */
export function MarketSection({ draft, onChange }: MarketSectionProps) {
  const [sources, setSources] = useState<MarketSource[]>([]);
  const [sourcesState, setSourcesState] = useState<SourcesState>("loading");
  const [sourcesError, setSourcesError] = useState("");
  const [sourceId, setSourceId] = useState("");
  const [businessDate, setBusinessDate] = useState("");
  const [asOf, setAsOf] = useState("");
  const [futuresPriceType, setFuturesPriceType] = useState<MarketFuturesPriceType>("futures_close");
  const [spotRegion, setSpotRegion] = useState("吉林");
  const [spotQuoteBasis, setSpotQuoteBasis] = useState("含税到厂");
  const [queryState, setQueryState] = useState<QueryState>("idle");
  const [queryError, setQueryError] = useState("");
  const [queryFailureCode, setQueryFailureCode] = useState(0);
  const [snapshot, setSnapshot] = useState<QuerySnapshot | null>(null);
  const [appliedMessage, setAppliedMessage] = useState("");
  const querySeqRef = useRef(0);
  const sourcesSeqRef = useRef(0);

  const loadSources = useCallback(async () => {
    const seq = sourcesSeqRef.current + 1;
    sourcesSeqRef.current = seq;
    setSourcesState("loading");
    setSourcesError("");
    try {
      const list = await listMarketSources();
      if (sourcesSeqRef.current !== seq) {
        return;
      }
      setSources(list);
      setSourcesState("ok");
      setSourceId((current) => current || list[0]?.id || "");
    } catch (error) {
      if (sourcesSeqRef.current !== seq) {
        return;
      }
      setSourcesState("error");
      setSourcesError(error instanceof ApiError ? error.message : "加载行情来源失败");
    }
  }, []);

  useEffect(() => {
    void loadSources();
  }, [loadSources]);

  const activeSourceId = sources.some((item) => item.id === sourceId)
    ? sourceId
    : (sources[0]?.id ?? "");
  const effectiveDate = businessDate || draft.initialState.startDate;

  const targets = useMemo(
    () =>
      buildMarketQueryTargets(draft, {
        businessDate: effectiveDate,
        futuresPriceType,
        spotRegion,
        spotQuoteBasis,
      }),
    [draft, effectiveDate, futuresPriceType, spotRegion, spotQuoteBasis],
  );

  const runQuery = useCallback(async () => {
    const seq = querySeqRef.current + 1;
    querySeqRef.current = seq;
    if (!activeSourceId) {
      setQueryState("error");
      setQueryFailureCode(0);
      setQueryError("服务端尚未配置可用的行情来源");
      return;
    }
    if (targets.length === 0) {
      setQueryState("error");
      setQueryFailureCode(0);
      setQueryError("当前草稿在该业务日期没有需要查询的价格");
      return;
    }
    setQueryState("loading");
    setQueryError("");
    setQueryFailureCode(0);
    try {
      const result = await queryMarketQuotes({
        dataSourceId: activeSourceId,
        businessDate: effectiveDate.trim() || undefined,
        asOf: asOf.trim() || undefined,
        items: targets.map((target) => target.item),
      });
      if (querySeqRef.current !== seq) {
        return;
      }
      setSnapshot({ result, targets });
      setQueryState("ok");
      setAppliedMessage("");
    } catch (error) {
      if (querySeqRef.current !== seq) {
        return;
      }
      setQueryState("error");
      setQueryFailureCode(error instanceof ApiError ? error.code : 0);
      setQueryError(error instanceof ApiError ? error.message : "行情查询失败，请稍后重试");
    }
  }, [activeSourceId, asOf, effectiveDate, targets]);

  const handleAdopt = (quote: MarketQuote, target: MarketQueryTarget) => {
    if (snapshot === null) {
      return;
    }
    if (!isCurrentMarketTarget(target, targets)) {
      setAppliedMessage("草稿中的行情目标已变化，请重新查询后采用");
      return;
    }
    const next = adoptMarketQuote(draft, target, quote, snapshot.result.dataSourceId);
    if (next === draft) {
      setAppliedMessage("报价无法写入当前草稿：目标已变化或报价不可用");
      return;
    }
    onChange(next);
    const revision = quote.revision ? `（修订 ${quote.revision}）` : "";
    const staleNote = quote.status === "stale" ? "，旧价按假设记录" : "";
    setAppliedMessage(`已采用 ${target.label}${revision}${staleNote}；运行比较后形成新快照`);
  };

  const failureLabel = marketFailureLabel(queryFailureCode);

  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <h3 className="text-[0.95rem] font-medium">参考行情</h3>
          <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">
            按服务端配置的来源查询报价，采用后写入草稿；修订价进入新快照，原快照保留可复算
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            size="sm"
            disabled={sourcesState !== "ok" || queryState === "loading" || targets.length === 0}
            onClick={() => void runQuery()}
          >
            <SearchIcon />
            {queryState === "loading" ? "查询中…" : "查询报价"}
          </Button>
        </div>
      </CardHeader>

      <CardContent className="flex flex-col gap-3">
        {sourcesState === "loading" && (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-8 w-56" />
            <Skeleton className="h-16 w-full" />
          </div>
        )}

        {sourcesState === "error" && (
          <div
            className="flex flex-col items-start gap-2 rounded-lg bg-destructive/5 px-3 py-2"
            role="alert"
          >
            <p className="text-[0.78rem] text-destructive">{sourcesError}</p>
            <Button size="xs" variant="outline" onClick={() => void loadSources()}>
              <RefreshCwIcon />
              重新加载来源
            </Button>
          </div>
        )}

        {sourcesState === "ok" && sources.length === 0 && (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-dashed border-border px-3 py-6">
            <p className="text-[0.85rem]">还没有配置行情来源</p>
            <p className="text-[0.75rem] text-muted-foreground">
              服务端未启用任何行情来源，仍可保留原输入或手工填写价格。
            </p>
            <Button size="xs" variant="outline" onClick={() => void loadSources()}>
              <RefreshCwIcon />
              重新加载来源
            </Button>
          </div>
        )}

        {sourcesState === "ok" && sources.length > 0 && (
          <>
            <div className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-2.5 lg:grid-cols-[repeat(4,minmax(0,1fr))]">
              <label className="flex min-w-0 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                行情来源
                <select
                  className={SELECT_CLASS}
                  value={activeSourceId}
                  onChange={(event) => setSourceId(event.target.value)}
                >
                  {sources.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name || item.id}
                    </option>
                  ))}
                </select>
              </label>
              <SimulationField
                id="sim-market-date"
                label="业务日期"
                type="date"
                value={effectiveDate}
                onChange={setBusinessDate}
              />
              <SimulationField
                id="sim-market-asof"
                label="查询时点（可选，RFC 3339）"
                placeholder="2027-03-01T16:00:00+08:00"
                value={asOf}
                onChange={setAsOf}
                className="col-span-2"
              />
              <label className="flex min-w-0 flex-col gap-1 text-[0.72rem] text-muted-foreground">
                期货价格类型
                <select
                  className={SELECT_CLASS}
                  value={futuresPriceType}
                  onChange={(event) =>
                    setFuturesPriceType(event.target.value as MarketFuturesPriceType)
                  }
                >
                  <option value="futures_close">期货收盘价</option>
                  <option value="futures_settlement">期货结算价</option>
                  <option value="futures_trade">期货成交价</option>
                </select>
              </label>
              <SimulationField
                id="sim-market-region"
                label="现货地区"
                value={spotRegion}
                onChange={setSpotRegion}
              />
              <SimulationField
                id="sim-market-basis"
                label="现货报价口径"
                value={spotQuoteBasis}
                onChange={setSpotQuoteBasis}
              />
            </div>

            <p className="text-[0.72rem] text-muted-foreground">
              业务日期 <span className="tabular-nums text-foreground">{effectiveDate || "—"}</span>{" "}
              共 <span className="tabular-nums text-foreground">{targets.length}</span> 项待查询价格
            </p>

            {targets.length === 0 && (
              <div className="rounded-lg border border-dashed border-border px-3 py-4">
                <p className="text-[0.8rem]">当前草稿在该业务日期没有需要查询的价格</p>
                <p className="mt-0.5 text-[0.72rem] text-muted-foreground">
                  可以切换业务日期，或先在初始状态与未来情景中填写日期。
                </p>
              </div>
            )}
          </>
        )}

        {queryState === "error" && (
          <div
            className="flex flex-col items-start gap-2 rounded-lg bg-destructive/5 px-3 py-2"
            role="alert"
          >
            <div className="flex flex-wrap items-center gap-1.5">
              {failureLabel !== "" && <StatusChip label={failureLabel} tone="danger" />}
              <p className="text-[0.78rem] text-destructive">{queryError}</p>
            </div>
            <p className="text-[0.72rem] text-muted-foreground">
              可以保留原输入、手工填写价格，或稍后重新查询。
            </p>
            <Button size="xs" variant="outline" onClick={() => void runQuery()}>
              <RefreshCwIcon />
              重新查询
            </Button>
          </div>
        )}

        {queryState === "loading" && (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-16 w-full" />
          </div>
        )}

        {queryState !== "loading" && snapshot !== null && (
          <section className="flex flex-col gap-2">
            {queryState === "error" && (
              <p role="status" className="text-[0.72rem] text-muted-foreground">
                以下为上次查询结果，当前查询未成功
              </p>
            )}
            <div className="flex flex-wrap items-center gap-1.5 text-[0.72rem] text-muted-foreground">
              <span>来源 {snapshot.result.sourceName || snapshot.result.dataSourceId || "—"}</span>
              <span aria-hidden>·</span>
              <span className="tabular-nums">
                业务日期 {snapshot.result.businessDate || effectiveDate || "—"}
              </span>
              {snapshot.result.asOf !== "" && (
                <>
                  <span aria-hidden>·</span>
                  <span className="tabular-nums">查询时点 {snapshot.result.asOf}</span>
                </>
              )}
              {snapshot.result.fallbackReason !== "" && (
                <StatusChip label="缓存旧价" tone="warning" />
              )}
            </div>
            {snapshot.result.fallbackReason !== "" && (
              <p className="text-[0.72rem] text-muted-foreground">
                上游失败（{snapshot.result.fallbackReason}
                ），展示最近一次成功报价；旧价需明确选用并记为假设。
              </p>
            )}
            {snapshot.result.quotes.length === 0 ? (
              <p className="text-[0.75rem] text-muted-foreground">来源没有返回报价</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {snapshot.result.quotes.map((quote) => {
                  const target = snapshot.targets[quote.queryIndex];
                  return (
                    <QuoteRow
                      key={`${quote.queryIndex}-${quote.instrument}-${quote.priceType}`}
                      quote={quote}
                      target={target}
                      onAdopt={() => target && handleAdopt(quote, target)}
                    />
                  );
                })}
              </ul>
            )}
          </section>
        )}

        {appliedMessage !== "" && (
          <p role="status" className="text-[0.72rem] text-muted-foreground">
            {appliedMessage}
          </p>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * 一项报价结果：状态、金额、来源元数据与采用动作。
 *
 * @param props.quote 标准化报价
 * @param props.target 对应的查询目标
 * @param props.onAdopt 采用回调
 * @returns 报价结果行
 */
function QuoteRow({
  quote,
  target,
  onAdopt,
}: {
  quote: MarketQuote;
  target: MarketQueryTarget | undefined;
  onAdopt: () => void;
}) {
  const canAdopt =
    target !== undefined &&
    (quote.status === "available" || quote.status === "stale") &&
    quote.amount.trim() !== "";
  const scope = [quote.region, quote.quoteBasis].filter(Boolean).join(" · ");
  return (
    <li className="flex flex-col gap-1.5 rounded-lg border border-border px-2.5 py-2">
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="min-w-0 text-[0.8rem] font-medium">
          {target?.label ?? quote.instrument}
        </span>
        <StatusChip
          label={marketQuoteStatusLabel(quote.status)}
          tone={marketQuoteStatusTone(quote.status)}
        />
        {quote.fromCache && <StatusChip label="缓存" tone="warning" />}
        <span className="ml-auto whitespace-nowrap text-[0.85rem] font-medium tabular-nums">
          {quote.amount ? `${formatAmount(quote.amount)} 元/吨` : "—"}
        </span>
        <Button
          size="xs"
          variant="outline"
          disabled={!canAdopt}
          title={canAdopt ? undefined : "缺价或无法映射的报价不能采用"}
          onClick={onAdopt}
        >
          {quote.status === "stale" ? "将旧价用作假设" : "采用报价"}
        </Button>
      </div>

      <div className="flex flex-wrap items-center gap-1.5 text-[0.72rem] text-muted-foreground">
        <span className="text-foreground">{quote.instrument || "—"}</span>
        <span>{priceTypeLabel(quote.priceType)}</span>
        {scope !== "" && <span>{scope}</span>}
        {quote.providerSymbol && <span>供应商代码 {quote.providerSymbol}</span>}
        {quote.providerQuoteId && <span>报价标识 {quote.providerQuoteId}</span>}
      </div>

      {(quote.message !== "" || quote.statusReason !== "") && (
        <p className="text-[0.72rem] leading-relaxed text-muted-foreground">
          {quote.message || quote.statusReason}
          {quote.message !== "" && quote.statusReason !== "" ? `（${quote.statusReason}）` : ""}
        </p>
      )}

      {(quote.revision ||
        quote.observedAt ||
        quote.availableAt ||
        quote.receivedAt ||
        quote.currency ||
        quote.unit) && (
        <div className="flex flex-wrap items-center gap-1.5 text-[0.7rem] text-muted-foreground">
          {quote.revision && <span>修订 {quote.revision}</span>}
          {quote.observedAt && <span className="tabular-nums">观测 {quote.observedAt}</span>}
          {quote.availableAt && <span className="tabular-nums">可得 {quote.availableAt}</span>}
          {quote.receivedAt && <span className="tabular-nums">接收 {quote.receivedAt}</span>}
          {quote.currency && quote.unit && <span>{`${quote.currency} ${quote.unit}`}</span>}
        </div>
      )}
    </li>
  );
}
