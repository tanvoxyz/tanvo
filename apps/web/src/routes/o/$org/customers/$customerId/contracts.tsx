import { useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Segmented } from "@tanvo/ui/tabs";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { ContractTable, type ContractView, contractView, contractViews } from "../../contracts/-lib.tsx";
import { FilteredEmpty } from "../../invoices/-lib.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/contracts")({
  validateSearch: (s: Record<string, unknown>): { view?: ContractView } => ({ view: contractView(s.view) }),
  component: CustomerContracts,
});

function CustomerContracts() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const { customerId } = Route.useParams();
  const { view = "active" } = Route.useSearch();
  const c = useSuspenseQuery(CustomerService.method.getCustomer, { customerId }).data.customer!;
  const filter = [contractViews[view], `external_customer_id = "${c.externalId}"`].filter(Boolean).join(" AND ");
  return (
    <div className="px-6 py-6">
      <Section
        title={t("contracts.title")}
        actions={
          <>
            <Segmented
              size="sm"
              aria-label={t("contracts.view")}
              value={view}
              onValueChange={(v) => navigate({ search: { view: contractView(v) }, replace: true })}
              options={(Object.keys(contractViews) as ContractView[]).map((v) => ({
                value: v,
                label: t(`contracts.view.${v}`),
              }))}
            />
            {org.can("contracts:create") && (
              <ButtonLink
                size="sm"
                icon="add"
                to="/o/$org/contracts/new"
                params={{ org: org.id }}
                search={{ customerId }}
              >
                {t("contracts.new")}
              </ButtonLink>
            )}
          </>
        }
      >
        <ContractTable
          label={t("contracts.title")}
          filter={filter}
          hideCustomer
          empty={
            view !== "active" ? (
              <FilteredEmpty />
            ) : (
              <EmptyState
                icon="contracts"
                title={t("contracts.emptyTitle")}
                description={t("contracts.customerEmptyHint")}
              />
            )
          }
        />
      </Section>
    </div>
  );
}
