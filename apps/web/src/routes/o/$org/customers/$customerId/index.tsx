import { isFieldSet } from "@bufbuild/protobuf";
import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import type { Address } from "@tanvo/proto/tanvo/common/v1/types_pb";
import {
  CustomerErrorCode,
  CustomerSchema,
  CustomerService,
  CustomerType,
} from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section } from "@tanvo/ui/card";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { ButtonLink } from "~/components/link.tsx";
import { countryName } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { ContractTable } from "../../contracts/-lib.tsx";
import { SubscriptionTable } from "../../subscriptions/-lib.tsx";
import { CustomerSummary } from "./-summary.tsx";

/** The subscriptions the overview lists: those not ended. */
const currentSubscriptions = 'status = "active" OR status = "pending" OR status = "incomplete"';

export const Route = createFileRoute("/o/$org/customers/$customerId/")({
  component: CustomerOverview,
});

function AddressBlock({ a }: { a: Address | undefined }) {
  const { locale } = useI18n();
  if (!a || !(a.line1 || a.city || a.country)) return <span className="text-fg-subtle">—</span>;
  return (
    <address className="not-italic">
      {[a.line1, a.line2, [a.zipcode, a.city].filter(Boolean).join(" "), a.state, countryName(locale, a.country)]
        .filter(Boolean)
        .map((l) => (
          <div key={l}>{l}</div>
        ))}
    </address>
  );
}

function CustomerOverview() {
  const t = useT();
  const { locale } = useI18n();
  const org = useOrg();
  const { customerId } = Route.useParams();
  const { data } = useSuspenseQuery(CustomerService.method.getCustomer, { customerId });
  const c = data.customer!;
  const entity = useQuery(
    BillingEntityService.method.getBillingEntity,
    { billingEntityId: c.billingEntityId },
    { enabled: !!c.billingEntityId },
  ).data?.billingEntity;
  const days = (field: "netPaymentTermDays" | "invoiceGracePeriodDays") =>
    isFieldSet(c, CustomerSchema.field[field]) ? t("common.days", { count: c[field] }) : undefined;
  const params = { org: org.id, customerId };
  const contractFilter = `external_customer_id = ${JSON.stringify(c.externalId)}`;
  const hasContracts =
    (useQuery(ContractService.method.listContracts, { filter: contractFilter, pageSize: 1 }).data?.contracts.length ??
      0) > 0;
  const language = (l: string) => (l ? new Intl.DisplayNames([locale], { type: "language" }).of(l) : undefined);

  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        {c.errors.some((e) => e.code === CustomerErrorCode.TAX_ERROR) && (
          <Callout tone="warning">{t("customers.taxError")}</Callout>
        )}
        <CustomerSummary customer={c} />
        <Section
          title={t("customers.currentSubscriptions")}
          actions={
            <Link
              to="/o/$org/customers/$customerId/subscriptions"
              params={params}
              className="text-callout text-accent-fg hover:underline"
            >
              {t("common.viewAll")}
            </Link>
          }
        >
          <SubscriptionTable
            label={t("customers.currentSubscriptions")}
            customerId={customerId}
            filter={currentSubscriptions}
            hideCustomer
            empty={
              <EmptyState
                icon="subscriptions"
                title={t("subscriptions.emptyTitle")}
                description={t("subscriptions.emptyHint")}
                actions={
                  org.can("subscriptions:create") && (
                    <ButtonLink
                      icon="add"
                      to="/o/$org/subscriptions/new"
                      params={{ org: org.id }}
                      search={{ customerId }}
                    >
                      {t("subscriptions.new")}
                    </ButtonLink>
                  )
                }
              />
            }
          />
        </Section>
        {hasContracts && (
          <Section
            title={t("customers.activeContracts")}
            actions={
              <Link
                to="/o/$org/customers/$customerId/contracts"
                params={params}
                className="text-callout text-accent-fg hover:underline"
              >
                {t("common.viewAll")}
              </Link>
            }
          >
            <ContractTable label={t("customers.activeContracts")} filter={contractFilter} hideCustomer empty={null} />
          </Section>
        )}
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                {
                  label: t("customers.type"),
                  value: t(
                    c.customerType === CustomerType.INDIVIDUAL ? "customers.type.individual" : "customers.type.company",
                  ),
                },
                { label: t("customers.externalId"), value: <span className="font-mono">{c.externalId}</span> },
                { label: t("customers.email"), value: c.email || undefined },
                { label: t("customers.phone"), value: c.phone || undefined },
                {
                  label: t("customers.url"),
                  value: c.url ? (
                    <a href={c.url} target="_blank" rel="noreferrer" className="text-accent-fg hover:underline">
                      {c.url}
                    </a>
                  ) : undefined,
                },
                { label: t("customers.billingEntity"), value: entity ? entity.name || entity.code : undefined },
                { label: t("customers.legalName"), value: c.legalName || undefined },
                { label: t("customers.legalNumber"), value: c.legalNumber || undefined },
                { label: t("customers.taxId"), value: c.taxIdentificationNumber || undefined },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("customers.sectionAddress")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("customers.billingAddress"), value: <AddressBlock a={c.billingAddress} /> },
                { label: t("customers.shippingAddress"), value: <AddressBlock a={c.shippingAddress} /> },
              ]}
            />
          </Card>
        </Section>
        {c.metadata.length > 0 && (
          <Section title={t("common.metadata")}>
            <Card>
              <DescriptionList
                columns={2}
                items={c.metadata.map((m) => ({
                  label: (
                    <span className="flex items-center gap-1.5">
                      {m.key}
                      {m.displayInInvoice && <Badge>{t("customers.displayInInvoice")}</Badge>}
                    </span>
                  ),
                  value: m.value,
                }))}
              />
            </Card>
          </Section>
        )}
      </div>
      <div className="flex flex-col gap-6">
        <Section title={t("customers.sectionBilling")}>
          <Card>
            <DescriptionList
              items={[
                { label: t("customers.currency"), value: c.currency || undefined },
                { label: t("customers.timezone"), value: c.applicableTimezone || c.timezone || undefined },
                { label: t("customers.documentLocale"), value: language(c.documentLocale) },
                { label: t("customers.netPaymentTerm"), value: days("netPaymentTermDays") },
                { label: t("customers.gracePeriod"), value: days("invoiceGracePeriodDays") },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(c.createdAt)} time /> },
              ]}
            />
          </Card>
        </Section>
        <Section title={t("customers.connections")}>
          <Card>
            {c.connections.length === 0 ? (
              <p className="text-callout text-fg-muted">{t("customers.noConnections")}</p>
            ) : (
              <ul className="flex flex-col gap-3">
                {c.connections.map((x) => (
                  <li key={x.integrationId} className="flex items-center justify-between gap-3">
                    <span className="flex min-w-0 flex-col">
                      <span className="font-medium text-fg capitalize">{x.provider}</span>
                      <span className="truncate font-mono text-caption text-fg-subtle">
                        {x.externalCustomerId || "—"}
                      </span>
                    </span>
                    <span className="flex gap-1">
                      {x.isDefault && <Badge tone="accent">{t("common.default")}</Badge>}
                      {x.syncWithProvider && <Badge tone="success">{t("customers.syncWithProvider")}</Badge>}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </Section>
      </div>
    </div>
  );
}
