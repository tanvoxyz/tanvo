// The building blocks of the analytics pages: figures with their change,
// chart cards, tables of values by period, and the states of a report.
import { Card } from "@tanvo/ui/card";
import { type ChartDatum, Sparkline } from "@tanvo/ui/chart";
import { cx } from "@tanvo/ui/cx";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Skeleton } from "@tanvo/ui/skeleton";
import { Tooltip } from "@tanvo/ui/tooltip";
import type { ReactNode } from "react";
import type { Granularity } from "./-lib.ts";

/** A category of a chart and a column of a period table. */
export type Cat = { key: string; label: string; title: string };

/** Labels for the periods of a report, by first day (YYYY-MM-DD) or month (YYYY-MM). */
export function usePeriodLabels(granularity: Granularity) {
  const { locale } = useI18n();
  const fmt = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(locale, { timeZone: "UTC", ...o });
  const short = granularity === "month" ? fmt({ month: "short" }) : fmt({ month: "short", day: "numeric" });
  const long =
    granularity === "month"
      ? fmt({ month: "long", year: "numeric" })
      : granularity === "week"
        ? fmt({ month: "short", day: "numeric", year: "numeric" })
        : fmt({ weekday: "short", month: "short", day: "numeric", year: "numeric" });
  return (key: string): Cat => {
    const d = new Date(`${key.length === 7 ? `${key}-01` : key}T00:00:00Z`);
    if (granularity === "week") {
      const end = new Date(d.getTime() + 6 * 86_400_000);
      return { key, label: short.format(d), title: fmt({ month: "short", day: "numeric" }).formatRange(d, end) };
    }
    return { key, label: short.format(d), title: long.format(d) };
  };
}

/** Chart data from categories and the values of each series by category key. */
export function chartData(cats: readonly Cat[], series: Record<string, Map<string, number>>): ChartDatum[] {
  return cats.map((c) => ({
    label: c.label,
    title: c.title,
    values: Object.fromEntries(Object.entries(series).map(([k, m]) => [k, m.get(c.key) ?? 0])),
  }));
}

/** Whether every value of a chart is zero or missing. */
export const isEmpty = (data: readonly ChartDatum[]) => data.every((d) => Object.values(d.values).every((v) => !v));

/** A relative change: up in green, down in red (or the reverse with invert). */
export function Change({ value, label, invert }: { value: number | undefined; label?: ReactNode; invert?: boolean }) {
  const f = useFormat();
  if (value === undefined || !Number.isFinite(value)) return null;
  const up = value >= 0;
  const good = invert ? !up : up;
  return (
    <span className="flex flex-wrap items-center gap-1.5">
      <span
        className={cx(
          "inline-flex items-center gap-0.5 font-medium",
          value === 0 ? "text-fg-muted" : good ? "text-success-fg" : "text-danger-fg",
        )}
      >
        <Icon name={up ? "trendUp" : "trendDown"} size={12} />
        {f.percent(Math.abs(value), 1)}
      </span>
      {label}
    </span>
  );
}

/** A key figure: a label, a value, a change or hint, and a trend. */
export function Figure({
  label,
  value,
  hint,
  loading,
  trend,
  color,
  tone,
  info,
}: {
  label: ReactNode;
  value: ReactNode;
  hint?: ReactNode;
  loading?: boolean;
  trend?: number[];
  color?: string;
  tone?: "danger";
  /** An explanation of the figure, in a tooltip. */
  info?: ReactNode;
}) {
  return (
    <Card className="flex min-w-0 flex-col gap-2">
      <span className="flex items-center gap-1.5 text-callout text-fg-muted">
        {label}
        {info && (
          <Tooltip content={info}>
            <span className="text-fg-subtle">
              <Icon name="info" size={14} />
            </span>
          </Tooltip>
        )}
      </span>
      {loading ? (
        <Skeleton className="h-8 w-32" />
      ) : (
        <span className={cx("truncate text-title-1 tabular", tone === "danger" ? "text-danger-fg" : "text-fg")}>
          {value}
        </span>
      )}
      {loading ? (
        <Skeleton className="h-3.5 w-24" />
      ) : (
        hint && <span className="text-caption text-fg-muted">{hint}</span>
      )}
      {trend && !loading && trend.some((v) => v !== 0) && <Sparkline values={trend} color={color} className="mt-1" />}
    </Card>
  );
}

/** A row of figures. */
export function Figures({ children, count = 3 }: { children: ReactNode; count?: 2 | 3 | 4 | 5 }) {
  const cols = {
    2: "sm:grid-cols-2",
    3: "sm:grid-cols-3",
    4: "sm:grid-cols-2 xl:grid-cols-4",
    5: "sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5",
  }[count];
  return <div className={cx("grid gap-4", cols)}>{children}</div>;
}

/** A card holding a chart: its title, a description, controls and the chart. */
export function ChartCard({
  title,
  description,
  headline,
  actions,
  children,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  /** A figure under the title: the chart's total or latest value. */
  headline?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <Card className={cx("flex min-w-0 flex-col gap-4", className)}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 className="text-headline text-fg">{title}</h2>
          {description && <p className="text-caption text-fg-muted">{description}</p>}
          {headline && <div className="mt-2">{headline}</div>}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {children}
    </Card>
  );
}

