// Plan and billing (cloud §11): the organization's Tanvo Cloud plan, and a
// link to its customer portal in the billing organization, where its
// usage and invoices are. Tanvo Cloud only.
import { Code } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { AccountService } from "@tanvo/proto/tanvo/cloud/v1/cloud_pb";
import { buttonClass } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DescriptionList, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Skeleton } from "@tanvo/ui/skeleton";
import { QueryError } from "~/components/page.tsx";
import { fetchCapabilities } from "~/lib/cloud.tsx";
import { useOrg } from "~/lib/org.tsx";
import { isCode } from "~/lib/query.ts";

export const Route = createFileRoute("/o/$org/settings/plan")({
  beforeLoad: async ({ context, params }) => {
    if (!(await fetchCapabilities(context.queryClient)).billing) {
      throw redirect({ to: "/o/$org/settings", params: { org: params.org } });
    }
  },
  component: PlanBilling,
});

function PlanBilling() {
  const t = useT();
  const org = useOrg();
  const billing = useQuery(AccountService.method.getOrganizationBilling, { organizationId: org.id });
  const data = billing.data;
  return (
    <Main>
      <PageHeader title={t("cloud.planBilling")} description={t("cloud.planBillingHint")} />
      <div className="flex w-full max-w-4xl flex-col gap-8 px-6 py-6">
        {billing.isPending && <Skeleton className="h-24 w-full" />}
        {billing.error &&
          (isCode(billing.error, Code.NotFound) ? (
            <Callout tone="neutral">{t("cloud.noSubscription")}</Callout>
          ) : (
            <QueryError error={billing.error} retry={() => void billing.refetch()} className="mx-0" />
          ))}
        {data && (
          <>
            <Section title={t("cloud.plan")}>
              <Card>
                <DescriptionList
                  columns={2}
                  items={[
                    { label: t("cloud.plan"), value: data.planName || data.plan },
                    org.cloud?.region && { label: t("cloud.region"), value: org.cloud.region.city },
                  ]}
                />
              </Card>
            </Section>
            {data.portalUrl && (
              <Section title={t("cloud.usageInvoices")} description={t("cloud.usageInvoicesHint")}>
                <div>
                  <a href={data.portalUrl} target="_blank" rel="noreferrer" className={buttonClass("primary")}>
                    {t("cloud.openPortal")}
                    <Icon name="external" size={14} />
                  </a>
                </div>
              </Section>
            )}
          </>
        )}
      </div>
    </Main>
  );
}
