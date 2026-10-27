import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Section } from "@tanvo/ui/card";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Segmented } from "@tanvo/ui/tabs";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FilteredEmpty } from "../../invoices/-lib.tsx";
import { SubscriptionTable } from "../../subscriptions/-lib.tsx";

const views = {
  current: 'status = "active" OR status = "pending" OR status = "incomplete"',
  terminated: 'status = "terminated"',
  canceled: 'status = "canceled"',
} as const;

type View = keyof typeof views;

export const Route = createFileRoute("/o/$org/customers/$customerId/subscriptions")({
  validateSearch: (s: Record<string, unknown>): { view?: View } => ({
    view: typeof s.view === "string" && s.view in views && s.view !== "current" ? (s.view as View) : undefined,
  }),
  component: CustomerSubscriptions,
});

function CustomerSubscriptions() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const { customerId } = Route.useParams();
  const { view = "current" } = Route.useSearch();
  return (
    <div className="px-6 py-6">
      <Section
        title={t("subscriptions.title")}
        actions={
          <>
            <Segmented
              size="sm"
              aria-label={t("subscriptions.view")}
              value={view}
              onValueChange={(v) => navigate({ search: { view: v === "current" ? undefined : v }, replace: true })}
              options={(Object.keys(views) as View[]).map((v) => ({ value: v, label: t(`subscriptions.view.${v}`) }))}
            />
            {org.can("subscriptions:create") && (
              <ButtonLink
                size="sm"
                icon="add"
                to="/o/$org/subscriptions/new"
                params={{ org: org.id }}
                search={{ customerId }}
              >
                {t("subscriptions.new")}
              </ButtonLink>
            )}
          </>
        }
      >
        <SubscriptionTable
          label={t("subscriptions.title")}
          customerId={customerId}
          filter={views[view]}
          hideCustomer
          empty={
            view !== "current" ? (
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
      </Section>
    </div>
  );
}
