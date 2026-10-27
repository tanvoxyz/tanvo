// The analytics area's state: the filters kept in the URL, the periods
// they cover, the scope of the core analytics, and the Data API with its
// availability.
import type { DescMessage, DescMethodUnary, MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { createQueryOptions, useQuery as useConnectQuery, useTransport } from "@connectrpc/connect-query";
import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import type { Date as ProtoDate } from "@tanvo/proto/google/type/date_pb";
import { CustomerType } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { DataApiService, type FilterSchema, TimeGranularity } from "@tanvo/proto/tanvo/dataapi/v1/data_api_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { useEffect, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dayOf, protoDay } from "~/lib/proto.ts";
import { errorMessage, isCode } from "~/lib/query.ts";

/** The preset ranges of the period picker. */
export const RANGES = ["7d", "30d", "3m", "6m", "12m", "ytd", "custom"] as const;
export type Range = (typeof RANGES)[number];

/** The ranges the core analytics answer: whole months up to this one. */
export const CORE_RANGES = ["3m", "6m", "12m", "ytd"] as const satisfies readonly Range[];

export const GRANULARITIES = ["day", "week", "month"] as const;
export type Granularity = (typeof GRANULARITIES)[number];

/** The dimensions a report can be restricted to, beyond the period, currency and billing entity. */
export type Dimension = "customer" | "plan" | "subscription" | "country" | "customerType" | "tin";

/** The search params of the analytics pages. */
export type AnalyticsSearch = {
  range?: Range;
  from?: string;
  to?: string;
  granularity?: Granularity;
  currency?: string;
  /** A billing entity, by code. */
  entity?: string;
  /** A customer, by external ID. */
  customer?: string;
  /** A plan, by code. */
  plan?: string;
  /** A subscription, by external ID. */
  subscription?: string;
  country?: string;
  customerType?: "company" | "individual";
  tin?: "with" | "without";
};

const day = /^\d{4}-\d{2}-\d{2}$/;
const str = (v: unknown, max = 255) => (typeof v === "string" && v && v.length <= max ? v : undefined);
const oneOf = <T extends string>(v: unknown, values: readonly T[]) => values.find((x) => x === v);

/** Validates the search params of the analytics pages. */
export function analyticsSearch(s: Record<string, unknown>): AnalyticsSearch {
  return {
    range: oneOf(s.range, RANGES),
    from: typeof s.from === "string" && day.test(s.from) ? s.from : undefined,
    to: typeof s.to === "string" && day.test(s.to) ? s.to : undefined,
    granularity: oneOf(s.granularity, GRANULARITIES),
    currency: typeof s.currency === "string" && /^[A-Z]{3}$/.test(s.currency) ? s.currency : undefined,
    entity: str(s.entity),
    customer: str(s.customer),
    plan: str(s.plan),
    subscription: str(s.subscription),
    country: typeof s.country === "string" && /^[A-Z]{2}$/.test(s.country) ? s.country : undefined,
    customerType: oneOf(s.customerType, ["company", "individual"] as const),
    tin: oneOf(s.tin, ["with", "without"] as const),
  };
}

/** The search params of the analytics pages. */
export function useAnalyticsSearch(): AnalyticsSearch {
  return useSearch({ from: "/o/$org/analytics" });
}

/** Changes some search params of the current analytics page. */
export function useSetSearch(): (patch: Partial<AnalyticsSearch>) => void {
  const navigate = useNavigate();
  return (patch) =>
    void navigate({
      to: ".",
      search: ((s: AnalyticsSearch) => ({ ...s, ...patch })) as never,
      replace: true,
    });
}

// Days are YYYY-MM-DD strings in UTC.
const toDay = (d: Date) => d.toISOString().slice(0, 10);
const utc = (s: string) => new Date(`${s}T00:00:00Z`);
const addDays = (s: string, n: number) => toDay(new Date(utc(s).getTime() + n * 86_400_000));
const daysBetween = (a: string, b: string) => Math.round((utc(b).getTime() - utc(a).getTime()) / 86_400_000);

/** Adds n months to a day, clamping the day of the month. */
function addMonths(s: string, n: number): string {
  const [y, m, d] = s.split("-").map(Number);
  const first = new Date(Date.UTC(y, m - 1 + n, 1));
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
  first.setUTCDate(Math.min(d, last));
  return toDay(first);
}

/** The months of a month-based range, this one included. */
function monthsOfRange(range: Range, today: string): number | undefined {
  switch (range) {
    case "3m":
      return 3;
    case "6m":
      return 6;
    case "12m":
      return 12;
    case "ytd":
      return Number(today.slice(5, 7));
    default:
      return undefined;
  }
}

/** The days a report covers, and those of the period before it to compare with. */
export type Period = {
  range: Range;
  from: string;
  to: string;
  /** The same span before, for the changes. */
  prevFrom: string;
  prevTo: string;
  days: number;
  granularity: Granularity;
  /** The granularities that keep the range under 1000 periods. */
  granularities: Granularity[];
};

/** The period of the search params, as of today (UTC). */
export function periodOf(s: AnalyticsSearch, now = new Date()): Period {
  const today = toDay(now);
  let range: Range = s.range ?? "12m";
  if (range === "custom" && !(s.from && s.to && s.from <= s.to)) range = "12m";
  let from: string;
  let to = today;
  const months = monthsOfRange(range, today);
  if (range === "custom") {
    from = s.from as string;
    to = s.to as string;
  } else if (range === "7d") from = addDays(today, -6);
  else if (range === "30d") from = addDays(today, -29);
  else from = addMonths(`${today.slice(0, 7)}-01`, -((months ?? 12) - 1));
  const days = daysBetween(from, to) + 1;
  const prevTo = months ? addMonths(to, -months) : addDays(from, -1);
  const prevFrom = months ? addMonths(from, -months) : addDays(from, -days);
  const granularities = GRANULARITIES.filter((g) => (g === "day" ? days <= 1000 : g === "week" ? days <= 7000 : true));
  const fallback: Granularity = days <= 62 ? "day" : days <= 190 ? "week" : "month";
  const granularity = s.granularity && granularities.includes(s.granularity) ? s.granularity : fallback;
  return { range, from, to, prevFrom, prevTo, days, granularity, granularities };
}

/** The number of months the core analytics cover for the search params (1 to 60). */
export function coreMonths(s: AnalyticsSearch, now = new Date()): number {
  const today = toDay(now);
  const range = (CORE_RANGES as readonly string[]).includes(s.range ?? "") ? (s.range as Range) : "12m";
  return Math.min(60, monthsOfRange(range, today) ?? 12);
}

/** The core range shown in the period picker. */
export function coreRange(s: AnalyticsSearch): Range {
  return (CORE_RANGES as readonly string[]).includes(s.range ?? "") ? (s.range as Range) : "12m";
}

const granularityEnum = {
  day: TimeGranularity.DAILY,
  week: TimeGranularity.WEEKLY,
  month: TimeGranularity.MONTHLY,
} as const;

/** The Data API filter of the search params, keeping the dimensions a report takes. */
export function dataFilter(
  s: AnalyticsSearch,
  p: Period,
  currency: string,
  dims: readonly Dimension[],
  previous = false,
): MessageInitShape<typeof FilterSchema> {
  const has = (d: Dimension) => dims.includes(d);
  return {
    fromDate: protoDay(previous ? p.prevFrom : p.from),
    toDate: protoDay(previous ? p.prevTo : p.to),
    timeGranularity: granularityEnum[p.granularity],
    currency,
    billingEntityCode: s.entity,
    externalCustomerId: has("customer") ? s.customer : undefined,
    planCode: has("plan") ? s.plan : undefined,
    externalSubscriptionId: has("subscription") ? s.subscription : undefined,
    customerCountry: has("country") ? s.country : undefined,
    customerType: has("customerType")
      ? s.customerType === "company"
        ? CustomerType.COMPANY
        : s.customerType === "individual"
          ? CustomerType.INDIVIDUAL
          : undefined
      : undefined,
    isCustomerTinEmpty: has("tin") ? tinEmpty(s) : undefined,
  };
}

/** The is_customer_tin_empty of the search params; undefined for every customer. */
export function tinEmpty(s: AnalyticsSearch): boolean | undefined {
  return s.tin === "without" ? true : s.tin === "with" ? false : undefined;
}

/** The billing entities, the currencies they bill in, and the currency of the reports. */
export function useScope() {
  const s = useAnalyticsSearch();
  const q = useConnectQuery(BillingEntityService.method.listBillingEntities, { pageSize: 100 });
  const active = q.data?.billingEntities.filter((e) => !e.archivedAt) ?? [];
  const chosen = active.find((e) => e.code === s.entity);
  const fallback = chosen ?? active.find((e) => e.isDefault) ?? active[0];
  const currencies = [...new Set(active.map((e) => e.defaultCurrency).filter(Boolean))].sort();
  const currency = s.currency ?? fallback?.defaultCurrency ?? "USD";
  if (!currencies.includes(currency)) currencies.push(currency);
  return {
    entities: active,
    currencies,
    currency,
    ready: q.data !== undefined || q.isError,
    /** The billing entity of the core analytics' scope. */
    entityRef: s.entity ? `code:${s.entity}` : undefined,
  };
}

/** Whether the component has mounted in the browser. */
export function useMounted(): boolean {
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);
  return mounted;
}

