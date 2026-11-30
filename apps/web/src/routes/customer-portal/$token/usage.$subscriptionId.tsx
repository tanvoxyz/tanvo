import { Code } from "@connectrpc/connect";
import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { CustomerPortalService } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import type { ChargeUsage, Usage } from "@tanvo/proto/tanvo/usage/v1/usage_pb";
import { Button } from "@tanvo/ui/button";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Money } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { Skeleton } from "@tanvo/ui/skeleton";
import { Fragment, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { dateOf } from "~/lib/proto.ts";
import { isCode } from "~/lib/query.ts";
import { lastInstant, nextBilling } from "~/lib/subscription.ts";
import {
  ensurePortal,
  PlanPrice,
  PortalNotFound,
  PortalPageTitle,
  SubscriptionBadge,
  subscriptionName,
} from "../-lib.tsx";

export const Route = createFileRoute("/customer-portal/$token/usage/$subscriptionId")({
  loader: ({ context, params }) =>
    ensurePortal(context.queryClient, params.token, CustomerPortalService.method.getPortalSubscription, {
      subscriptionId: params.subscriptionId,
    }),
  component: UsagePage,
  notFoundComponent: PortalNotFound,
});

function UsagePage() {
  const t = useT();
  const f = useFormat();
  const { subscriptionId } = Route.useParams();
  const { subscription: s, plan } = useSuspenseQuery(CustomerPortalService.method.getPortalSubscription, {
    subscriptionId,
  }).data;
  const started = dateOf(s?.startedAt);
  const next = s && nextBilling(s);
  const active = s?.status === SubscriptionStatus.ACTIVE;
  return (
    <>
      <PortalPageTitle
        title={t("portal.usageDetails")}
        description={s ? subscriptionName(s, plan) : undefined}
        badges={s && <SubscriptionBadge status={s.status} />}
      />
      <Card>
        <DescriptionList
          columns={3}
          items={[
            plan && { label: t("portal.plan"), value: <PlanPrice plan={plan} /> },
            started && { label: t("portal.startedOn"), value: f.date(started) },
            active && next && { label: t("portal.nextInvoice"), value: f.date(next) },
          ]}
        />
      </Card>
      {active ? (
        <CurrentUsage subscriptionId={subscriptionId} />
      ) : (
        <Callout tone="info">{t("portal.noActiveSubscription")}</Callout>
      )}
      <PastUsage subscriptionId={subscriptionId} />
    </>
  );
}

function CurrentUsage({ subscriptionId }: { subscriptionId: string }) {
  const t = useT();
  const f = useFormat();
  const [projected, setProjected] = useState(false);
  const q = useQuery(CustomerPortalService.method.getPortalCurrentUsage, {
    subscriptionId,
    includeProjection: projected,
  });
  const u = q.data?.usage;
  const from = dateOf(u?.from);
  const to = dateOf(u?.to);
  const currency = u?.amount?.currency ?? "";
  return (
    <Section
      title={t("portal.usage")}
      description={from && to ? t("portal.period", { from: f.date(from), to: f.date(lastInstant(to)) }) : undefined}
      actions={
        <Button
          size="sm"
          variant="ghost"
          icon="refresh"
          loading={q.isFetching}
          onClick={() => q.refetch()}
          aria-label={t("portal.refresh")}
        />
      }
    >
      <Switch label={t("portal.projection")} checked={projected} onCheckedChange={setProjected} />
      {q.isError ? (
        isCode(q.error, Code.FailedPrecondition) || isCode(q.error, Code.NotFound) ? (
          <Callout tone="info">{t("portal.noActiveSubscription")}</Callout>
        ) : (
          <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />
        )
      ) : !u ? (
        <>
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-48 w-full" />
        </>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <Stat
              label={t("portal.usageAmount")}
              value={<Money amount={u.amount?.amount} currency={currency} />}
              hint={t("portal.exclTaxes")}
            />
            {projected && (
              <Stat
                label={t("portal.projected")}
                value={<Money amount={u.projectedAmount?.amount} currency={currency} />}
                hint={t("portal.exclTaxes")}
              />
            )}
          </div>
          <Card padded={false}>
            <Charges usage={u} projected={projected} />
          </Card>
        </>
      )}
    </Section>
  );
}

/** The number of past periods shown. */
const pastPeriods = 12;

/** The usage of the last invoiced periods, newest first, each opening onto its charges. */
function PastUsage({ subscriptionId }: { subscriptionId: string }) {
  const t = useT();
  const q = useQuery(CustomerPortalService.method.listPortalPastUsage, {
    subscriptionId,
    periodsCount: pastPeriods,
    pageSize: pastPeriods,
  });
  return (
    <Section title={t("portal.pastUsage")} description={t("portal.pastUsageHint")}>
      {q.isError ? (
        <QueryError error={q.error} retry={() => q.refetch()} className="mx-0" />
      ) : q.isPending ? (
        <Skeleton className="h-32 w-full" />
      ) : q.data.usages.length === 0 ? (
        <Card>
          <EmptyState
            compact
            icon="analytics"
            title={t("portal.noPastUsage")}
            description={t("portal.noPastUsageHint")}
          />
        </Card>
      ) : (
        <Card padded={false}>
          <ul className="flex flex-col divide-y divide-divider">
            {q.data.usages.map((u) => (
              <PastPeriod key={`${u.invoiceId}-${u.from?.seconds}`} usage={u} />
            ))}
          </ul>
        </Card>
      )}
    </Section>
  );
}

function PastPeriod({ usage: u }: { usage: Usage }) {
  const t = useT();
  const f = useFormat();
  const [open, setOpen] = useState(false);
  const from = dateOf(u.from);
  const to = dateOf(u.to);
  return (
    <li>
      <div className="flex items-center gap-3 px-2 py-2.5">
        <Button
          size="sm"
          variant="ghost"
          icon={open ? "chevronDown" : "chevronRight"}
          aria-label={t(open ? "common.hide" : "common.show")}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        />
        <span className="min-w-0 flex-1 truncate text-body text-fg">
          {from && to ? t("portal.period", { from: f.date(from), to: f.date(lastInstant(to)) }) : "—"}
        </span>
        <Money amount={u.amount?.amount} currency={u.amount?.currency ?? ""} className="text-body text-fg" />
      </div>
      {open && (
        <div className="border-t border-divider">
          <Charges usage={u} projected={false} />
        </div>
      )}
    </li>
  );
}

const values = (m: Record<string, string>) =>
  Object.entries(m)
    .map(([k, v]) => `${k}: ${v}`)
    .join(" · ");

function Charges({ usage, projected }: { usage: Usage; projected: boolean }) {
  const t = useT();
  const currency = usage.amount?.currency ?? "";
  if (usage.charges.length === 0)
    return (
      <EmptyState compact icon="analytics" title={t("portal.noCharges")} description={t("portal.noChargesHint")} />
    );
  const th = "px-4 py-2.5 text-right font-medium";
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[30rem] text-callout">
        <thead>
          <tr className="border-b border-divider text-left text-caption text-fg-subtle">
            <th className="px-4 py-2.5 font-medium">{t("portal.charge")}</th>
            <th className={th}>{t("portal.units")}</th>
            {projected && <th className={th}>{t("portal.projectedUnits")}</th>}
            <th className={th}>{t("common.amount")}</th>
            {projected && <th className={th}>{t("portal.projectedAmount")}</th>}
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

function ChargeRows({ c, projected, currency }: { c: ChargeUsage; projected: boolean; currency: string }) {
  const t = useT();
  const f = useFormat();
  const [open, setOpen] = useState(false);
  const sub = [
    ...c.filters.map((x) => ({
      key: `f-${x.chargeFilterId}-${values(x.values)}`,
      name: x.invoiceDisplayName || values(x.values) || t("portal.otherFilter"),
      units: x.units,
      amount: x.amount,
      projectedUnits: x.projectedUnits,
      projectedAmount: x.projectedAmount,
    })),
    ...c.groupedUsage.map((g) => ({
      key: `g-${values(g.groupedBy)}`,
      name: values(g.groupedBy) || t("portal.otherFilter"),
      units: g.units,
      amount: g.amount,
      projectedUnits: g.projectedUnits,
      projectedAmount: g.projectedAmount,
    })),
  ];
  const cell = "px-4 py-3 text-right align-top tabular";
  return (
    <>
      <tr className="border-b border-divider last:border-b-0">
        <td className="py-2 pr-4 pl-2 align-top">
          <span className="flex items-start gap-1">
            {sub.length > 0 ? (
              <Button
                size="sm"
                variant="ghost"
                icon={open ? "chevronDown" : "chevronRight"}
                aria-label={t(open ? "common.hide" : "common.show")}
                aria-expanded={open}
                onClick={() => setOpen(!open)}
              />
            ) : (
              <span className="inline-block w-7 shrink-0" />
            )}
            <span className="pt-1 font-medium text-fg">{c.invoiceDisplayName || c.billableMetricCode}</span>
          </span>
        </td>
        <td className={cell}>{f.number(c.units || "0")}</td>
        {projected && <td className={cell}>{f.number(c.projectedUnits || "0")}</td>}
        <td className={cell}>
          <Money amount={c.amount?.amount} currency={currency} />
        </td>
        {projected && (
          <td className={cell}>
            <Money amount={c.projectedAmount?.amount} currency={currency} />
          </td>
        )}
      </tr>
      {open &&
        sub.map((x) => (
          <tr key={x.key} className="border-b border-divider bg-surface-sunken text-fg-muted">
            <td className="py-2.5 pr-4 pl-10">{x.name}</td>
            <td className={cell}>{f.number(x.units || "0")}</td>
            {projected && <td className={cell}>{f.number(x.projectedUnits || "0")}</td>}
            <td className={cell}>
              <Money amount={x.amount?.amount} currency={currency} />
            </td>
            {projected && (
              <td className={cell}>
                <Money amount={x.projectedAmount?.amount} currency={currency} />
              </td>
            )}
          </tr>
        ))}
    </>
  );
}
