// The dashboard of an organization: revenue, MRR, collection and usage over
// the last months, the newest customers, and the first steps of a new
// organization.
import {
  type DescMessage,
  type DescMethodUnary,
  isFieldSet,
  type MessageInitShape,
  type MessageShape,
} from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import type { Date as ProtoDate } from "@tanvo/proto/google/type/date_pb";
import { ApiKeyService } from "@tanvo/proto/tanvo/access/v1/api_key_pb";
import { AnalyticsService, type RevenuePoint } from "@tanvo/proto/tanvo/analytics/v1/analytics_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { CustomerSchema, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Card } from "@tanvo/ui/card";
import { Chart, type ChartDatum, type ChartSeries, chartColor, Sparkline } from "@tanvo/ui/chart";
import { cx } from "@tanvo/ui/cx";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Main } from "@tanvo/ui/shell";
import { Skeleton } from "@tanvo/ui/skeleton";
import type { ReactNode } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { customerName } from "./customers/-lib.ts";

const PERIODS = [3, 6, 12] as const;

type HomeSearch = { months?: (typeof PERIODS)[number]; currency?: string; entity?: string };

export const Route = createFileRoute("/o/$org/")({
  validateSearch: (s: Record<string, unknown>): HomeSearch => ({
    months: PERIODS.find((p) => p === Number(s.months)),
    currency: typeof s.currency === "string" && /^[A-Z]{3}$/.test(s.currency) ? s.currency : undefined,
    entity: typeof s.entity === "string" && s.entity ? s.entity : undefined,
  }),
  component: Home,
});

/** The first days of the months of the period, oldest first, as YYYY-MM. */
function monthsOf(count: number, now = new Date()): string[] {
  return Array.from({ length: count }, (_, i) => {
    const d = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - (count - 1 - i), 1));
    return d.toISOString().slice(0, 7);
  });
}

const monthKey = (d: ProtoDate | undefined) => (d ? `${d.year}-${String(d.month).padStart(2, "0")}` : "");

/** Sums the amounts of points by month. */
function byMonth<P extends { month?: ProtoDate; amount?: { amount: string } }>(
  points: P[],
  pick: (p: P) => boolean = () => true,
): Map<string, number> {
  const m = new Map<string, number>();
  for (const p of points)
    if (pick(p)) m.set(monthKey(p.month), (m.get(monthKey(p.month)) ?? 0) + Number(p.amount?.amount ?? 0));
  return m;
}

/** Whether a list has at least one result; undefined while unknown or not allowed. */
function useAny<I extends DescMessage, O extends DescMessage>(
  method: DescMethodUnary<I, O>,
  input: MessageInitShape<I>,
  pick: (o: MessageShape<O>) => unknown[],
) {
  const q = useQuery(method, input, { retry: false });
  return q.data ? pick(q.data).length > 0 : undefined;
}

