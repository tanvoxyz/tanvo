import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { LogoPicker } from "../-fields.tsx";
import { fileBytes } from "../-lib.ts";
import { EntityFields, entityOf, entityValues, useEntityForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/billing-entities/new")({
  component: NewBillingEntity,
});

function NewBillingEntity() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const server = useServerErrors();
  const createEntity = useMutation(BillingEntityService.method.createBillingEntity, { meta: { silent: true } });
  const [initial] = useState(entityValues);
  const [logo, setLogo] = useState<File | null>(null);
  const form = useEntityForm(initial, async (v) => {
    try {
      const entity = entityOf(v);
      if (logo) entity.logo = await fileBytes(logo);
      const res = await createEntity.mutateAsync({ billingEntity: entity });
      await queryClient.invalidateQueries();
      toast(t("settings.entityCreated"), { type: "success" });
      await navigate({
        to: "/o/$org/settings/billing-entities/$entityId",
        params: { org: org.id, entityId: res.billingEntity?.id ?? "" },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/settings/billing-entities", params: { org: org.id } });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("settings.newEntity")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/billing-entities" params={{ org: org.id }}>
                {t("settings.billingEntities")}
              </Link>,
              t("settings.newEntity"),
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
        <EntityFields
          form={form}
          editing={false}
          logo={<LogoPicker name={initial.name} file={logo} onChange={setLogo} svg />}
        />
      </FormPage>
    </ServerErrors>
  );
}
