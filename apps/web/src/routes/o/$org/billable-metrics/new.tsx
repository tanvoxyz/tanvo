import { useMutation, useQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { MetricFields, metricFieldName, metricOf, metricValues, useMetricForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/billable-metrics/new")({
  validateSearch: (s: Record<string, unknown>): { from?: string } =>
    typeof s.from === "string" && s.from ? { from: s.from } : {},
  loaderDeps: ({ search }) => ({ from: search.from }),
  loader: ({ context, params, deps }) =>
    deps.from
      ? ensure(context.queryClient, params.org, BillableMetricService.method.getBillableMetric, {
          billableMetricId: deps.from,
        })
      : undefined,
  component: NewMetric,
});

function NewMetric() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { from } = Route.useSearch();
  const source = useQuery(
    BillableMetricService.method.getBillableMetric,
    { billableMetricId: from ?? "" },
    { enabled: !!from },
  ).data?.billableMetric;
  const server = useServerErrors(metricFieldName);
  const createMetric = useMutation(BillableMetricService.method.createBillableMetric, { meta: { silent: true } });
  const [initial] = useState(() => metricValues(source, true));
  const form = useMetricForm(initial, async (values) => {
    try {
      const res = await createMetric.mutateAsync({ billableMetric: metricOf(values) });
      toast(t("metrics.created"), { type: "success" });
      await navigate({
        to: "/o/$org/billable-metrics/$metricId",
        params: { org: org.id, metricId: res.billableMetric?.id ?? "" },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/billable-metrics", params: { org: org.id } });
  const title = source ? t("metrics.duplicate") : t("metrics.new");
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={title}
        description={t("metrics.formDescription")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/billable-metrics" params={{ org: org.id }}>
                {t("metrics.title")}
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
        <MetricFields form={form} editing={false} used={false} />
      </FormPage>
    </ServerErrors>
  );
}
