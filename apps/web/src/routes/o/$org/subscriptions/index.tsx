import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import {
  equals,
  type FilterSpecs,
  type FilterValues,
  filterOf,
  filterValues,
  isTrue,
  ListFilters,
} from "~/components/filters.tsx";
import { SearchField } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { planField, useBillingEntityField } from "../-filters.tsx";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { SubscriptionTable } from "./-lib.tsx";

/** The status views of the list; the API lists active and pending ones by default. */
const views = {
  current: "",
  active: 'status = "active"',
  pending: 'status = "pending" OR status = "incomplete"',
  terminated: 'status = "terminated"',
  canceled: 'status = "canceled"',
} as const;

type View = keyof typeof views;

/** The filters of the subscription list. */
const specs: FilterSpecs = {
  plan: equals("plan_id"),
  externalId: equals("external_id"),
  entity: equals("billing_entity_id"),
  overridden: isTrue("overridden"),
};

type SubscriptionsSearch = { q?: string; view?: View } & FilterValues;

/** The filter of the subscription list for the page's view and filters. */
const subscriptionFilter = ({ q: _, view = "current", ...values }: SubscriptionsSearch) =>
  filterOf(specs, values, views[view as View]);

export const Route = createFileRoute("/o/$org/subscriptions/")({
  validateSearch: (s: Record<string, unknown>): SubscriptionsSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in views && s.view !== "current" ? (s.view as View) : undefined,
    ...filterValues(specs, s),
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, SubscriptionService.method.listSubscriptions, {
      search: deps.q,
      filter: subscriptionFilter(deps),
    }),
  component: Subscriptions,
});

function Subscriptions() {
  const t = useT();
  const navigate = useNavigate({ from: Route.fullPath });
  const search = Route.useSearch();
  const { q, view = "current" } = search;
  const filter = subscriptionFilter(search);
  const fields = [
    planField(t("filters.plan")),
    { key: "externalId", label: t("filters.externalId"), kind: "text", mono: true } as const,
    useBillingEntityField(t("filters.billingEntity")),
    { key: "overridden", label: t("filters.overridden"), kind: "boolean" } as const,
  ];
  return (
    <Main>
      <PageHeader title={t("subscriptions.title")} description={t("subscriptions.description")} />
      <Toolbar>
        <SearchField placeholder={t("subscriptions.searchPlaceholder")} />
        <div className="overflow-x-auto">
          <Segmented
            size="sm"
            aria-label={t("subscriptions.view")}
            value={view}
            onValueChange={(v) =>
              navigate({
                search: (s: SubscriptionsSearch) => ({ ...s, view: v === "current" ? undefined : v }),
                replace: true,
              })
            }
            options={(Object.keys(views) as View[]).map((v) => ({ value: v, label: t(`subscriptions.view.${v}`) }))}
          />
        </div>
        <ListFilters fields={fields} />
      </Toolbar>
      <SubscriptionTable
        label={t("subscriptions.title")}
        filter={filter}
        search={q}
        empty={
          q || filter ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="subscriptions"
              title={t("subscriptions.emptyTitle")}
              description={t("subscriptions.emptyHint")}
            />
          )
        }
      />
    </Main>
  );
}
