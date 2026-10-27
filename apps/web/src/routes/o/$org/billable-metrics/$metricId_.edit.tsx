import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { MetricFields, metricChanges, metricFieldName, metricOf, metricValues, useMetricForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/billable-metrics/$metricId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, BillableMetricService.method.getBillableMetric, {
      billableMetricId: params.metricId,
    }),
  component: EditMetric,
});

function EditMetric() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { metricId } = Route.useParams();
  const { data } = useSuspenseQuery(BillableMetricService.method.getBillableMetric, { billableMetricId: metricId });
  const m = data.billableMetric!;
  const initial = useMemo(() => metricValues(m), [m]);
  const server = useServerErrors(metricFieldName);
  const update = useMutation(BillableMetricService.method.updateBillableMetric, { meta: { silent: true } });
  const params = { org: org.id, metricId };
  const back = () => navigate({ to: "/o/$org/billable-metrics/$metricId", params });
  const form = useMetricForm(initial, async (values) => {
    const paths = metricChanges(initial, values);
    if (paths.length === 0) return void back();
    try {
      await update.mutateAsync({ billableMetric: metricOf(values, m.id), updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("metrics.updated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("metrics.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/billable-metrics" params={{ org: org.id }}>
                {t("metrics.title")}
              </Link>,
              <Link key="metric" to="/o/$org/billable-metrics/$metricId" params={params}>
                {m.name}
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
        <MetricFields form={form} editing used={m.plansCount > 0} />
      </FormPage>
    </ServerErrors>
  );
}