function Home() {
  const t = useT();
  const f = useFormat();
  const { locale } = useI18n();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const search = Route.useSearch();
  const months = search.months ?? 12;

  const entities = useQuery(BillingEntityService.method.listBillingEntities, { pageSize: 100 }).data?.billingEntities;
  const active = entities?.filter((e) => !e.archivedAt) ?? [];
  const fallback = active.find((e) => e.isDefault) ?? active[0];
  const currencies = [...new Set(active.map((e) => e.defaultCurrency).filter(Boolean))];
  const currency = search.currency ?? fallback?.defaultCurrency ?? "USD";
  if (!currencies.includes(currency)) currencies.push(currency);
  const scope = { currency, months, billingEntityId: search.entity };
  const ready = entities !== undefined;
  const canAnalytics = org.can("analytics:read");
  const opts = { enabled: ready && canAnalytics };

  const revenue = useQuery(AnalyticsService.method.getGrossRevenue, { scope }, opts);
  const mrr = useQuery(AnalyticsService.method.getMrr, { scope }, opts);
  const collection = useQuery(AnalyticsService.method.getInvoiceCollection, { scope }, opts);
  const usage = useQuery(AnalyticsService.method.getInvoicedUsage, { scope }, opts);
  const overdue = useQuery(AnalyticsService.method.getOverdueBalance, { scope }, opts);

  const keys = monthsOf(months);
  const monthLabel = (k: string, long?: boolean) =>
    new Intl.DateTimeFormat(locale, {
      month: "short",
      year: long ? "numeric" : undefined,
      timeZone: "UTC",
    }).format(new Date(`${k}-01T00:00:00Z`));
  const money = (v: number) => f.money(String(v), currency);
  const compact = (v: number) => f.money(String(v), currency, { compact: true });

  const revenueBy = byMonth(revenue.data?.points ?? []);
  const mrrBy = byMonth<RevenuePoint>(mrr.data?.points ?? []);
  const revenueTotal = keys.reduce((a, k) => a + (revenueBy.get(k) ?? 0), 0);
  const mrrNow = mrrBy.get(keys[keys.length - 1]) ?? 0;
  const mrrPrev = mrrBy.get(keys[keys.length - 2]) ?? 0;
  const overduePoints = overdue.data?.points ?? [];
  const overdueTotal = overduePoints.reduce((a, p) => a + Number(p.amount?.amount ?? 0), 0);
  const overdueCount = new Set(overduePoints.flatMap((p) => p.invoiceIds)).size;

  const single = (by: Map<string, number>): ChartDatum[] =>
    keys.map((k) => ({ label: monthLabel(k), title: monthLabel(k, true), values: { v: by.get(k) ?? 0 } }));

  const collectionSeries: ChartSeries[] = [
    { key: "paid", label: t("home.paid"), color: "var(--tanvo-color-success)" },
    { key: "pending", label: t("home.pending"), color: "var(--tanvo-color-warning)" },
    { key: "failed", label: t("home.failed"), color: "var(--tanvo-color-danger)" },
  ];
  const cp = collection.data?.points ?? [];
  const paid = byMonth(cp, (p) => p.paymentStatus === PaymentStatus.SUCCEEDED);
  const pending = byMonth(
    cp,
    (p) => p.paymentStatus === PaymentStatus.PENDING || p.paymentStatus === PaymentStatus.PROCESSING,
  );
  const failed = byMonth(cp, (p) => p.paymentStatus === PaymentStatus.FAILED);
  const collectionData: ChartDatum[] = keys.map((k) => ({
    label: monthLabel(k),
    title: monthLabel(k, true),
    values: { paid: paid.get(k) ?? 0, pending: pending.get(k) ?? 0, failed: failed.get(k) ?? 0 },
  }));

  // The four largest metrics over the period keep their own series; the
  // others share one.
  const up = usage.data?.points ?? [];
  const metricTotals = new Map<string, number>();
  for (const p of up)
    metricTotals.set(p.metricCode, (metricTotals.get(p.metricCode) ?? 0) + Number(p.amount?.amount ?? 0));
  const top = [...metricTotals.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .slice(0, 4)
    .map(([code]) => code)
    .sort();
  const hasOther = metricTotals.size > top.length;
  const usageSeries: ChartSeries[] = [
    ...top.map((code, i) => ({ key: code, label: code, color: chartColor(i) })),
    ...(hasOther ? [{ key: "_other", label: t("home.otherMetrics"), color: chartColor(5) }] : []),
  ];
  const usageData: ChartDatum[] = keys.map((k) => {
    const values: Record<string, number> = {};
    for (const p of up) {
      if (monthKey(p.month) !== k) continue;
      const key = top.includes(p.metricCode) ? p.metricCode : "_other";
      values[key] = (values[key] ?? 0) + Number(p.amount?.amount ?? 0);
    }
    return { label: monthLabel(k), title: monthLabel(k, true), values };
  });

  const setSearch = (patch: Partial<HomeSearch>) =>
    navigate({ search: (s: HomeSearch) => ({ ...s, ...patch }), replace: true } as never);
  const name = org.user?.name?.split(" ")[0];
  const change = mrrPrev > 0 ? (mrrNow - mrrPrev) / mrrPrev : undefined;

  return (
    <Main>
      <PageHeader
        title={name ? t("home.welcome", { name }) : t("home.welcomeAnonymous")}
        description={t("home.description")}
        actions={
          canAnalytics && (
            <div className="flex flex-wrap items-center gap-2">
              {active.length > 1 && (
                <div className="w-48">
                  <Select
                    aria-label={t("home.billingEntity")}
                    value={search.entity ?? ""}
                    onValueChange={(v) => setSearch({ entity: v || undefined })}
                    options={[
                      { value: "", label: t("home.allEntities") },
                      ...active.map((e) => ({ value: e.id, label: e.name || e.code })),
                    ]}
                  />
                </div>
              )}
              {currencies.length > 1 && (
                <div className="w-28">
                  <Select
                    aria-label={t("home.currency")}
                    value={currency}
                    onValueChange={(v) => setSearch({ currency: v })}
                    options={currencies.map((c) => ({ value: c, label: c }))}
                  />
                </div>
              )}
              <div className="w-36">
                <Select
                  aria-label={t("home.period")}
                  value={String(months)}
                  onValueChange={(v) => setSearch({ months: Number(v) as HomeSearch["months"] })}
                  options={PERIODS.map((p) => ({ value: String(p), label: t("home.lastMonths", { count: p }) }))}
                />
              </div>
            </div>
          )
        }
      />
      <div className="flex flex-col gap-6 px-6">
        <GetStarted />
        {canAnalytics && (
          <>
            <div className="grid gap-4 md:grid-cols-3">
              <Figure
                label={t("home.grossRevenue")}
                loading={!revenue.data}
                value={money(revenueTotal)}
                hint={t("home.grossRevenueHint")}
                trend={keys.map((k) => revenueBy.get(k) ?? 0)}
              />
              <Figure
                label={t("home.mrr")}
                loading={!mrr.data}
                value={money(mrrNow)}
                hint={
                  change === undefined ? (
                    t("home.mrrHint")
                  ) : (
                    <span className="flex items-center gap-1.5">
                      <span
                        className={cx(
                          "inline-flex items-center gap-0.5 font-medium",
                          change >= 0 ? "text-success-fg" : "text-danger-fg",
                        )}
                      >
                        <Icon name={change >= 0 ? "trendUp" : "trendDown"} size={12} />
                        {f.percent(Math.abs(change))}
                      </span>
                      {t("home.vsLastMonth")}
                    </span>
                  )
                }
                trend={keys.map((k) => mrrBy.get(k) ?? 0)}
                color={chartColor(1)}
              />
              <Figure
                label={t("home.overdue")}
                loading={!overdue.data}
                value={money(overdueTotal)}
                tone={overdueTotal > 0 ? "danger" : undefined}
                hint={t("home.overdueInvoices", { count: overdueCount })}
                link={
                  overdueCount > 0 ? (
                    <Link
                      to="/o/$org/invoices"
                      params={{ org: org.id }}
                      className="text-caption text-accent-fg hover:underline"
                    >
                      {t("home.viewAll")}
                    </Link>
                  ) : undefined
                }
              />
            </div>
            <div className="grid gap-4 lg:grid-cols-2">
              <ChartCard title={t("home.grossRevenue")} description={t("home.revenueHint")}>
                {revenue.data && empty(single(revenueBy)) ? (
                  <NoData />
                ) : (
                  <Chart
                    label={t("home.grossRevenue")}
                    data={single(revenueBy)}
                    series={[{ key: "v", label: t("home.grossRevenue") }]}
                    format={money}
                    formatTick={compact}
                    loading={!revenue.data}
                  />
                )}
              </ChartCard>
              <ChartCard title={t("home.mrr")} description={t("home.mrrChartHint")}>
                {mrr.data && empty(single(mrrBy)) ? (
                  <NoData />
                ) : (
                  <Chart
                    kind="area"
                    label={t("home.mrr")}
                    data={single(mrrBy)}
                    series={[{ key: "v", label: t("home.mrr"), color: chartColor(1) }]}
                    format={money}
                    formatTick={compact}
                    loading={!mrr.data}
                  />
                )}
              </ChartCard>
              <ChartCard title={t("home.collection")} description={t("home.collectionHint")}>
                {collection.data && empty(collectionData) ? (
                  <NoData />
                ) : (
                  <Chart
                    label={t("home.collection")}
                    data={collectionData}
                    series={collectionSeries}
                    stacked
                    format={money}
                    formatTick={compact}
                    loading={!collection.data}
                  />
                )}
              </ChartCard>
              <ChartCard title={t("home.usage")} description={t("home.usageHint")}>
                {usage.data && empty(usageData) ? (
                  <NoData />
                ) : (
                  <Chart
                    label={t("home.usage")}
                    data={usageData}
                    series={usageSeries}
                    stacked
                    format={money}
                    formatTick={compact}
                    loading={!usage.data}
                  />
                )}
              </ChartCard>
            </div>
          </>
        )}
        <RecentCustomers />
      </div>
    </Main>
  );
}

/** Whether every value of a chart is zero or missing. */
const empty = (data: ChartDatum[]) => data.every((d) => Object.values(d.values).every((v) => !v));

function Figure({
  label,
  value,
  hint,
  loading,
  trend,
  color,
  tone,
  link,
}: {
  label: ReactNode;
  value: ReactNode;
  hint?: ReactNode;
  loading?: boolean;
  trend?: number[];
  color?: string;
  tone?: "danger";
  link?: ReactNode;
}) {
  return (
    <Card className="flex flex-col gap-2">
      <span className="flex items-center justify-between gap-2 text-callout text-fg-muted">
        {label}
        {link}
      </span>
      {loading ? (
        <Skeleton className="h-8 w-32" />
      ) : (
        <span className={cx("text-title-1", tone === "danger" ? "text-danger-fg" : "text-fg")}>{value}</span>
      )}
      <span className="text-caption text-fg-muted">{hint}</span>
      {trend && !loading && trend.some((v) => v !== 0) && <Sparkline values={trend} color={color} className="mt-1" />}
    </Card>
  );
}

function ChartCard({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card className="flex flex-col gap-4">
      <div className="flex flex-col gap-0.5">
        <h2 className="text-headline text-fg">{title}</h2>
        <p className="text-caption text-fg-muted">{description}</p>
      </div>
      {children}
    </Card>
  );
}

function NoData() {
  const t = useT();
  return (
    <div className="flex h-[220px] flex-col items-center justify-center gap-2 rounded-md bg-surface text-callout text-fg-muted">
      <Icon name="analytics" size={20} className="text-fg-subtle" />
      {t("home.noData")}
    </div>
  );
}

function RecentCustomers() {
  const t = useT();
  const org = useOrg();
  const q = useQuery(CustomerService.method.listCustomers, { pageSize: 5, orderBy: "created_at desc" });
  const customers = q.data?.customers;
  return (
    <Card padded={false}>
      <div className="flex items-center justify-between px-5 pt-4 pb-2">
        <h2 className="text-headline text-fg">{t("home.recentCustomers")}</h2>
        <Link to="/o/$org/customers" params={{ org: org.id }} className="text-callout text-accent-fg hover:underline">
          {t("home.viewAll")}
        </Link>
      </div>
      {!customers ? (
        <div className="flex flex-col gap-3 px-5 pt-2 pb-5">
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-8 w-full" />
        </div>
      ) : customers.length === 0 ? (
        <p className="px-5 pt-1 pb-5 text-callout text-fg-muted">{t("home.noCustomers")}</p>
      ) : (
        <ul className="pb-2">
          {customers.map((c) => (
            <li key={c.id}>
              <Link
                to="/o/$org/customers/$customerId"
                params={{ org: org.id, customerId: c.id }}
                className="flex items-center gap-3 px-5 py-2 hover:bg-fill"
              >
                <Avatar name={customerName(c)} src={c.logoUrl || undefined} size={28} />
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate font-medium text-body text-fg">{customerName(c)}</span>
                  <span className="truncate font-mono text-caption text-fg-subtle">{c.externalId}</span>
                </span>
                {isFieldSet(c, CustomerSchema.field.createdAt) && (
                  <DateTime value={dateOf(c.createdAt)} relative className="text-caption text-fg-muted" />
                )}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** The first steps of an organization, until each is done. */
function GetStarted() {
  const t = useT();
  const org = useOrg();
  const params = { org: org.id };
  const steps = [
    {
      done: useAny(BillableMetricService.method.listBillableMetrics, { pageSize: 1 }, (o) => o.billableMetrics),
      label: t("home.stepMetric"),
      to: "/o/$org/billable-metrics",
    },
    {
      done: useAny(PlanService.method.listPlans, { pageSize: 1 }, (o) => o.plans),
      label: t("home.stepPlan"),
      to: "/o/$org/plans",
    },
    {
      done: useAny(CustomerService.method.listCustomers, { pageSize: 1 }, (o) => o.customers),
      label: t("home.stepCustomer"),
      to: "/o/$org/customers/new",
    },
    {
      done: useAny(SubscriptionService.method.listSubscriptions, { pageSize: 1 }, (o) => o.subscriptions),
      label: t("home.stepSubscription"),
      to: "/o/$org/subscriptions",
    },
    {
      done: useAny(ApiKeyService.method.listApiKeys, { pageSize: 1 }, (o) => o.apiKeys),
      label: t("home.stepApiKey"),
      to: "/o/$org/developers",
    },
  ];
  const known = steps.filter((s) => s.done !== undefined);
  const doneCount = known.filter((s) => s.done).length;
  if (known.length === 0 || doneCount === known.length) return null;
  return (
    <Card className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-4">
        <h2 className="text-headline text-fg">{t("home.getStarted")}</h2>
        <span className="text-caption text-fg-muted tabular">
          {doneCount}/{known.length}
        </span>
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-accent-subtle">
        <div className="h-full rounded-full bg-accent" style={{ width: `${(doneCount / known.length) * 100}%` }} />
      </div>
      <ol className="grid gap-2 sm:grid-cols-2 lg:grid-cols-5">
        {known.map((s) => (
          <li key={s.to}>
            <Link
              to={s.to as never}
              params={params as never}
              className={cx(
                "flex h-full items-start gap-2 rounded-md border border-border p-3 text-callout transition-colors hover:bg-fill",
                s.done ? "text-fg-muted" : "text-fg",
              )}
            >
              <span
                className={cx(
                  "mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border",
                  s.done ? "border-accent bg-accent text-on-accent" : "border-border-strong",
                )}
              >
                {s.done && <Icon name="check" size={10} />}
              </span>
              <span className={cx(s.done && "line-through")}>{s.label}</span>
            </Link>
          </li>
        ))}
      </ol>
    </Card>
  );
}
