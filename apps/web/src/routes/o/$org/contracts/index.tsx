import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { ButtonLink } from "~/components/link.tsx";
import { SearchField } from "~/components/search.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { FilterSelect } from "../plans/-kit.tsx";
import { ContractTable, type ContractView, contractView, contractViews } from "./-lib.tsx";

type ContractsSearch = { q?: string; view?: ContractView; overrides?: "yes" | "no" };

export const Route = createFileRoute("/o/$org/contracts/")({
  validateSearch: (s: Record<string, unknown>): ContractsSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: contractView(s.view),
    overrides: s.overrides === "yes" || s.overrides === "no" ? s.overrides : undefined,
  }),
  component: Contracts,
});

function Contracts() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const { q, view = "active", overrides } = Route.useSearch();
  const filter = [contractViews[view], overrides && `has_rate_overrides = ${overrides === "yes" ? "true" : "false"}`]
    .filter(Boolean)
    .join(" AND ");
  const create = org.can("contracts:create") && (
    <ButtonLink to="/o/$org/contracts/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("contracts.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader title={t("contracts.title")} description={t("contracts.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("contracts.searchPlaceholder")} />
        <FilterSelect
          name="overrides"
          label={t("contracts.rateOverrides")}
          allLabel={t("contracts.anyRateOverrides")}
          options={[
            { value: "yes", label: t("contracts.withRateOverrides") },
            { value: "no", label: t("contracts.withoutRateOverrides") },
          ]}
        />
        <div className="overflow-x-auto">
          <Segmented
            size="sm"
            aria-label={t("contracts.view")}
            value={view}
            onValueChange={(v) =>
              navigate({
                search: (s: ContractsSearch) => ({ ...s, view: contractView(v) }),
                replace: true,
              })
            }
            options={(Object.keys(contractViews) as ContractView[]).map((v) => ({
              value: v,
              label: t(`contracts.view.${v}`),
            }))}
          />
        </div>
      </Toolbar>
      <ContractTable
        label={t("contracts.title")}
        filter={filter}
        search={q}
        empty={
          q || overrides || view !== "active" ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="contracts"
              title={t("contracts.emptyTitle")}
              description={t("contracts.emptyHint")}
              actions={create}
            />
          )
        }
      />
    </Main>
  );
}
