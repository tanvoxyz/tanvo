import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { FeatureService } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import {
  FeatureFields,
  featureChanges,
  featureFieldName,
  featureOf,
  featureValues,
  removedPrivileges,
  useFeatureForm,
} from "./-form.tsx";

export const Route = createFileRoute("/o/$org/features/$featureId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, FeatureService.method.getFeature, { featureId: params.featureId }),
  component: EditFeature,
});

function EditFeature() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { featureId } = Route.useParams();
  const { data } = useSuspenseQuery(FeatureService.method.getFeature, { featureId });
  const f = data.feature!;
  const initial = useMemo(() => featureValues(f), [f]);
  const server = useServerErrors(featureFieldName);
  const update = useMutation(FeatureService.method.updateFeature, { meta: { silent: true } });
  const deletePrivilege = useMutation(FeatureService.method.deleteFeaturePrivilege, { meta: { silent: true } });
  const params = { org: org.id, featureId };
  const back = () => navigate({ to: "/o/$org/features/$featureId", params });
  const form = useFeatureForm(initial, async (v) => {
    // Updates merge privileges by code; the removed ones are deleted one by one.
    const paths = featureChanges(initial, v);
    const removed = removedPrivileges(initial, v);
    try {
      if (paths.length) await update.mutateAsync({ feature: featureOf(v, f.id), updateMask: { paths } });
      for (const code of removed) await deletePrivilege.mutateAsync({ featureId: f.id, privilegeCode: code });
      if (paths.length || removed.length) {
        await queryClient.invalidateQueries();
        toast(t("features.updated"), { type: "success" });
      }
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  const values = useStore(form.store, (s) => s.values);
  const removed = removedPrivileges(initial, values);
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("features.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/features" params={{ org: org.id }}>
                {t("features.title")}
              </Link>,
              <Link key="feature" to="/o/$org/features/$featureId" params={params}>
                {f.name || f.code}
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
        <FeatureFields form={form} editing removed={removed} />
      </FormPage>
    </ServerErrors>
  );
}
