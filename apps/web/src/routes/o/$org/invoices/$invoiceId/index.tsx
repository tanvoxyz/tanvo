import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { FeeType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import type { DateTimeRange } from "@tanvo/proto/tanvo/common/v1/types_pb";
import {
  type Fee,
  type Invoice,
  InvoiceErrorCode,
  InvoiceService,
  InvoiceStatus,
} from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Callout } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, dayOf } from "~/lib/proto.ts";
import { AdjustFeeDialog } from "../-dialogs.tsx";
import { feeTypeKey, isZero, MoneyOf } from "../-lib.tsx";
import { InvoiceSteps } from "./-steps.tsx";

export const Route = createFileRoute("/o/$org/invoices/$invoiceId/")({
  component: InvoiceOverview,
});

/** The name of a fee as the invoice shows it. */
function useFeeName() {
  const t = useT();
  return (f: Fee) => {
    const base = f.invoiceDisplayName || f.billableMetricCode || t(feeTypeKey(f.feeType));
    const groups = Object.values(f.groupedBy).filter(Boolean);
    return groups.length ? `${base} • ${groups.join(" • ")}` : base;
  };
}

function Period({ range }: { range: DateTimeRange | undefined }) {
  const f = useFormat();
  const from = dateOf(range?.from);
  const to = dateOf(range?.to);
  if (!from || !to) return null;
  // The range is half-open; show its last day.
  const last = new Date(to.getTime() - 1);
  return (
    <span>
      {f.date(from)} – {f.date(last)}
    </span>
  );
}

