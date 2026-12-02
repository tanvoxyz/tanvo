import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { SearchField } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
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

type SubscriptionsSearch = { q?: string; view?: View };

export const Route = createFileRoute("/o/$org/subscriptions/")({
  validateSearch: (s: Record<string, unknown>): SubscriptionsSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in views && s.view !== "current" ? (s.view as View) : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, SubscriptionService.method.listSubscriptions, {
      search: deps.q,
      filter: views[deps.view ?? "current"],
    }),
  component: Subscriptions,
});

function Subscriptions() {
  const t = useT();
  const navigate = useNavigate({ from: Route.fullPath });
  const { q, view = "current" } = Route.useSearch();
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
      </Toolbar>
      <SubscriptionTable
        label={t("subscriptions.title")}
        filter={views[view]}
        search={q}
        empty={
          q || view !== "current" ? (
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
