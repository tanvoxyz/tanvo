import { useMutation, useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { EntitlementService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { Button } from "@tanvo/ui/button";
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
import { entitlementsOf, type PlanValues, planFieldName, planOf, planValues } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/plans/new")({
  validateSearch: (s: Record<string, unknown>): { from?: string } =>
    typeof s.from === "string" && s.from ? { from: s.from } : {},
  loaderDeps: ({ search }) => ({ from: search.from }),
  loader: ({ context, params, deps }) =>
    deps.from ? ensure(context.queryClient, params.org, PlanService.method.getPlan, { planId: deps.from }) : undefined,
  component: NewPlan,
});

function NewPlan() {
  const org = useOrg();
  const { from } = Route.useSearch();
  const source = useQuery(PlanService.method.getPlan, { planId: from ?? "" }, { enabled: !!from }).data?.plan;
  const ents = useQuery(
    EntitlementService.method.listEntitlements,
    { planId: from ?? "" },
    { enabled: !!from && org.can("features:read") },
  );
  // A duplicate waits for the source's entitlements so that they are copied too.
  if (from && org.can("features:read") && ents.isPending)
    return (
      <div className="flex flex-1 items-center justify-center p-10">
        <Spinner />
      </div>
    );
  return (
    <PlanCreate
      initial={planValues(source, ents.data?.entitlements ?? [], true)}
      duplicate={!!source}
      key={source?.id ?? "new"}
    />
  );
}

function PlanCreate({ initial: start, duplicate }: { initial: PlanValues; duplicate: boolean }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const server = useServerErrors(planFieldName);
  const createPlan = useMutation(PlanService.method.createPlan, { meta: { silent: true } });
  const replace = useMutation(EntitlementService.method.replaceEntitlements, { meta: { silent: true } });
  const [initial] = useState(start);
  const form = usePlanForm(initial, async (values) => {
    let planId: string;
    try {
      const res = await createPlan.mutateAsync({ plan: planOf(values) });
      planId = res.plan?.id ?? "";
    } catch (err) {
      server.capture(err);
      return;
    }
    const entitlements = entitlementsOf(values);
    if (entitlements.length) {
      try {
        await replace.mutateAsync({ planId, entitlements });
      } catch (err) {
        toast(t("plans.entitlementsFailed", { error: errorMessage(err) }), { type: "error" });
      }
    }
    toast(t("plans.created"), { type: "success" });
    await navigate({ to: "/o/$org/plans/$planId", params: { org: org.id, planId } });
  });
  const back = () => navigate({ to: "/o/$org/plans", params: { org: org.id } });
  const title = duplicate ? t("plans.duplicate") : t("plans.new");
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={title}
        description={t("plans.formDescription")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/plans" params={{ org: org.id }}>
                {t("plans.title")}
              </Link>,
              title,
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
              <form.SubmitButton>{t("common.create")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <PlanFields form={form} editing={false} locked={false} />
      </FormPage>
    </ServerErrors>
  );
}