/** Whether err says that the Data API is not served, not configured or not allowed here. */
export function isServiceMissing(err: unknown): boolean {
  return (
    err instanceof ConnectError &&
    [
      Code.Unimplemented,
      Code.Unavailable,
      Code.FailedPrecondition,
      Code.PermissionDenied,
      Code.NotFound,
      Code.Unauthenticated,
    ].includes(err.code)
  );
}

/**
 * A query of the Data API, in the browser only (the server's transport
 * does not reach it). The proxy's refusals are not session expiries: an
 * unauthenticated answer becomes unavailable so that it does not sign the
 * member out.
 */
export function useDataQuery<I extends DescMessage, O extends DescMessage>(
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
  opts: { enabled?: boolean } = {},
) {
  const transport = useTransport();
  const mounted = useMounted();
  const base = createQueryOptions(method, input, { transport });
  return useQuery({
    ...base,
    queryFn: async (ctx) => {
      try {
        return await base.queryFn(ctx);
      } catch (err) {
        throw isCode(err, Code.Unauthenticated) ? new ConnectError(errorMessage(err), Code.Unavailable) : err;
      }
    },
    enabled: mounted && (opts.enabled ?? true),
    retry: (n, err) => n < 1 && !isServiceMissing(err),
    staleTime: 60_000,
  });
}

