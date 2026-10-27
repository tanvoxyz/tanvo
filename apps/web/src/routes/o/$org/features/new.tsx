import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { FeatureService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FeatureFields, featureFieldName, featureOf, featureValues, useFeatureForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/features/new")({
  component: NewFeature,
});

function NewFeature() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const server = useServerErrors(featureFieldName);
  const createFeature = useMutation(FeatureService.method.createFeature, { meta: { silent: true } });
  const [initial] = useState(() => featureValues());
  const form = useFeatureForm(initial, async (v) => {
    try {
      const res = await createFeature.mutateAsync({ feature: featureOf(v) });
      toast(t("features.created"), { type: "success" });
      await navigate({
        to: "/o/$org/features/$featureId",
        params: { org: org.id, featureId: res.feature?.id ?? "" },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/features", params: { org: org.id } });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("features.new")}
        description={t("features.formDescription")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/features" params={{ org: org.id }}>
                {t("features.title")}
              </Link>,
              t("features.new"),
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
        <FeatureFields form={form} editing={false} removed={[]} />
      </FormPage>
    </ServerErrors>
  );
}
