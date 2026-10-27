import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, redirect, useNavigate } from "@tanstack/react-router";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { str } from "../-lib.ts";
import { IntegrationFields, integrationValues, useIntegrationForm } from "./-form.tsx";
import { useStartOauth } from "./-oauth.ts";
import { type ProviderInfo, providerInfo, settingsOf } from "./-providers.ts";

type Search = { provider: string };

export const Route = createFileRoute("/o/$org/settings/integrations/new")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    provider: typeof s.provider === "string" ? s.provider : "",
  }),
  beforeLoad: ({ search, params }) => {
    if (!providerInfo(search.provider))
      throw redirect({ to: "/o/$org/settings/integrations", params: { org: params.org } });
  },
  component: NewIntegration,
});

function NewIntegration() {
  const { provider } = Route.useSearch();
  const p = providerInfo(provider);
  return p ? <ConnectForm key={p.name} provider={p} /> : null;
}

function ConnectForm({ provider: p }: { provider: ProviderInfo }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const server = useServerErrors();
  const create = useMutation(IntegrationService.method.createIntegration, { meta: { silent: true } });
  const oauth = useStartOauth();
  const [initial] = useState(() => integrationValues(p));
  const back = () => navigate({ to: "/o/$org/settings/integrations", params: { org: org.id } });
  const form = useIntegrationForm(initial, async (v) => {
    try {
      const r = await create.mutateAsync({
        integration: {
          code: str(v.code),
          name: str(v.name),
          syncInvoices: p.sync.includes("syncInvoices") && v.syncInvoices,
          syncCreditNotes: p.sync.includes("syncCreditNotes") && v.syncCreditNotes,
          syncPayments: p.sync.includes("syncPayments") && v.syncPayments,
          syncSubscriptions: p.sync.includes("syncSubscriptions") && v.syncSubscriptions,
          settings: settingsOf(p, v.settings),
        },
      });
      const id = r.integration!.id;
      await queryClient.invalidateQueries();
      if (p.oauth) {
        await oauth.run(org.id, id);
        return;
      }
      toast(t("integrations.connectedToast", { provider: p.label }), { type: "success" });
      await navigate({
        to: "/o/$org/settings/integrations/$integrationId",
        params: { org: org.id, integrationId: id },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const title = t("integrations.connectTitle", { provider: p.label });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={
          <span className="flex items-center gap-3">
            <Avatar name={p.label} size={32} square />
            {title}
          </span>
        }
        description={t(p.description)}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/settings/integrations" params={{ org: org.id }}>
                {t("integrations.title")}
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
              <form.SubmitButton>
                {p.oauth ? t("integrations.continueOauth") : t("integrations.connect")}
              </form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        {p.oauth && (
          <Callout tone="info" title={t("integrations.oauthTitle", { provider: p.label })}>
            {t("integrations.oauthHint", { provider: p.label })}
          </Callout>
        )}
        <IntegrationFields form={form} provider={p} editing={false} disabled={false} />
      </FormPage>
    </ServerErrors>
  );
}
