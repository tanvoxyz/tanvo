import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { InvoiceCustomSectionService } from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { BillingTime } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Card, Section } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { useOrg } from "~/lib/org.tsx";
import { dateOf, dayOf } from "~/lib/proto.ts";
import { CustomerName } from "../../invoices/-lib.tsx";
import { YesNo } from "../../plans/-kit.tsx";
import { PlanName } from "../../subscriptions/-lib.tsx";
import { useContract } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/contracts/$externalId/")({
  component: ContractOverview,
});

function ContractOverview() {
  const t = useT();
  const org = useOrg();
  const c = useContract();
  const entities = useQuery(
    BillingEntityService.method.listBillingEntities,
    { pageSize: 100 },
    { enabled: !!c.billingEntityId && org.can("billing_entities:read") },
  ).data?.billingEntities;
  const sections = useQuery(
    InvoiceCustomSectionService.method.listInvoiceCustomSections,
    { pageSize: 100 },
    { enabled: c.invoiceCustomSectionIds.length > 0 && org.can("invoice_custom_sections:read") },
  ).data?.invoiceCustomSections;
  const entity = entities?.find((e) => e.id === c.billingEntityId);
  const paymentType =
    c.paymentMethodType === PaymentMethodType.PROVIDER
      ? t("subscriptions.paymentMethod.provider")
      : c.paymentMethodType === PaymentMethodType.MANUAL
        ? t("subscriptions.paymentMethod.manual")
        : t("subscriptions.paymentMethod.inherit");

  return (
    <div className="flex flex-col gap-6 px-6 py-6">
      <Section title={t("common.details")}>
        <Card>
          <DescriptionList
            columns={2}
            items={[
              { label: t("contracts.externalId"), value: <span className="font-mono">{c.externalId}</span> },
              {
                label: t("contracts.customer"),
                value: (
                  <Link
                    to="/o/$org/customers/$customerId"
                    params={{ org: org.id, customerId: c.customerId }}
                    className="hover:underline"
                  >
                    <CustomerName id={c.customerId} />
                  </Link>
                ),
              },
              {
                label: t("contracts.plan"),
                value: c.planId ? (
                  <Link
                    to="/o/$org/plans/$planId"
                    params={{ org: org.id, planId: c.planId }}
                    className="hover:underline"
                  >
                    <PlanName id={c.planId} />
                  </Link>
                ) : (
                  t("contracts.noPlan")
                ),
              },
              { label: t("common.currency"), value: c.currency || "—" },
              {
                label: t("contracts.billingTime"),
                value:
                  c.billingTime === BillingTime.ANNIVERSARY
                    ? t("subscriptions.billingTime.anniversary")
                    : t("subscriptions.billingTime.calendar"),
              },
              {
                label: t("contracts.anchorDate"),
                value: (
                  <span>
                    <DateTime value={dayOf(c.effectiveBillingAnchorDate)} />
                    {!c.billingAnchorDate && (
                      <span className="text-fg-subtle"> · {t("contracts.anchorFromStart")}</span>
                    )}
                  </span>
                ),
              },
              { label: t("contracts.startedAt"), value: <DateTime value={dateOf(c.startedAt)} time /> },
              {
                label: t("contracts.endedAt"),
                value: c.endedAt ? <DateTime value={dateOf(c.endedAt)} time /> : t("contracts.openEnded"),
              },
              c.terminatedAt && {
                label: t("contracts.terminatedAt"),
                value: <DateTime value={dateOf(c.terminatedAt)} time />,
              },
              c.canceledAt && {
                label: t("contracts.canceledAt"),
                value: <DateTime value={dateOf(c.canceledAt)} time />,
              },
              { label: t("common.createdAt"), value: <DateTime value={dateOf(c.createdAt)} time /> },
              { label: t("common.updatedAt"), value: <DateTime value={dateOf(c.updatedAt)} time /> },
            ]}
          />
        </Card>
      </Section>
      <Section title={t("contracts.invoicing")}>
        <Card>
          <DescriptionList
            columns={2}
            items={[
              { label: t("contracts.purchaseOrder"), value: c.purchaseOrderNumber || "—" },
              {
                label: t("contracts.billingEntity"),
                value: c.billingEntityId
                  ? (entity?.name ?? c.billingEntityId.slice(0, 8))
                  : t("contracts.customerDefault"),
              },
              { label: t("contracts.consolidateInvoice"), value: <YesNo value={c.consolidateInvoice} /> },
              {
                label: t("contracts.paymentMethodType"),
                value: (
                  <span>
                    {paymentType}
                    {c.paymentMethodId && (
                      <span className="font-mono text-fg-subtle"> · {c.paymentMethodId.slice(0, 8)}</span>
                    )}
                  </span>
                ),
              },
              {
                label: t("contracts.customSections"),
                value: c.skipInvoiceCustomSections
                  ? t("contracts.sectionsSkipped")
                  : c.invoiceCustomSectionIds.length === 0
                    ? t("contracts.customSectionsInherit")
                    : c.invoiceCustomSectionIds
                        .map((id) => sections?.find((s) => s.id === id)?.name ?? id.slice(0, 8))
                        .join(", "),
              },
            ]}
          />
        </Card>
      </Section>
    </div>
  );
}
