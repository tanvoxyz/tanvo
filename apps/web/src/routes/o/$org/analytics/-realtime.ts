// The state of the real-time usage pages: their window, auto-refresh and
// dimension search params, the clock that moves the window, and how the
// reports' answers become chart data.

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { useNavigate, useSearch } from "@tanstack/react-router";
import {
  type RealtimeUsageDimension,
  RealtimeUsageGranularity,
  type RealtimeUsageSpan,
} from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { useEffect, useState } from "react";
import type { AnalyticsSearch } from "./-lib.ts";

export const WINDOWS = ["6h", "12h", "24h", "custom"] as const;
export type RealtimeWindow = (typeof WINDOWS)[number];

/** The auto-refresh intervals, in seconds; 0 is off. */
export const REFRESHES = [0, 1, 5, 10] as const;
export type Refresh = (typeof REFRESHES)[number];

/** The window the reports read when nothing is picked. */
export const DEFAULT_WINDOW: RealtimeWindow = "24h";
/** The auto-refresh interval when nothing is picked (lago-front cad016b52). */
export const DEFAULT_REFRESH: Refresh = 1;
/** The longest custom window, in milliseconds: 31 days. */
export const MAX_WINDOW_MS = 31 * 86_400_000;

/** The search params of the real-time usage pages, beside the analytics ones. */
export type RealtimeSearch = {
  window?: RealtimeWindow;
  /** The start of a custom window, an ISO instant. */
  start?: string;
  /** The end of a custom window, an ISO instant. */
  end?: string;
  refresh?: Refresh;
  /** The dimension keys a metric page keeps. */
  dims?: string[];
};

const instant = (v: unknown) =>
  typeof v === "string" && v.length <= 40 && !Number.isNaN(Date.parse(v)) ? new Date(v).toISOString() : undefined;

/** Validates the search params of the real-time usage pages. */
export function realtimeSearch(s: Record<string, unknown>): RealtimeSearch {
  const refresh = typeof s.refresh === "number" ? s.refresh : Number(s.refresh);
  const dims = Array.isArray(s.dims)
    ? s.dims.filter((d): d is string => typeof d === "string" && d.length <= 4096)
    : [];
  return {
    window: WINDOWS.find((w) => w === s.window),
    start: instant(s.start),
    end: instant(s.end),
    refresh: REFRESHES.find((r) => r === refresh),
    dims: dims.length > 0 ? dims.slice(0, 100) : undefined,
  };
}

/** The search params of the real-time usage pages, with the analytics ones. */
export function useRealtimeSearch(): RealtimeSearch & AnalyticsSearch {
  return useSearch({ strict: false }) as RealtimeSearch & AnalyticsSearch;
}

/** Changes some search params of the current real-time usage page. */
export function useSetRealtimeSearch(): (patch: Partial<RealtimeSearch>) => void {
  const navigate = useNavigate();
  return (patch) =>
    void navigate({
      to: ".",
      search: ((s: RealtimeSearch) => ({ ...s, ...patch })) as never,
      replace: true,
    });
}

/**
 * The current time, moved every refresh seconds while the page is visible
 * and on its return; it stands still when the refresh is off. The window
 * of a preset ends on it, so that each tick reads the reports again.
 */
export function useRealtimeClock(refresh: Refresh): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (refresh === 0) return;
    let timer: ReturnType<typeof setInterval> | undefined;
    const start = () => {
      stop();
      setNow(Date.now());
      timer = setInterval(() => setNow(Date.now()), refresh * 1000);
    };
    const stop = () => {
      if (timer !== undefined) clearInterval(timer);
      timer = undefined;
    };
    const onVisibility = () => (document.hidden ? stop() : start());
    if (!document.hidden) start();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [refresh]);
  return now;
}

const HOUR = 3_600_000;
const presetHours: Record<Exclude<RealtimeWindow, "custom">, number> = { "6h": 6, "12h": 12, "24h": 24 };

/** The window of the search at now: its start and end. */
export function windowOf(s: RealtimeSearch, now: number): { from: Date; to: Date } {
  const w = s.window ?? DEFAULT_WINDOW;
  if (w === "custom" && s.start && s.end) return { from: new Date(s.start), to: new Date(s.end) };
  const hours = w === "custom" ? 24 : presetHours[w];
  // Seconds are enough: a finer end would make every render a new query.
  const to = Math.floor(now / 1000) * 1000;
  return { from: new Date(to - hours * HOUR), to: new Date(to) };
}

/** The scope of a report request: the window and the customer and subscription filters. */
export function scopeOf(s: RealtimeSearch & AnalyticsSearch, now: number) {
  const { from, to } = windowOf(s, now);
  return {
    from: timestampFromDate(from),
    to: timestampFromDate(to),
    externalCustomerId: s.customer ?? "",
    externalSubscriptionId: s.subscription ?? "",
  };
}

/** Whether err says that the event store keeps no usage buckets. */
export function isUnavailable(err: unknown): boolean {
  return err instanceof ConnectError && [Code.PermissionDenied, Code.Unimplemented].includes(err.code);
}

/** The key of the folded series. */
export const OTHER_KEY = "__other__";

/** Formats the start of a period in the reports' time zone. */
export function usePeriodFormat(span: RealtimeUsageSpan | undefined, locale: string) {
  const day = span?.timeGranularity === RealtimeUsageGranularity.DAY;
  const timeZone = span?.timezone || "UTC";
  const short = new Intl.DateTimeFormat(
    locale,
    day ? { timeZone, month: "short", day: "numeric" } : { timeZone, hour: "2-digit", minute: "2-digit" },
  );
  const long = new Intl.DateTimeFormat(
    locale,
    day
      ? { timeZone, weekday: "short", month: "short", day: "numeric", year: "numeric" }
      : { timeZone, month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" },
  );
  return (t: Timestamp | undefined) => {
    const d = t ? timestampDate(t) : new Date(0);
    return { key: d.toISOString(), label: short.format(d), title: long.format(d) };
  };
}

/** The label of a dimension: its name, or what the default and folded series stand for. */
export function dimensionLabel(
  d: Pick<RealtimeUsageDimension, "key" | "name" | "other">,
  labels: { other: string; default: string },
): string {
  if (d.other || d.key === OTHER_KEY) return labels.other;
  return d.name || labels.default;
}