function FeeRows({ fees, currency, onAdjust }: { fees: Fee[]; currency: string; onAdjust?: (f: Fee) => void }) {
  const t = useT();
  const f = useFormat();
  const name = useFeeName();
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-callout">
        <thead>
          <tr className="border-border border-b text-left text-caption text-fg-subtle">
            <th className="min-w-40 py-2 pr-3 font-medium">{t("invoices.item")}</th>
            <th className="whitespace-nowrap py-2 pr-3 text-right font-medium">{t("invoices.units")}</th>
            <th className="whitespace-nowrap py-2 pr-3 text-right font-medium">{t("invoices.unitPrice")}</th>
            <th className="whitespace-nowrap py-2 pr-3 text-right font-medium">{t("invoices.taxRate")}</th>
            <th className="whitespace-nowrap py-2 text-right font-medium">{t("common.amount")}</th>
            {onAdjust && <th className="w-10" />}
          </tr>
        </thead>
        <tbody>
          {fees.map((fee) => (
            <tr key={fee.id} className="border-border border-b last:border-0">
              <td className="min-w-40 py-2.5 pr-3 align-top">
                <div className="flex flex-wrap items-center gap-1.5 font-medium text-fg">
                  {name(fee)}
                  {fee.adjusted && <Badge tone="info">{t("invoices.adjusted")}</Badge>}
                  {fee.payInAdvance && <Badge>{t("invoices.inAdvance")}</Badge>}
                </div>
                {fee.feeType === FeeType.CHARGE && fee.chargesPeriod && (
                  <div className="text-caption text-fg-subtle">
                    <Period range={fee.chargesPeriod} />
                  </div>
                )}
                {fee.description && <div className="text-caption text-fg-subtle">{fee.description}</div>}
                {fee.tiers.length > 0 && (
                  <ul className="mt-1 flex flex-col gap-0.5 text-caption text-fg-subtle">
                    {fee.tiers.map((tier) => (
                      <li key={`${tier.fromValue}-${tier.toValue}`}>
                        {t("invoices.tier", {
                          from: tier.fromValue,
                          to: tier.toValue || "∞",
                          units: tier.units,
                        })}
                        {" · "}
                        {f.money(tier.amount, currency)}
                      </li>
                    ))}
                  </ul>
                )}
              </td>
              <td className="whitespace-nowrap py-2.5 pr-3 text-right align-top font-mono">{f.number(fee.units)}</td>
              <td className="whitespace-nowrap py-2.5 pr-3 text-right align-top">
                {fee.unitAmount ? f.money(fee.unitAmount, currency) : "—"}
              </td>
              <td className="whitespace-nowrap py-2.5 pr-3 text-right align-top text-fg-muted">
                {fee.taxesRate ? `${f.number(fee.taxesRate)}%` : "—"}
              </td>
              <td className="whitespace-nowrap py-2.5 text-right align-top font-medium">
                <MoneyOf m={fee.amount} currency={currency} />
              </td>
              {onAdjust && (
                <td className="py-1.5 text-right align-top">
                  <Button
                    variant="ghost"
                    size="sm"
                    icon="edit"
                    aria-label={t("invoices.adjustFee")}
                    onClick={() => onAdjust(fee)}
                  />
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function TotalRow({ label, children, strong }: { label: ReactNode; children: ReactNode; strong?: boolean }) {
  return (
    <div className={`flex items-baseline justify-between gap-4 py-1.5 ${strong ? "font-semibold text-fg" : ""}`}>
      <span className={strong ? "" : "text-fg-muted"}>{label}</span>
      <span className="text-right">{children}</span>
    </div>
  );
}

function Totals({ inv }: { inv: Invoice }) {
  const t = useT();
  const f = useFormat();
  const c = inv.currency;
  const neg = (amount: string | undefined) => (isZero(amount) ? null : f.money(`-${amount}`, c));
  return (
    <div className="ml-auto flex w-full max-w-md flex-col text-callout">
      <TotalRow label={t("invoices.feesAmount")}>
        <MoneyOf m={inv.feesAmount} currency={c} />
      </TotalRow>
      {!isZero(inv.progressiveBillingCreditAmount?.amount) && (
        <TotalRow label={t("invoices.progressiveBillingCredit")}>
          {neg(inv.progressiveBillingCreditAmount?.amount)}
        </TotalRow>
      )}
      {inv.credits
        .filter((cr) => cr.appliedCouponId)
        .map((cr) => (
          <TotalRow key={cr.appliedCouponId} label={cr.label || t("invoices.coupon")}>
            {neg(cr.amount?.amount)}
          </TotalRow>
        ))}
      <TotalRow label={t("invoices.subTotalExcludingTaxes")}>
        <MoneyOf m={inv.subTotalExcludingTaxesAmount} currency={c} />
      </TotalRow>
      {inv.appliedTaxes.length === 0 ? (
        <TotalRow label={t("invoices.taxes")}>
          <MoneyOf m={inv.taxesAmount} currency={c} />
        </TotalRow>
      ) : (
        inv.appliedTaxes.map((tax) => (
          <TotalRow
            key={tax.taxId || tax.taxCode}
            label={t("invoices.taxLine", {
              name: tax.taxName || tax.taxCode,
              rate: f.number(tax.taxRate),
              base: f.money(tax.taxableAmount?.amount ?? "0", c),
            })}
          >
            <MoneyOf m={tax.amount} currency={c} />
          </TotalRow>
        ))
      )}
      <div className="my-1 border-border border-t" />
      <TotalRow label={t("invoices.subTotalIncludingTaxes")}>
        <MoneyOf m={inv.subTotalIncludingTaxesAmount} currency={c} />
      </TotalRow>
      {!isZero(inv.creditNotesAmount?.amount) && (
        <TotalRow label={t("invoices.creditNotesAmount")}>{neg(inv.creditNotesAmount?.amount)}</TotalRow>
      )}
      {!isZero(inv.prepaidCreditAmount?.amount) && (
        <TotalRow label={t("invoices.prepaidCredits")}>{neg(inv.prepaidCreditAmount?.amount)}</TotalRow>
      )}
      <div className="my-1 border-border border-t" />
      <TotalRow label={t("invoices.total")} strong>
        <MoneyOf m={inv.totalAmount} currency={c} />
      </TotalRow>
      {inv.status === InvoiceStatus.FINALIZED && (
        <>
          <TotalRow label={t("invoices.totalPaid")}>
            <MoneyOf m={inv.totalPaidAmount} currency={c} />
          </TotalRow>
          {!isZero(inv.offsetAmount?.amount) && (
            <TotalRow label={t("invoices.offset")}>{neg(inv.offsetAmount?.amount)}</TotalRow>
          )}
          <TotalRow label={t("invoices.totalDue")} strong>
            <MoneyOf m={inv.totalDueAmount} currency={c} />
          </TotalRow>
        </>
      )}
    </div>
  );
}

function InvoiceOverview() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const { invoiceId } = Route.useParams();
  const { data } = useSuspenseQuery(InvoiceService.method.getInvoice, { invoiceId });
  const inv = data.invoice!;
  const [adjusting, setAdjusting] = useState<Fee>();
  const draft = inv.status === InvoiceStatus.DRAFT;
  const onAdjust = draft && org.can("invoices:update") ? setAdjusting : undefined;
  const fees = inv.fees.filter((x) => !isZero(x.units) || !isZero(x.amount?.amount) || draft);
  const groups = inv.subscriptions.map((s) => ({ s, fees: fees.filter((x) => x.subscriptionId === s.subscriptionId) }));
  const known = new Set(inv.subscriptions.map((s) => s.subscriptionId));
  const others = fees.filter((x) => !x.subscriptionId || !known.has(x.subscriptionId));
  const day = (v: string | undefined) => (v ? <DateTime value={v} /> : undefined);

  return (
    <div className="grid gap-6 px-6 py-6 xl:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        {inv.errors.map((e) => (
          <Callout key={`${e.code}-${e.message}`} tone="danger" title={t(errorKey(e.code))}>
            {e.message}
          </Callout>
        ))}
        {inv.paymentDisputeLostAt && (
          <Callout tone="warning">
            {t("invoices.disputeLostOn", { date: f.date(dateOf(inv.paymentDisputeLostAt)!) })}
          </Callout>
        )}
        {groups.map(({ s, fees: list }) => (
          <Section
            key={s.subscriptionId}
            title={
              <Link
                to="/o/$org/subscriptions/$subscriptionId"
                params={{ org: org.id, subscriptionId: s.subscriptionId }}
                className="hover:underline"
              >
                {s.externalSubscriptionId || s.subscriptionId}
              </Link>
            }
            description={<Period range={s.period} />}
          >
            <Card>
              {list.length ? (
                <FeeRows fees={list} currency={inv.currency} onAdjust={onAdjust} />
              ) : (
                <p className="text-callout text-fg-muted">{t("invoices.noFees")}</p>
              )}
            </Card>
          </Section>
        ))}
        {(others.length > 0 || groups.length === 0) && (
          <Section title={groups.length ? t("invoices.otherFees") : t("invoices.fees")}>
            <Card>
              {others.length ? (
                <FeeRows fees={others} currency={inv.currency} onAdjust={onAdjust} />
              ) : (
                <p className="text-callout text-fg-muted">{t("invoices.noFees")}</p>
              )}
            </Card>
          </Section>
        )}
        <Card>
          <Totals inv={inv} />
        </Card>
        {inv.appliedInvoiceCustomSections.length > 0 && (
          <Section title={t("invoices.customSections")}>
            <Card>
              <DescriptionList
                items={inv.appliedInvoiceCustomSections.map((s) => ({
                  label: s.displayName || s.name,
                  value: <span className="whitespace-pre-line">{s.details}</span>,
                }))}
              />
            </Card>
          </Section>
        )}
      </div>
      <div className="flex flex-col gap-6">
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              items={[
                { label: t("invoices.issuingDate"), value: day(dayOf(inv.issuingDate)) },
                { label: t("invoices.paymentDueDate"), value: day(dayOf(inv.paymentDueDate)) },
                draft && {
                  label: t("invoices.expectedFinalization"),
                  value: day(dayOf(inv.expectedFinalizationDate)),
                },
                { label: t("invoices.netPaymentTerm"), value: t("common.days", { count: inv.netPaymentTermDays }) },
                draft && {
                  label: t("invoices.gracePeriod"),
                  value: t("common.days", { count: inv.appliedGracePeriodDays }),
                },
                { label: t("common.currency"), value: inv.currency },
                { label: t("invoices.purchaseOrder"), value: inv.purchaseOrderNumber || undefined },
                {
                  label: t("invoices.finalizedAt"),
                  value: inv.finalizedAt ? <DateTime value={dateOf(inv.finalizedAt)} time /> : undefined,
                },
                {
                  label: t("invoices.voidedAt"),
                  value: inv.voidedAt ? <DateTime value={dateOf(inv.voidedAt)} time /> : undefined,
                },
                !!inv.voidedInvoiceId && {
                  label: t("invoices.regeneratedFrom"),
                  value: (
                    <Link
                      to="/o/$org/invoices/$invoiceId"
                      params={{ org: org.id, invoiceId: inv.voidedInvoiceId }}
                      className="text-accent-fg hover:underline"
                    >
                      {t("invoices.viewInvoice")}
                    </Link>
                  ),
                },
                !!inv.regeneratedInvoiceId && {
                  label: t("invoices.regeneratedAs"),
                  value: (
                    <Link
                      to="/o/$org/invoices/$invoiceId"
                      params={{ org: org.id, invoiceId: inv.regeneratedInvoiceId }}
                      className="text-accent-fg hover:underline"
                    >
                      {t("invoices.viewInvoice")}
                    </Link>
                  ),
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(inv.createdAt)} time /> },
              ]}
            />
          </Card>
        </Section>
        <InvoiceSteps invoice={inv} />
        {inv.metadata.length > 0 && (
          <Section title={t("common.metadata")}>
            <Card>
              <DescriptionList items={inv.metadata.map((m) => ({ label: m.key, value: m.value }))} />
            </Card>
          </Section>
        )}
      </div>
      <AdjustFeeDialog
        invoiceId={invoiceId}
        fee={adjusting}
        currency={inv.currency}
        onOpenChange={(o) => !o && setAdjusting(undefined)}
      />
    </div>
  );
}

function errorKey(code: InvoiceErrorCode) {
  switch (code) {
    case InvoiceErrorCode.TAX_ERROR:
      return "invoices.error.tax" as const;
    case InvoiceErrorCode.TAX_VOIDING_ERROR:
      return "invoices.error.taxVoiding" as const;
    case InvoiceErrorCode.INVOICE_GENERATION_ERROR:
      return "invoices.error.generation" as const;
    default:
      return "invoices.error.other" as const;
  }
}
