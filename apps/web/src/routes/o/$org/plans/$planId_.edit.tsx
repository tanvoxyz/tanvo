import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { EntitlementService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Button } from "@tanvo/ui/button";
import { Checkbox } from "@tanvo/ui/checkbox";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Spinner } from "@tanvo/ui/spinner";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { errorMessage } from "~/lib/query.ts";
import { PlanFields, usePlanForm } from "./-form.tsx";
import {
  entitlementsChanged,
  entitlementsOf,
  type PlanValues,
  planChanges,
  planFieldName,
  planOf,
  planValues,
} from "./-lib.ts";

export const Route = createFileRoute("/o/$org/plans/$planId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, PlanService.method.getPlan, { planId: params.planId }),
  component: EditPlan,
});

function EditPlan() {
  const org = useOrg();
  const { planId } = Route.useParams();
  const ents = useQuery(EntitlementService.method.listEntitlements, { planId }, { enabled: org.can("features:read") });
  if (org.can("features:read") && ents.isPending)
    return (
      <div className="flex flex-1 items-center justify-center p-10">
        <Spinner />
      </div>
    );
  return <PlanEdit entitlements={ents.data?.entitlements ?? []} />;
}

function PlanEdit({ entitlements }: { entitlements: Parameters<typeof planValues>[1] }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { planId } = Route.useParams();
  const { data } = useSuspenseQuery(PlanService.method.getPlan, { planId });
  const p = data.plan!;
  const [initial] = useState(() => planValues(p, entitlements));
  const overrides = useQuery(PlanService.method.listPlans, { filter: `parent_id = "${p.id}"`, pageSize: 1 });
  const hasOverrides = (overrides.data?.plans.length ?? 0) > 0;
  const server = useServerErrors(planFieldName);
  const update = useMutation(PlanService.method.updatePlan, { meta: { silent: true } });
  const replace = useMutation(EntitlementService.method.replaceEntitlements, { meta: { silent: true } });
  const [pending, setPending] = useState<PlanValues | null>(null);
  const [cascade, setCascade] = useState(true);
  const params = { org: org.id, planId };
  const back = () => navigate({ to: "/o/$org/plans/$planId", params });

  const save = async (values: PlanValues, cascadeUpdates: boolean) => {
    const paths = planChanges(initial, values);
    if (paths.length) {
      try {
        await update.mutateAsync({ plan: planOf(values, p.id), updateMask: { paths }, cascadeUpdates });
      } catch (err) {
        server.capture(err);
        return;
      }
    }
    if (entitlementsChanged(initial, values)) {
      try {
        await replace.mutateAsync({ planId: p.id, entitlements: entitlementsOf(values) });
      } catch (err) {
        toast(t("plans.entitlementsFailed", { error: errorMessage(err) }), { type: "error" });
        return;
      }
    }
    await queryClient.invalidateQueries();
    if (paths.length || entitlementsChanged(initial, values)) toast(t("plans.updated"), { type: "success" });
    await back();
  };

  const form = usePlanForm(initial, async (values) => {
    if (hasOverrides && planChanges(initial, values).length) {
      setPending(values);
      return;
    }
    await save(values, false);
  });

  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("plans.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/plans" params={{ org: org.id }}>
                {t("plans.title")}
              </Link>,
              <Link key="plan" to="/o/$org/plans/$planId" params={params}>
                {p.name}
              </Link>,
              t("common.edit"),
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            <form.AppForm>
              <form.SubmitButton>{t("common.save")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <PlanFields form={form} editing locked={p.activeSubscriptionsCount > 0} />
      </FormPage>
      <Confirm
        open={!!pending}
        onOpenChange={(o) => !o && setPending(null)}
        title={t("plans.cascadeTitle")}
        description={t("plans.cascadeHint")}
        confirmLabel={t("common.save")}
        onConfirm={async () => {
          if (pending) await save(pending, cascade);
          setPending(null);
        }}
      >
        <Checkbox label={t("plans.cascade")} checked={cascade} onCheckedChange={setCascade} />
      </Confirm>
    </ServerErrors>
  );
}
