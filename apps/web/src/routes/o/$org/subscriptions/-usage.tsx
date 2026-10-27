// The usage of a subscription: the current period's charges, their
// projection and the past periods, shared by the subscription and customer
// usage tabs.
import { useQuery } from "@connectrpc/connect-query";
import type { ChargeUsage, Usage } from "@tanvo/proto/tanvo/usage/v1/usage_pb";
import { UsageService } from "@tanvo/proto/tanvo/usage/v1/usage_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { Chart } from "@tanvo/ui/chart";
import { Switch } from "@tanvo/ui/checkbox";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Skeleton } from "@tanvo/ui/skeleton";
import { Fragment, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { dateOf } from "~/lib/proto.ts";
import { lastInstant } from "~/lib/subscription.ts";
import { MoneyOf } from "../invoices/-lib.tsx";

const label = (c: { invoiceDisplayName: string }, fallback: string) => c.invoiceDisplayName || fallback;
const values = (m: Record<string, string>) =>
  Object.entries(m)
    .map(([k, v]) => `${k}: ${v}`)
    .join(" · ");

function ChargeRows({ c, projected, currency }: { c: ChargeUsage; projected: boolean; currency: string }) {
  const t = useT();
  const f = useFormat();
  const [open, setOpen] = useState(false);
  const sub = [
    ...c.filters.map((x) => ({
      key: `f-${x.chargeFilterId}-${values(x.values)}`,
      name: x.invoiceDisplayName || values(x.values) || t("usage.otherFilter"),
      units: x.units,
      amount: x.amount,
      projectedUnits: x.projectedUnits,
      projectedAmount: x.projectedAmount,
    })),
    ...c.groupedUsage.map((g) => ({
      key: `g-${values(g.groupedBy)}`,
      name: values(g.groupedBy) || t("usage.ungrouped"),
      units: g.units,
      amount: g.amount,
      projectedUnits: g.projectedUnits,
      projectedAmount: g.projectedAmount,
    })),
  ];
  const cell = "py-2.5 pr-3 text-right align-top font-mono";
  return (
    <>
      <tr className="border-border border-b">
        <td className="py-2.5 pr-3 align-top">
          <span className="flex items-start gap-1.5">
            {sub.length > 0 ? (
              <Button
                size="sm"
                variant="ghost"
                icon={open ? "chevronDown" : "chevronRight"}
                aria-label={t(open ? "usage.collapse" : "usage.expand")}
                aria-expanded={open}
                onClick={() => setOpen(!open)}
              />
            ) : (
              <span className="inline-block w-7" />
            )}
            <span className="flex min-w-0 flex-col pt-1">
              <span className="font-medium text-fg">{label(c, c.billableMetricCode)}</span>
              <span className="font-mono text-caption text-fg-subtle">{c.billableMetricCode}</span>
            </span>
          </span>
        </td>
        <td className={cell}>{f.number(c.units)}</td>
        <td className={cell}>{f.number(c.eventsCount)}</td>
        {projected && <td className={cell}>{f.number(c.projectedUnits || "0")}</td>}
        <td className={cell}>
          <MoneyOf m={c.amount} currency={currency} />
        </td>
        {projected && (
          <td className={cell}>
            <MoneyOf m={c.projectedAmount} currency={currency} />
          </td>
        )}
      </tr>
      {open &&
        sub.map((x) => (
          <tr key={x.key} className="border-border border-b bg-surface-sunken text-fg-muted">
            <td className="py-2 pr-3 pl-9">{x.name}</td>
            <td className={cell}>{f.number(x.units)}</td>
            <td className={cell} />
            {projected && <td className={cell}>{f.number(x.projectedUnits || "0")}</td>}
            <td className={cell}>
              <MoneyOf m={x.amount} currency={currency} />
            </td>
            {projected && (
              <td className={cell}>
                <MoneyOf m={x.projectedAmount} currency={currency} />
              </td>
            )}
          </tr>
        ))}
    </>
  );
}

function ChargesTable({ usage, projected }: { usage: Usage; projected: boolean }) {
  const t = useT();
  const currency = usage.amount?.currency ?? "";
  if (usage.charges.length === 0)
    return <EmptyState compact icon="analytics" title={t("usage.noCharges")} description={t("usage.noChargesHint")} />;
  const th = "py-2 pr-3 text-right font-medium";
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[36rem] text-callout">
        <thead>
          <tr className="border-border border-b text-left text-caption text-fg-subtle">
            <th className="py-2 pr-3 font-medium">{t("usage.charge")}</th>
            <th className={`w-28 ${th}`}>{t("usage.units")}</th>
            <th className={`w-24 ${th}`}>{t("usage.events")}</th>
            {projected && <th className={`w-28 ${th}`}>{t("usage.projectedUnits")}</th>}
            <th className={`w-32 ${th}`}>{t("common.amount")}</th>
            {projected && <th className={`w-32 ${th}`}>{t("usage.projectedAmount")}</th>}
          </tr>
        </thead>
        <tbody>
          {usage.charges.map((c) => (
            <Fragment key={c.chargeId}>
              <ChargeRows c={c} projected={projected} currency={currency} />
            </Fragment>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PastUsage({ customerId, subscriptionId }: { customerId: string; subscriptionId: string }) {
  const t = useT();
  const f = useFormat();
  const q = useQuery(UsageService.method.listPastUsage, { customerId, subscriptionId, periodsCount: 12 });
  const usages = [...(q.data?.usages ?? [])].sort(
    (a, b) => (dateOf(a.from)?.getTime() ?? 0) - (dateOf(b.from)?.getTime() ?? 0),
  );
  const currency = usages.find((u) => u.amount?.currency)?.amount?.currency ?? "";
  if (q.isError) return <QueryError error={q.error} retry={() => q.refetch()} />;
  if (!q.isPending && usages.length === 0) return null;
  return (
    <Section title={t("usage.past")} description={t("usage.pastHint")}>
      <Card>
        <Chart
          label={t("usage.past")}
          loading={q.isPending}
          data={usages.map((u) => {
            const from = dateOf(u.from);
            const to = dateOf(u.to);
            return {
              label: from ? f.date(from) : "",
              title: from && to ? `${f.date(from)} – ${f.date(lastInstant(to))}` : undefined,
              values: { amount: Number(u.amount?.amount ?? 0) },
            };
          })}
          series={[{ key: "amount", label: t("common.amount") }]}
          format={(v) => f.money(String(v), currency)}
        />
      </Card>
    </Section>
  );
}

/** The usage of a subscription's current period and its past periods. */
export function UsagePanel({ customerId, subscriptionId }: { customerId: string; subscriptionId: string }) {
  const t = useT();
  const f = useFormat();
  const [projected, setProjected] = useState(false);
  const [taxes, setTaxes] = useState(false);
  const q = useQuery(UsageService.method.getCurrentUsage, {
    customerId,
    subscriptionId,
    applyTaxes: taxes,
    includeProjection: projected,
  });
  const u = q.data?.usage;
  const from = dateOf(u?.from);
  const to = dateOf(u?.to);
  const currency = u?.amount?.currency ?? "";
  return (
    <div className="flex flex-col gap-6">
      <Section
        title={t("usage.current")}
        description={from && to ? t("usage.period", { from: f.date(from), to: f.date(lastInstant(to)) }) : undefined}
        actions={
          <div className="flex flex-wrap items-center gap-4">
            <Switch label={t("usage.applyTaxes")} checked={taxes} onCheckedChange={setTaxes} />
            <Switch label={t("usage.projection")} checked={projected} onCheckedChange={setProjected} />
            <Button size="sm" icon="refresh" loading={q.isFetching} onClick={() => q.refetch()}>
              {t("usage.refresh")}
            </Button>
          </div>
        }
      >
        {q.isError ? (
          <QueryError error={q.error} retry={() => q.refetch()} />
        ) : !u ? (
          <Skeleton className="h-48 w-full" />
        ) : (
          <>
            <div className="grid gap-4 sm:grid-cols-3">
              <Stat label={t("usage.amount")} value={<MoneyOf m={u.amount} currency={currency} />} />
              {taxes ? (
                <Stat label={t("usage.totalWithTaxes")} value={<MoneyOf m={u.totalAmount} currency={currency} />} />
              ) : (
                <Stat label={t("usage.issuing")} value={dateOf(u.issuingAt) ? f.date(dateOf(u.issuingAt)!) : "—"} />
              )}
              {projected && (
                <Stat
                  label={t("usage.projectedAmount")}
                  value={<MoneyOf m={u.projectedAmount} currency={currency} />}
                />
              )}
            </div>
            <Card>
              <ChargesTable usage={u} projected={projected} />
            </Card>
          </>
        )}
      </Section>
      <PastUsage customerId={customerId} subscriptionId={subscriptionId} />
    </div>
  );
}
