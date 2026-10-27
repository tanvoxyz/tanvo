import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { LogoPicker } from "../-fields.tsx";
import { fileBytes } from "../-lib.ts";
import { EntityFields, entityChanges, entityOf, entityValues, useEntityForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, BillingEntityService.method.getBillingEntity, {
      billingEntityId: params.entityId,
    }),
  component: EditBillingEntity,
});

function EditBillingEntity() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { entityId } = Route.useParams();
  const { data } = useSuspenseQuery(BillingEntityService.method.getBillingEntity, { billingEntityId: entityId });
  const e = data.billingEntity!;
  const initial = useMemo(() => entityValues(e), [e]);
  const [logo, setLogo] = useState<File | null>(null);
  const server = useServerErrors();
  const update = useMutation(BillingEntityService.method.updateBillingEntity, { meta: { silent: true } });
  const params = { org: org.id, entityId };
  const back = () => navigate({ to: "/o/$org/settings/billing-entities/$entityId", params });
  const form = useEntityForm(initial, async (v) => {
    const paths = entityChanges(initial, v);
    if (logo) paths.push("logo");
    if (paths.length === 0) return void back();
    try {
      const entity = entityOf(v, e.id);
      if (logo) entity.logo = await fileBytes(logo);
      await update.mutateAsync({ billingEntity: entity, updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("common.saved"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("settings.editEntity")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/billing-entities" params={{ org: org.id }}>
                {t("settings.billingEntities")}
              </Link>,
              <Link key="entity" to="/o/$org/settings/billing-entities/$entityId" params={params}>
                {e.name || e.code}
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
        <EntityFields
          form={form}
          editing
          logo={<LogoPicker name={e.name} src={e.logoUrl} file={logo} onChange={setLogo} svg />}
        />
      </FormPage>
    </ServerErrors>
  );
}
