import { createFileRoute } from "@tanstack/react-router";
import { Interval } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FilterSelect, filterSearch, useFilter } from "./-kit.tsx";
import { intervalKeys } from "./-lib.ts";
import { PlanTable } from "./-plan-list.tsx";

export const Route = createFileRoute("/o/$org/plans/")({
  validateSearch: filterSearch(["interval"]),
  component: Plans,
});

const intervalName: Record<string, string> = {
  weekly: Interval[Interval.WEEKLY],
  monthly: Interval[Interval.MONTHLY],
  quarterly: Interval[Interval.QUARTERLY],
  semiannual: Interval[Interval.SEMIANNUAL],
  yearly: Interval[Interval.YEARLY],
};

function Plans() {
  const t = useT();
  const org = useOrg();
  const q = useListSearch();
  const interval = useFilter("interval");
  const filter = interval && intervalName[interval] ? `interval = "${intervalName[interval]}"` : "";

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
