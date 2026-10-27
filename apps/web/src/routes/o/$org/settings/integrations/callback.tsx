import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Main } from "@tanvo/ui/shell";
import { Spinner } from "@tanvo/ui/spinner";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useRef, useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { takeOauth } from "./-oauth.ts";

type Search = { code?: string; state?: string; error?: string };

const param = (v: unknown) => (typeof v === "string" && v ? v : undefined);

export const Route = createFileRoute("/o/$org/settings/integrations/callback")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    code: param(s.code),
    state: param(s.state),
    error: param(s.error_description) ?? param(s.error),
  }),
  component: OauthCallback,
});

function OauthCallback() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const search = Route.useSearch();
  const complete = useMutation(IntegrationService.method.completeIntegrationOauth, { meta: { silent: true } });
  const { mutateAsync } = complete;
  const [failure, setFailure] = useState<string>();
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const id = search.state ? takeOauth(search.state) : undefined;
    if (search.error) return setFailure(search.error);
    if (!id || !search.code || !search.state) return setFailure(t("integrations.oauthLost"));
    mutateAsync({ integrationId: id, code: search.code, state: search.state })
      .then(async () => {
        await queryClient.invalidateQueries();
        toast(t("integrations.oauthDone"), { type: "success" });
        await navigate({
          to: "/o/$org/settings/integrations/$integrationId",
          params: { org: org.id, integrationId: id },
          replace: true,
        });
      })
      .catch((err: unknown) => setFailure(err instanceof Error ? err.message : t("common.unknownError")));
  }, [search, mutateAsync, queryClient, navigate, org.id, t]);
  return (
    <Main>
      {failure ? (
        <EmptyState
          icon="error"
          title={t("integrations.oauthFailed")}
          description={failure}
          actions={
            <ButtonLink to="/o/$org/settings/integrations" params={{ org: org.id }}>
              {t("integrations.backToIntegrations")}
            </ButtonLink>
          }
        />
      ) : (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 py-24 text-callout text-fg-muted">
          <Spinner />
          {t("integrations.oauthCompleting")}
        </div>
      )}
    </Main>
  );
}
