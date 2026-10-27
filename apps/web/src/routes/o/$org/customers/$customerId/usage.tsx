import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Select } from "@tanvo/ui/select";
import { Skeleton } from "@tanvo/ui/skeleton";
import { QueryError } from "~/components/page.tsx";
import { subscriptionName } from "../../subscriptions/-lib.tsx";
import { UsagePanel } from "../../subscriptions/-usage.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/usage")({
  validateSearch: (s: Record<string, unknown>): { subscriptionId?: string } => ({
    subscriptionId: typeof s.subscriptionId === "string" && s.subscriptionId ? s.subscriptionId : undefined,
  }),
  component: CustomerUsage,
});

function CustomerUsage() {
  const t = useT();
  const navigate = useNavigate({ from: Route.fullPath });
  const { customerId } = Route.useParams();
  const search = Route.useSearch();
  const q = useQuery(SubscriptionService.method.listSubscriptions, {
    customerId,
    filter: 'status = "active"',
    pageSize: 100,
  });
  const subs = q.data?.subscriptions ?? [];
  const selected = subs.find((s) => s.id === search.subscriptionId) ?? subs[0];
  return (
    <div className="flex flex-col gap-6 px-6 py-6">
      {q.isError ? (
        <QueryError error={q.error} retry={() => q.refetch()} />
      ) : q.isPending ? (
        <Skeleton className="h-48 w-full" />
      ) : !selected ? (
        <EmptyState icon="analytics" title={t("customers.noUsage")} description={t("customers.noUsageHint")} />
      ) : (
        <>
          {subs.length > 1 && (
            <Field label={t("subscriptions.subscription")} className="max-w-sm">
              <Select
                aria-label={t("subscriptions.subscription")}
                options={subs.map((s) => ({ value: s.id, label: subscriptionName(s) }))}
                value={selected.id}
                onValueChange={(v) => navigate({ search: { subscriptionId: v }, replace: true })}
              />
            </Field>
          )}
          <UsagePanel key={selected.id} customerId={customerId} subscriptionId={selected.id} />
        </>
      )}
    </div>
  );
}
