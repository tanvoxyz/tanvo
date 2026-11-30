// An invitation to join an organization.
import { Code } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { SkeletonText } from "@tanvo/ui/skeleton";
import { useState } from "react";
import { z } from "zod";
import { useAppForm } from "~/components/form.tsx";
import { GoogleButton, OidcIntent } from "~/components/oidc.tsx";
import { errorMessage, isCode } from "~/lib/query.ts";

export const Route = createFileRoute("/_auth/invitation/$token")({ component: Invitation });

function Invitation() {
  const t = useT();
  const { token } = Route.useParams();
  const navigate = useNavigate();
  const invite = useQuery(AuthService.method.lookupInvite, { token }, { retry: false });
  // A signed-in user with the invited email joins without a password.
  const me = useQuery(AuthService.method.getCurrentUser, {}, { retry: false });
  const accept = useMutation(AuthService.method.acceptInvite, { meta: { silent: true } });
  const join = useMutation(AuthService.method.joinOrganization, { meta: { silent: true } });
  const [error, setError] = useState<string>();
  const form = useAppForm({
    defaultValues: { password: "" },
    onSubmit: async ({ value }) => {
      try {
        const res = await accept.mutateAsync({ token, password: value.password });
        await navigate({ to: "/o/$org", params: { org: res.organization?.organizationId ?? "" } });
      } catch (err) {
        setError(isCode(err, Code.ResourceExhausted) ? t("errors.tooManyRequests") : errorMessage(err));
      }
    },
  });
  const onJoin = async () => {
    setError(undefined);
    try {
      const res = await join.mutateAsync({ token });
      await navigate({ to: "/o/$org", params: { org: res.organization?.organizationId ?? "" } });
    } catch (err) {
      setError(errorMessage(err));
    }
  };
  if (invite.isPending) return <SkeletonText lines={4} />;
  if (invite.isError) return <Callout tone="danger">{t("auth.invitationInvalid")}</Callout>;
  const methods = invite.data.authenticationMethods;
  const password = methods.length === 0 || methods.includes("email_password");
  const signedIn = me.data?.user?.email.toLowerCase() === invite.data.email.toLowerCase() ? me.data.user : undefined;
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title-1 text-fg">
          {t("auth.invitationTitle", { organization: invite.data.organizationName })}
        </h1>
        <p className="text-callout text-fg-muted">{invite.data.email}</p>
      </div>
      {error && <Callout tone="danger">{error}</Callout>}
      {signedIn && (
        <div className="flex flex-col gap-3">
          <p className="text-callout text-fg-muted">{t("auth.joinSignedIn", { email: signedIn.email })}</p>
          <Button size="lg" className="w-full" onClick={onJoin} disabled={join.isPending}>
            {t("auth.joinOrganization")}
          </Button>
        </div>
      )}
      {!signedIn && methods.includes("google_oauth") && (
        <GoogleButton intent={OidcIntent.ACCEPT_INVITE} inviteToken={token} />
      )}
      {!signedIn && password && (
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            form.handleSubmit();
          }}
        >
          <form.AppField name="password" validators={{ onBlur: z.string().min(8, t("auth.passwordTooShort")) }}>
            {(f) => (
              <f.TextField
                label={t("auth.password")}
                description={t("auth.invitationPasswordHint")}
                type="password"
                autoComplete="new-password"
                required
              />
            )}
          </form.AppField>
          <form.AppForm>
            <form.SubmitButton size="lg" className="w-full">
              {t("auth.acceptInvitation")}
            </form.SubmitButton>
          </form.AppForm>
        </form>
      )}
    </div>
  );
}