/** The value of a chart card's headline, with its change. */
export function Headline({ value, change, loading }: { value: ReactNode; change?: ReactNode; loading?: boolean }) {
  if (loading) return <Skeleton className="h-7 w-36" />;
  return (
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <span className="text-title-2 text-fg tabular">{value}</span>
      {change && <span className="text-caption text-fg-muted">{change}</span>}
    </div>
  );
}

/** A row of a period table. */
export type PeriodRow = {
  key: string;
  label: ReactNode;
  /** The dot of the row's series in the chart. */
  color?: string;
  values: readonly (number | undefined)[];
  /** The row's total over the periods; none for balances. */
  total?: number;
  /** A total row, in bold. */
  strong?: boolean;
  /** A row under a total row. */
  indent?: boolean;
  /** Formats the row's values; the table's format by default. */
  format?: (v: number) => string;
};

/** A table of values by period: one row per series, one column per period, scrolling sideways. */
export function PeriodTable({
  cats,
  rows,
  format,
  loading,
  label,
}: {
  cats: readonly Cat[];
  rows: readonly PeriodRow[];
  format: (v: number) => string;
  loading?: boolean;
  label: string;
}) {
  const t = useT();
  if (loading) return <Skeleton className="h-28 w-full" />;
  if (cats.length === 0) return null;
  const hasTotal = rows.some((r) => r.total !== undefined);
  const cell = "h-9 px-3 text-right whitespace-nowrap tabular";
  return (
    <div className="-mx-5 overflow-x-auto border-t border-divider">
      <table aria-label={label} className="w-full border-separate border-spacing-0 text-callout">
        <thead>
          <tr>
            <th
              scope="col"
              className="sticky left-0 z-10 h-9 min-w-44 border-b border-divider bg-surface pr-3 pl-5 text-left text-caption font-medium text-fg-muted"
            >
              {t("analytics.period")}
            </th>
            {cats.map((c) => (
              <th
                key={c.key}
                scope="col"
                title={c.title}
                className={cx(cell, "border-b border-divider text-caption font-medium text-fg-muted")}
              >
                {c.label}
              </th>
            ))}
            {hasTotal && (
              <th scope="col" className={cx(cell, "border-b border-divider pr-5 text-caption font-medium text-fg")}>
                {t("analytics.total")}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const fmt = r.format ?? format;
            return (
              <tr key={r.key} className="hover:bg-fill/60">
                <th
                  scope="row"
                  className={cx(
                    "sticky left-0 z-10 h-9 border-b border-divider bg-surface pr-3 text-left whitespace-nowrap",
                    r.indent ? "pl-8 font-normal text-fg-muted" : "pl-5",
                    r.strong ? "font-medium text-fg" : "font-normal",
                  )}
                >
                  <span className="flex items-center gap-2">
                    {r.color && <span className="size-2 shrink-0 rounded-full" style={{ background: r.color }} />}
                    {r.label}
                  </span>
                </th>
                {cats.map((c, i) => {
                  const v = r.values[i];
                  return (
                    <td
                      key={c.key}
                      className={cx(
                        cell,
                        "border-b border-divider",
                        !v ? "text-fg-subtle" : r.strong ? "font-medium text-fg" : "text-fg",
                      )}
                    >
                      {v === undefined ? "—" : fmt(v)}
                    </td>
                  );
                })}
                {hasTotal && (
                  <td className={cx(cell, "border-b border-divider pr-5 font-medium text-fg")}>
                    {r.total === undefined ? "" : fmt(r.total)}
                  </td>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

/** A share of a whole, as a percentage and a bar. */
export function Share({ value }: { value: string | number | undefined }) {
  const f = useFormat();
  const v = Math.max(0, Math.min(1, Number(value ?? 0)));
  return (
    <span className="flex items-center justify-end gap-2">
      <span className="hidden h-1.5 w-16 overflow-hidden rounded-full bg-fill sm:block">
        <span className="block h-full rounded-full bg-accent" style={{ width: `${v * 100}%` }} />
      </span>
      <span className="w-12 text-right text-caption text-fg-muted tabular">{f.percent(v, 1)}</span>
    </span>
  );
}

/** What a chart shows without data in the period. */
export function NoData({ height = 220, children }: { height?: number; children?: ReactNode }) {
  const t = useT();
  return (
    <div
      className="flex flex-col items-center justify-center gap-2 rounded-md bg-fill/50 text-callout text-fg-muted"
      style={{ height }}
    >
      <Icon name="analytics" size={20} className="text-fg-subtle" />
      {children ?? t("analytics.noData")}
    </div>
  );
}

/** A report that needs the analytics service, when it is not available. */
export function NeedsService({ title, description }: { title: ReactNode; description: ReactNode }) {
  const t = useT();
  return (
    <Card>
      <EmptyState
        icon="lock"
        title={title}
        description={
          <>
            {description} {t("analytics.needsServiceHint")}
          </>
        }
      />
    </Card>
  );
}

/** The placeholder of a report while the analytics service is being checked. */
export function ReportSkeleton() {
  return (
    <div className="flex flex-col gap-5">
      <Skeleton className="h-control-small w-96 max-w-full" />
      <div className="grid gap-4 sm:grid-cols-3">
        <Skeleton className="h-28" />
        <Skeleton className="h-28" />
        <Skeleton className="h-28" />
      </div>
      <Skeleton className="h-80" />
    </div>
  );
}
