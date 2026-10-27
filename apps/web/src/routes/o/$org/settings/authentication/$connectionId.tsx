import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { SsoConnectionService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { SsoFields, ssoChanges, ssoOf, ssoValues, useSsoForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/settings/authentication/$connectionId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, SsoConnectionService.method.getSsoConnection, {
      ssoConnectionId: params.connectionId,
    }),
  component: EditSso,
});

function EditSso() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { connectionId } = Route.useParams();
  const { data } = useSuspenseQuery(SsoConnectionService.method.getSsoConnection, { ssoConnectionId: connectionId });
  const c = data.ssoConnection!;
  const server = useServerErrors();
  const update = useMutation(SsoConnectionService.method.updateSsoConnection, { meta: { silent: true } });
  const initial = useMemo(() => ssoValues(c), [c]);
  const back = () => navigate({ to: "/o/$org/settings/authentication", params: { org: org.id } });
  const form = useSsoForm(initial, async (v) => {
    const paths = ssoChanges(initial, v);
    try {
      if (paths.length) await update.mutateAsync({ ssoConnection: ssoOf(v, c.id), updateMask: { paths } });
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
        title={c.domain}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/authentication" params={{ org: org.id }}>
                {t("team.authentication")}
              </Link>,
              c.domain,
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            {org.can("authentication_methods:update") && (
              <form.AppForm>
                <form.SubmitButton>{t("common.save")}</form.SubmitButton>
              </form.AppForm>
            )}
          </>
        }
      >
        <SsoFields form={form} editing />
      </FormPage>
    </ServerErrors>
  );
}