/** The state of the Data API: being checked, usable, not served, or not allowed to the member. */
export type DataApiState = "checking" | "ready" | "unavailable" | "forbidden";

/** Whether the Data API answers for this organization, checked once with a one-day report. */
export function useDataApi(): DataApiState {
  const org = useOrg();
  const allowed = org.can("data_api:read");
  const today = protoDay(new Date().toISOString().slice(0, 10));
  const probe = useDataQuery(
    DataApiService.method.getUsageAmounts,
    { filter: { fromDate: today, toDate: today, timeGranularity: TimeGranularity.DAILY } },
    { enabled: allowed },
  );
  if (!allowed) return "forbidden";
  if (probe.isError) return isServiceMissing(probe.error) ? "unavailable" : "ready";
  return probe.data ? "ready" : "checking";
}

/** The key of a report's period: its first day. */
export const periodKey = (d: ProtoDate | undefined) => dayOf(d) ?? "";

/** An amount as a number, for charts; 0 when unset. */
export const num = (m: { amount: string } | undefined) => Number(m?.amount ?? 0);

/** The sum of numbers. */
export const sum = (vs: readonly number[]) => vs.reduce((a, b) => a + b, 0);

/** The change from prev to cur, undefined when prev is zero. */
export const changeOf = (cur: number, prev: number) => (prev !== 0 ? (cur - prev) / Math.abs(prev) : undefined);

/** The first days of the months ending with this one, oldest first, as YYYY-MM. */
export function monthKeys(count: number, now = new Date()): string[] {
  return Array.from({ length: count }, (_, i) => {
    const d = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - (count - 1 - i), 1));
    return d.toISOString().slice(0, 7);
  });
}

/** The month of a core point as YYYY-MM. */
export const monthKey = (d: ProtoDate | undefined) => (d ? `${d.year}-${String(d.month).padStart(2, "0")}` : "");

/** The periods of a Data API report's points, oldest first, and the sums of fields by period. */
export function byPeriod<P extends { period?: { startDate?: ProtoDate } }, K extends string>(
  points: readonly P[],
  fields: Record<K, (p: P) => number>,
): { keys: string[]; series: Record<K, Map<string, number>> } {
  const keys = [...new Set(points.map((p) => periodKey(p.period?.startDate)))].filter(Boolean).sort();
  const names = Object.keys(fields) as K[];
  const series = Object.fromEntries(names.map((k) => [k, new Map<string, number>()])) as Record<K, Map<string, number>>;
  for (const p of points) {
    const key = periodKey(p.period?.startDate);
    for (const k of names) series[k].set(key, (series[k].get(key) ?? 0) + fields[k](p));
  }
  return { keys, series };
}

/** The sum of a series' values. */
export const total = (m: Map<string, number> | undefined) => sum([...(m?.values() ?? [])]);

/** Formatters of amounts in a currency, rounding away the float sums' noise. */
export function moneyFormat(
  f: { money: (a: string, c: string, o?: { compact?: boolean }) => string },
  currency: string,
) {
  const clean = (v: number) => (Math.abs(v) < 5e-7 ? 0 : v).toFixed(6);
  return {
    money: (v: number) => f.money(clean(v), currency),
    compact: (v: number) => f.money(clean(v), currency, { compact: true }),
  };
}
