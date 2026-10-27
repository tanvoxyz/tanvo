import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { SsoConnectionService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { SsoFields, ssoOf, ssoValues, useSsoForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/authentication/new")({
  component: NewSso,
});

function NewSso() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const server = useServerErrors();
  const create = useMutation(SsoConnectionService.method.createSsoConnection, { meta: { silent: true } });
  const [initial] = useState(() => ssoValues());
  const back = () => navigate({ to: "/o/$org/settings/authentication", params: { org: org.id } });
  const form = useSsoForm(initial, async (v) => {
    try {
      await create.mutateAsync({ ssoConnection: ssoOf(v) });
      await queryClient.invalidateQueries();
      toast(t("team.ssoCreated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("team.newSso")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/authentication" params={{ org: org.id }}>
                {t("team.authentication")}
              </Link>,
              t("team.newSso"),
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
        <SsoFields form={form} editing={false} />
      </FormPage>
    </ServerErrors>
  );
}
