import { createFileRoute } from "@tanstack/react-router";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { FilterSelect, filterSearch, useFilter } from "./-kit.tsx";
import { intervalKeys } from "./-lib.ts";
import { PlanTable } from "./-plan-list.tsx";

/** The search of the page: its filters. */
const search = filterSearch(["interval"]);

export const Route = createFileRoute("/o/$org/plans/")({
  validateSearch: search,
  loaderDeps: ({ search: s }) => search(s),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, PlanService.method.listPlans, {
      search: deps.q,
      filter: planFilter(deps.interval),
    }),
  component: Plans,
});

const intervalName: Record<string, string> = {
  weekly: Interval[Interval.WEEKLY],
  monthly: Interval[Interval.MONTHLY],
  quarterly: Interval[Interval.QUARTERLY],
  semiannual: Interval[Interval.SEMIANNUAL],
  yearly: Interval[Interval.YEARLY],
};

/** The filter of the plans list for an interval filter. */
const planFilter = (interval = "") => (intervalName[interval] ? `interval = "${intervalName[interval]}"` : "");

function Plans() {
  const t = useT();
  const org = useOrg();
  const q = useListSearch();
  const interval = useFilter("interval");
  const filter = planFilter(interval);

  const create = org.can("plans:create") && (
    <ButtonLink to="/o/$org/plans/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("plans.new")}
    </ButtonLink>
  );
  const filtered = !!(q || interval);

  return (
    <Main>
      <PageHeader title={t("plans.title")} description={t("plans.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("plans.searchPlaceholder")} />
        <FilterSelect
          name="interval"
          label={t("plans.interval")}
          allLabel={t("plans.allIntervals")}
          options={intervalKeys.map((k) => ({ value: k, label: t(`plans.intervals.${k}`) }))}
        />
      </Toolbar>
      <PlanTable filter={filter} search={q} filtered={filtered} empty={create} />
    </Main>
  );
}
