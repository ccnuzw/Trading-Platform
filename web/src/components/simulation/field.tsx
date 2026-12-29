/**
 * 推演工作台共用的小件：带标签与单位的输入字段、价格来源标记、状态标记。
 *
 * 页面里的输入一律用这里：标签写进 `<label>`，单位写在标签里，读屏能读出「吨」「元/吨」。
 */
import type { ReactNode } from "react";

import type { PriceSource, PriceUsage } from "@/api/simulation";
import { Input } from "@/components/ui/input";
import { sourceLabel, usageLabel } from "@/lib/simulation";
import { cn } from "@/lib/utils";

/** 输入模式，决定移动端弹出的键盘。 */
type FieldInputMode = "text" | "decimal" | "numeric";

/** 带标签与单位的输入字段属性。 */
export interface SimulationFieldProps {
  /** 输入框 id，与 label 关联。 */
  id: string;
  /** 字段标签，同时是输入框的可访问名称。 */
  label: string;
  /** 单位；有单位时写进标签，读屏与悬停都能看到。 */
  unit?: string;
  /** 当前值。 */
  value: string;
  /** 值变化回调。 */
  onChange: (value: string) => void;
  /** 占位提示。 */
  placeholder?: string;
  /** 输入模式，移动端键盘用。 */
  inputMode?: FieldInputMode;
  /** 输入类型：文本或日期。 */
  type?: "text" | "date";
  /** 容器附加类名，用于控制所在栅格的跨度。 */
  className?: string;
  /** 输入框附加类名。 */
  inputClassName?: string;
}

/**
 * 带标签与单位的输入字段。
 *
 * @param props 字段属性
 * @returns 输入字段
 */
export function SimulationField({
  id,
  label,
  unit,
  value,
  onChange,
  placeholder,
  inputMode = "text",
  type = "text",
  className,
  inputClassName,
}: SimulationFieldProps) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-1", className)}>
      <label htmlFor={id} className="text-[0.72rem] leading-tight text-muted-foreground">
        {label}
        {unit ? `（${unit}）` : ""}
      </label>
      <Input
        id={id}
        type={type}
        value={value}
        inputMode={inputMode}
        placeholder={placeholder}
        className={cn("h-8 tabular-nums", inputClassName)}
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  );
}

/**
 * 价格来源与用途标记：让人看出这个价来自示例、人工输入、供应商还是 Agent，以及是参考报价还是假设。
 *
 * @param props.price 价格来源与用途
 * @returns 标记
 */
export function PriceSourceTag({
  price,
}: {
  price: { source: PriceSource; usage: PriceUsage; marketStatus?: "available" | "stale" };
}) {
  return (
    <span className="inline-flex shrink-0 items-center gap-1 text-[0.68rem] text-muted-foreground">
      <span className="rounded-full bg-muted px-1.5 py-0.5">
        {sourceLabel(price.source, price.usage)}
      </span>
      <span className="rounded-full bg-muted px-1.5 py-0.5">{usageLabel(price.usage)}</span>
      {price.marketStatus === "stale" ? (
        <span className="rounded-full bg-muted px-1.5 py-0.5">已过期</span>
      ) : null}
    </span>
  );
}

/** 状态标记的色调；颜色只是辅助，文字才是判据。 */
export type ChipTone = "neutral" | "success" | "warning" | "danger";

/** 状态标记：文字加一个色点，不只靠颜色表达状态。 */
export function StatusChip({ label, tone = "neutral" }: { label: string; tone?: ChipTone }) {
  const dot =
    tone === "success"
      ? "bg-status-success"
      : tone === "warning"
        ? "bg-status-warning"
        : tone === "danger"
          ? "bg-destructive"
          : "bg-muted-foreground";
  const box =
    tone === "success"
      ? "bg-status-success/10"
      : tone === "warning"
        ? "bg-status-warning/10"
        : tone === "danger"
          ? "bg-destructive/10"
          : "bg-muted";
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[0.68rem] whitespace-nowrap",
        box,
        tone === "danger" ? "text-destructive" : "text-foreground",
      )}
    >
      <span aria-hidden className={cn("size-1.5 rounded-full", dot)} />
      {label}
    </span>
  );
}

/**
 * 区块标题：主标加一句事实性的说明，说明写清这块管什么。
 *
 * @param props.title 主标
 * @param props.description 说明
 * @param props.action 右侧动作
 * @returns 标题块
 */
export function SectionHeading({
  title,
  description,
  action,
}: {
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-2">
      <div className="min-w-0">
        <h3 className="text-[0.95rem] font-medium">{title}</h3>
        <p className="mt-0.5 text-[0.75rem] leading-relaxed text-muted-foreground">{description}</p>
      </div>
      {action ? <div className="flex flex-wrap items-center gap-1.5">{action}</div> : null}
    </div>
  );
}
