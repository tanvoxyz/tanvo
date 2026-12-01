// Charts: columns, lines and areas over a band of categories, drawn in SVG.
// Series take the chart colors in the order given, so a series keeps its color
// whatever is filtered out; hovering shows every value of a category; a
// visually hidden table carries the data for assistive technology.
import { type ReactNode, useCallback, useId, useRef, useState } from "react";
import { cx } from "./cx.tsx";
import { Loader } from "./loader.tsx";

/** A series of a chart. */
export interface ChartSeries {
  key: string;
  label: ReactNode;
  /** A CSS color; the chart color of the series' position by default. */
  color?: string;
}

/** The values of one category, by series key. */
export interface ChartDatum {
  /** The category label under the axis. */
  label: string;
  /** The category label in the tooltip and the table; label by default. */
  title?: string;
  values: Record<string, number | undefined>;
}

/** The chart color of series position i (0-based); six slots. */
export function chartColor(i: number): string {
  return `var(--tanvo-color-chart-${(i % 6) + 1})`;
}

const MARGIN = { top: 8, right: 8, bottom: 24, left: 48 };
const BAR_MAX = 24;

/** Rounds a step to 1, 2, 2.5 or 5 times a power of ten. */
function niceStep(range: number, count: number): number {
  const raw = range / Math.max(count, 1);
  const mag = 10 ** Math.floor(Math.log10(raw || 1));
  const norm = raw / mag;
  return (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 2.5 ? 2.5 : norm <= 5 ? 5 : 10) * mag;
}

/** The ticks of a value axis covering [min, max], always including zero. */
export function niceTicks(min: number, max: number, count = 4): number[] {
  const lo = Math.min(0, min);
  const hi = Math.max(0, max);
  if (lo === hi) return [0, 1];
  const step = niceStep(hi - lo, count);
  const ticks: number[] = [];
  for (let v = Math.floor(lo / step) * step; v < hi + step / 2; v += step) ticks.push(Number(v.toPrecision(12)));
  if (ticks[ticks.length - 1] < hi) ticks.push(ticks[ticks.length - 1] + step);
  return ticks;
}

function useWidth() {
  const [width, setWidth] = useState(0);
  const ro = useRef<ResizeObserver | null>(null);
  const ref = useCallback((el: HTMLElement | null) => {
    ro.current?.disconnect();
    ro.current = null;
    if (!el) return;
    ro.current = new ResizeObserver(([e]) => setWidth(Math.floor(e.contentRect.width)));
    ro.current.observe(el);
  }, []);
  return [ref, width] as const;
}

