import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { RegroupPaidFees } from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import { EntitlementService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { DateTime, Money } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import type { ReactNode } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { orDash, useTaxItems, YesNo } from "../-kit.tsx";
import { chargeModelKey, fixedModelKey, intervalKey, longIntervals } from "../-lib.ts";
import { usePriceSummary } from "../-summary.tsx";

export const Route = createFileRoute("/o/$org/plans/$planId/")({
  component: PlanOverview,
});

function Table({ head, rows }: { head: ReactNode[]; rows: ReactNode[][] }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-callout">
        <thead>
          <tr className="border-b border-divider text-left text-caption text-fg-muted">
            {head.map((h, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: columns are positional.
              <th key={i} className="px-4 py-2 font-medium">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-divider">
          {rows.map((r, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: rows are positional.
            <tr key={i}>
              {r.map((c, j) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: columns are positional.
                <td key={j} className="px-4 py-2.5 align-top text-fg">
                  {c}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PlanOverview() {
  const t = useT();
  const org = useOrg();
  const { planId } = Route.useParams();
  const { data } = useSuspenseQuery(PlanService.method.getPlan, { planId });
  const p = data.plan!;
  const currency = p.amount?.currency ?? "";
  const summary = usePriceSummary();
  const taxes = useTaxItems();
  const metrics = useQuery(BillableMetricService.method.listBillableMetrics, { pageSize: 1000 }).data?.billableMetrics;
  const addOns = useQuery(AddOnService.method.listAddOns, { pageSize: 1000 }).data?.addOns;
  const ents = useQuery(EntitlementService.method.listEntitlements, { planId }, { enabled: org.can("features:read") });
  const metric = (id: string) => metrics?.find((m) => m.id === id);
  const addOn = (id: string) => addOns?.find((a) => a.id === id);
  const taxNames = (ids: readonly string[]) =>
    ids.length ? (
      <span className="flex flex-wrap gap-1">
        {ids.map((id) => (
          <Badge key={id}>{taxes.byId.get(id)?.label ?? id}</Badge>
        ))}
      </span>
    ) : undefined;
  const timing = (advance: boolean) => (advance ? t("plans.charges.inAdvance") : t("plans.charges.inArrears"));

  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("plans.sectionFee")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                {
                  label: t("plans.feeAmount"),
                  value: <Money amount={p.amount?.amount} currency={currency} />,
                },
                { label: t("plans.feeTiming"), value: timing(p.payInAdvance) },
                { label: t("plans.interval"), value: t(`plans.intervals.${intervalKey(p.interval)}`) },
                {
                  label: t("plans.trial"),
                  value: p.trialPeriodDays ? t("common.days", { count: p.trialPeriodDays }) : undefined,
                },
                { label: t("plans.invoiceDisplayName"), value: orDash(p.invoiceDisplayName) },
                { label: t("plans.taxes"), value: taxNames(p.taxIds) },
                longIntervals.includes(intervalKey(p.interval)) && {
                  label: t("plans.billChargesMonthly"),
                  value: <YesNo value={p.billChargesMonthly} />,
                },
                longIntervals.includes(intervalKey(p.interval)) && {
                  label: t("plans.billFixedMonthly"),
                  value: <YesNo value={p.billFixedChargesMonthly} />,
                },
                p.description ? { label: t("common.description"), value: p.description } : null,
              ]}
            />
          </Card>
        </Section>

        <Section title={t("plans.sectionFixed")}>
          <Card padded={false}>
            {p.fixedCharges.length === 0 ? (
              <p className="px-4 py-4 text-callout text-fg-muted">{t("plans.fixed.none")}</p>
            ) : (
              <Table
                head={[
                  t("plans.fixed.addOn"),
                  t("plans.charges.model"),
                  t("plans.fixed.units"),
                  t("plans.price"),
                  t("plans.charges.timing"),
                ]}
                rows={p.fixedCharges.map((c) => [
                  <span key="n" className="flex flex-col">
                    <span className="font-medium">{c.invoiceDisplayName || addOn(c.addOnId)?.name || c.addOnId}</span>
                    <span className="font-mono text-caption text-fg-muted">{c.code}</span>
                  </span>,
                  t(`plans.model.${fixedModelKey(c.chargeModel)}`),
                  <span key="u" className="font-mono tabular">
                    {c.units}
                  </span>,
                  summary(c.properties, currency),
                  timing(c.payInAdvance),
                ])}
              />
            )}
          </Card>
        </Section>

        <Section title={t("plans.sectionCharges")}>
          <Card padded={false}>
            {p.charges.length === 0 ? (
              <p className="px-4 py-4 text-callout text-fg-muted">{t("plans.charges.none")}</p>
            ) : (
              <Table
                head={[
                  t("plans.charges.metric"),
                  t("plans.charges.model"),
                  t("plans.price"),
                  t("plans.charges.timing"),
                ]}
                rows={p.charges.map((c) => {
                  const m = metric(c.billableMetricId);
                  return [
                    <span key="n" className="flex flex-col gap-0.5">
                      <span className="font-medium">{c.invoiceDisplayName || m?.name || c.billableMetricId}</span>
                      <span className="font-mono text-caption text-fg-muted">{c.code}</span>
                      {c.filters.length > 0 && (
                        <span className="text-caption text-fg-muted">
                          {t("plans.charges.filterCount", { count: c.filters.length })}
                        </span>
                      )}
                    </span>,
                    t(`plans.model.${chargeModelKey(c.chargeModel)}`),
                    <span key="p" className="flex flex-col gap-0.5">
                      <span>{summary(c.properties, currency)}</span>
                      {c.minAmount && (
                        <span className="text-caption text-fg-muted">
                          {t("plans.charges.minAmountSummary", { amount: c.minAmount })}
                        </span>
                      )}
                    </span>,
                    <span key="t" className="flex flex-col gap-1">
                      <span>{timing(c.payInAdvance)}</span>
                      {c.payInAdvance && !c.invoiceable && (
                        <span className="text-caption text-fg-muted">
                          {c.regroupPaidFees === RegroupPaidFees.INVOICE
                            ? t("plans.charges.invoicing.regroup")
                            : t("plans.charges.invoicing.none")}
                        </span>
                      )}
                      {c.prorated && <Badge>{t("plans.charges.prorated")}</Badge>}
                    </span>,
                  ];
                })}
              />
            )}
          </Card>
        </Section>

        {(p.usageThresholds.length > 0 || p.minimumCommitment) && (
          <Section title={t("plans.sectionAdvanced")}>
            <Card>
              <DescriptionList
                columns={2}
                items={[
                  p.minimumCommitment && {
                    label: t("plans.commitment.amount"),
                    value: <Money amount={p.minimumCommitment.amount} currency={currency} />,
                  },
                  !!p.minimumCommitment?.invoiceDisplayName && {
                    label: t("plans.commitment.displayName"),
                    value: p.minimumCommitment.invoiceDisplayName,
                  },
                  p.usageThresholds.length > 0 && {
                    label: t("plans.sectionThresholds"),
                    value: (
                      <ul className="flex flex-col gap-1">
                        {p.usageThresholds.map((u) => (
                          <li key={u.id} className="flex items-center gap-2">
                            <Money amount={u.amount} currency={currency} />
                            {u.recurring && <Badge tone="info">{t("plans.thresholds.recurringBadge")}</Badge>}
                            {u.thresholdDisplayName && (
                              <span className="text-caption text-fg-muted">{u.thresholdDisplayName}</span>
                            )}
                          </li>
                        ))}
                      </ul>
                    ),
                  },
                ]}
              />
            </Card>
          </Section>
        )}

        {org.can("features:read") && (
          <Section title={t("plans.sectionEntitlements")}>
            <Card padded={false}>
              {(ents.data?.entitlements.length ?? 0) === 0 ? (
                <p className="px-4 py-4 text-callout text-fg-muted">{t("plans.entitlements.none")}</p>
              ) : (
                <Table
                  head={[t("plans.entitlements.feature"), t("plans.entitlements.privileges")]}
                  rows={(ents.data?.entitlements ?? []).map((e) => [
                    <span key="f" className="flex flex-col">
                      <span className="font-medium">{e.featureName || e.featureCode}</span>
                      <span className="font-mono text-caption text-fg-muted">{e.featureCode}</span>
                    </span>,
                    <span key="p" className="flex flex-wrap gap-1">
                      {e.privileges.map((v) => (
                        <Badge key={v.privilegeCode}>
                          {v.privilegeCode}: {v.value}
                        </Badge>
                      ))}
                    </span>,
                  ])}
                />
              )}
            </Card>
          </Section>
        )}

        {p.metadata.length > 0 && (
          <Section title={t("common.metadata")}>
            <Card>
              <DescriptionList
                columns={2}
                items={p.metadata.map((m) => ({ label: <span className="font-mono">{m.key}</span>, value: m.value }))}
              />
            </Card>
          </Section>
        )}
      </div>
      <div className="flex flex-col gap-4">
        <Stat label={t("plans.activeSubscriptions")} value={p.activeSubscriptionsCount} />
        <Stat label={t("plans.draftInvoices")} value={p.draftInvoicesCount} />
        <Card>
          <DescriptionList
            items={[
              { label: t("common.code"), value: <Code>{p.code}</Code> },
              { label: t("common.id"), value: <span className="font-mono text-caption">{p.id}</span> },
              p.yearlyAmount && {
                label: t("plans.yearlyAmount"),
                value: <Money amount={p.yearlyAmount.amount} currency={p.yearlyAmount.currency} />,
              },
              { label: t("common.createdAt"), value: <DateTime value={dateOf(p.createdAt)} time /> },
              { label: t("common.updatedAt"), value: <DateTime value={dateOf(p.updatedAt)} time /> },
            ]}
          />
        </Card>
      </div>
    </div>
  );
}