/** A chart of series over categories. */
export function Chart({
  kind = "bar",
  data,
  series,
  stacked,
  height = 220,
  format = (v) => String(v),
  formatTick,
  loading,
  className,
  label,
}: {
  kind?: "bar" | "line" | "area";
  data: ChartDatum[];
  series: ChartSeries[];
  /** Stacks bar series on each other. */
  stacked?: boolean;
  height?: number;
  /** Formats a value in the tooltip and the table. */
  format?: (v: number) => string;
  /** Formats a tick of the value axis; format by default. */
  formatTick?: (v: number) => string;
  loading?: boolean;
  className?: string;
  /** The accessible name of the chart. */
  label: string;
}) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  const clip = useId();
  const colors = series.map((s, i) => s.color ?? chartColor(i));
  const tick = formatTick ?? format;

  if (loading)
    return (
      <div className={className} style={{ height }}>
        <Loader compact className="size-full" />
      </div>
    );

  const totals = data.map((d) => series.map((s) => d.values[s.key] ?? 0));
  const extent = totals.flatMap((vs) => {
    if (!(kind === "bar" && stacked)) return vs;
    const pos = vs.filter((v) => v > 0).reduce((a, b) => a + b, 0);
    const neg = vs.filter((v) => v < 0).reduce((a, b) => a + b, 0);
    return [pos, neg];
  });
  const ticks = niceTicks(Math.min(0, ...extent), Math.max(0, ...extent));
  const lo = ticks[0];
  const hi = ticks[ticks.length - 1];
  const plotW = Math.max(0, width - MARGIN.left - MARGIN.right);
  const plotH = height - MARGIN.top - MARGIN.bottom;
  const y = (v: number) => MARGIN.top + plotH - ((v - lo) / (hi - lo)) * plotH;
  const band = data.length ? plotW / data.length : 0;
  const cx0 = (i: number) => MARGIN.left + band * i + band / 2;
  // Shows every nth category label so that labels do not collide.
  const every = Math.max(1, Math.ceil((data.length * 56) / Math.max(plotW, 1)));
  const grouped = kind === "bar" && !stacked && series.length > 1;
  const barW = Math.min(BAR_MAX, (band * 0.6) / (grouped ? series.length : 1));

  const bars = () =>
    data.map((d, i) => {
      let pos = 0;
      let neg = 0;
      return series.map((s, j) => {
        const v = d.values[s.key] ?? 0;
        if (v === 0) return null;
        let from: number;
        let to: number;
        if (stacked) {
          from = v > 0 ? pos : neg;
          to = from + v;
          if (v > 0) pos = to;
          else neg = to;
        } else {
          from = 0;
          to = v;
        }
        const x = grouped ? cx0(i) - (barW * series.length) / 2 + barW * j : cx0(i) - barW / 2;
        const top = Math.min(y(from), y(to));
        // A 2px surface gap between stacked segments and grouped bars.
        const gap = (stacked && from !== 0) || (grouped && j > 0) ? 2 : 0;
        const h = Math.max(1, Math.abs(y(to) - y(from)) - (stacked ? gap : 0));
        const outer = !stacked || to === (v > 0 ? pos : neg);
        const r = outer ? Math.min(4, h, (barW - gap) / 2) : 0;
        const w = barW - (grouped ? gap : 0);
        const left = x + (grouped ? gap : 0);
        const up = v > 0;
        const yTop = up ? top : top + (stacked ? gap : 0);
        // Rounded at the data end, square at the baseline.
        const path = up
          ? `M${left},${yTop + h}V${yTop + r}Q${left},${yTop} ${left + r},${yTop}H${left + w - r}Q${left + w},${yTop} ${left + w},${yTop + r}V${yTop + h}Z`
          : `M${left},${yTop}V${yTop + h - r}Q${left},${yTop + h} ${left + r},${yTop + h}H${left + w - r}Q${left + w},${yTop + h} ${left + w},${yTop + h - r}V${yTop}Z`;
        return (
          <path
            key={`${d.label}-${s.key}`}
            d={path}
            fill={colors[j]}
            opacity={hover === null || hover === i ? 1 : 0.45}
            className="transition-opacity duration-100"
          />
        );
      });
    });

  const lines = () =>
    series.map((s, j) => {
      const pts = data
        .map((d, i) => [cx0(i), d.values[s.key]] as const)
        .filter((p): p is readonly [number, number] => p[1] !== undefined);
      if (pts.length === 0) return null;
      const line = pts.map(([px, v], k) => `${k ? "L" : "M"}${px},${y(v)}`).join("");
      const area = `${line}L${pts[pts.length - 1][0]},${y(Math.max(lo, 0))}L${pts[0][0]},${y(Math.max(lo, 0))}Z`;
      return (
        <g key={s.key}>
          {kind === "area" && <path d={area} fill={colors[j]} opacity={0.1} />}
          <path d={line} fill="none" stroke={colors[j]} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
          {hover !== null && data[hover]?.values[s.key] !== undefined && (
            <circle
              cx={cx0(hover)}
              cy={y(data[hover].values[s.key] ?? 0)}
              r={4}
              fill={colors[j]}
              stroke="var(--tanvo-color-surface-raised)"
              strokeWidth={2}
            />
          )}
          {pts.length === 1 && <circle cx={pts[0][0]} cy={y(pts[0][1])} r={4} fill={colors[j]} />}
        </g>
      );
    });

  const tip = hover !== null ? data[hover] : undefined;
  const tipLeft = hover !== null ? cx0(hover) : 0;

  return (
    <div className={cx("flex flex-col gap-3", className)}>
      {series.length > 1 && (
        <ul className="flex flex-wrap gap-x-4 gap-y-1 text-caption text-fg-muted">
          {series.map((s, j) => (
            <li key={s.key} className="flex items-center gap-1.5">
              <span className="size-2 rounded-full" style={{ background: colors[j] }} aria-hidden />
              {s.label}
            </li>
          ))}
        </ul>
      )}
      <div ref={ref} className="relative w-full" style={{ height }}>
        {width > 0 && (
          <svg
            width={width}
            height={height}
            role="img"
            aria-label={label}
            className="block overflow-visible"
            onMouseMove={(e) => {
              const x = e.clientX - e.currentTarget.getBoundingClientRect().left - MARGIN.left;
              const i = Math.floor(x / band);
              setHover(band > 0 && x >= 0 && i < data.length ? i : null);
            }}
            onMouseLeave={() => setHover(null)}
          >
            <defs>
              <clipPath id={clip}>
                <rect x={MARGIN.left} y={MARGIN.top - 4} width={plotW} height={plotH + 8} />
              </clipPath>
            </defs>
            {ticks.map((t) => (
              <g key={t}>
                <line
                  x1={MARGIN.left}
                  x2={width - MARGIN.right}
                  y1={y(t)}
                  y2={y(t)}
                  stroke={t === 0 ? "var(--tanvo-color-border-strong)" : "var(--tanvo-color-divider)"}
                  strokeWidth={1}
                  shapeRendering="crispEdges"
                />
                <text
                  x={MARGIN.left - 8}
                  y={y(t)}
                  dy="0.32em"
                  textAnchor="end"
                  className="fill-fg-subtle text-[11px] tabular"
                >
                  {tick(t)}
                </text>
              </g>
            ))}
            {data.map((d, i) =>
              i % every === 0 ? (
                <text
                  key={d.label}
                  x={cx0(i)}
                  y={height - 6}
                  textAnchor="middle"
                  className="fill-fg-subtle text-[11px]"
                >
                  {d.label}
                </text>
              ) : null,
            )}
            {kind !== "bar" && hover !== null && (
              <line
                x1={tipLeft}
                x2={tipLeft}
                y1={MARGIN.top}
                y2={MARGIN.top + plotH}
                stroke="var(--tanvo-color-border-strong)"
                strokeWidth={1}
                shapeRendering="crispEdges"
              />
            )}
            <g clipPath={kind === "bar" ? undefined : `url(#${clip})`}>{kind === "bar" ? bars() : lines()}</g>
          </svg>
        )}
        {tip && (
          <div
            className="pointer-events-none absolute top-0 z-10 flex min-w-36 flex-col gap-1 rounded-md border border-border bg-overlay px-3 py-2 text-caption shadow-md"
            style={tipLeft > width / 2 ? { right: width - tipLeft + 12 } : { left: tipLeft + 12 }}
          >
            <span className="font-medium text-fg">{tip.title ?? tip.label}</span>
            {series.map((s, j) => (
              <span key={s.key} className="flex items-center justify-between gap-4 text-fg-muted">
                <span className="flex items-center gap-1.5">
                  <span className="size-2 rounded-full" style={{ background: colors[j] }} aria-hidden />
                  {s.label}
                </span>
                <span className="text-fg tabular">
                  {tip.values[s.key] === undefined ? "—" : format(tip.values[s.key] ?? 0)}
                </span>
              </span>
            ))}
          </div>
        )}
      </div>
      <table className="sr-only">
        <caption>{label}</caption>
        <thead>
          <tr>
            <th scope="col" />
            {series.map((s) => (
              <th key={s.key} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {data.map((d) => (
            <tr key={d.label}>
              <th scope="row">{d.title ?? d.label}</th>
              {series.map((s) => (
                <td key={s.key}>{d.values[s.key] === undefined ? "—" : format(d.values[s.key] ?? 0)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** A small trend line without axes, for a stat. */
export function Sparkline({
  values,
  color = chartColor(0),
  height = 32,
  className,
}: {
  values: number[];
  color?: string;
  height?: number;
  className?: string;
}) {
  const [ref, width] = useWidth();
  if (values.length < 2) return <div className={className} style={{ height }} />;
  const min = Math.min(...values);
  const max = Math.max(...values);
  const span = max - min || 1;
  const pts = values.map(
    (v, i) => [(i / (values.length - 1)) * (width - 4) + 2, height - 2 - ((v - min) / span) * (height - 4)] as const,
  );
  const line = pts.map(([x, y], i) => `${i ? "L" : "M"}${x},${y}`).join("");
  const last = pts[pts.length - 1];
  return (
    <div ref={ref} className={cx("w-full", className)} style={{ height }} aria-hidden>
      {width > 0 && (
        <svg width={width} height={height} className="block overflow-visible" aria-hidden>
          <path d={`${line}L${last[0]},${height}L${pts[0][0]},${height}Z`} fill={color} opacity={0.1} />
          <path d={line} fill="none" stroke={color} strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />
          <circle cx={last[0]} cy={last[1]} r={3} fill={color} />
        </svg>
      )}
    </div>
  );
}

// The ghost columns of an empty chart, as percents of its height.
const ghost = [35, 50, 42, 62, 55, 72, 64, 80, 70, 86, 78, 92];

/**
 * What a chart shows without data: faint gridlines and columns where the
 * chart would be, and the message over them.
 */
export function ChartEmpty({
  height = 220,
  icon,
  children,
  className,
}: {
  height?: number;
  icon?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={cx("relative overflow-hidden", className)} style={{ height }}>
      <div aria-hidden className="absolute inset-0 flex flex-col justify-between pb-px">
        {["g0", "g1", "g2", "g3", "g4"].map((k) => (
          <div key={k} className="border-t border-divider border-dashed" />
        ))}
      </div>
      <div aria-hidden className="absolute inset-x-2 bottom-0 flex h-[85%] items-end justify-between gap-2 opacity-70">
        {ghost.map((h) => (
          <div key={h} className="w-full max-w-6 rounded-t-xs bg-fill" style={{ height: `${h}%` }} />
        ))}
      </div>
      <div className="absolute inset-0 flex items-center justify-center bg-linear-to-t from-transparent via-background/40 to-transparent">
        <div className="flex flex-col items-center gap-2 rounded-lg border border-border bg-surface-raised px-4 py-3 text-callout text-fg-muted shadow-sm">
          {icon}
          {children}
        </div>
      </div>
    </div>
  );
}
