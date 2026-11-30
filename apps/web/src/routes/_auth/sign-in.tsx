// Sign-in with a password, Google or the organization's SSO.
import { Code } from "@connectrpc/connect";
import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { z } from "zod";
import { useAppForm } from "~/components/form.tsx";
import { GoogleButton, OidcIntent, useOidc } from "~/components/oidc.tsx";
import { errorMessage, isCode } from "~/lib/query.ts";
import { announceSession } from "~/lib/session-sync.ts";

export const Route = createFileRoute("/_auth/sign-in")({
  validateSearch: z.object({ redirect: z.string().optional(), error: z.string().optional() }),
  head: () => ({ meta: [{ title: "Sign in · Tanvo" }] }),
  component: SignIn,
});

/** Where to go after signing in: a path of the console, never another site. */
export function safeRedirect(to: string | undefined): string {
  return to?.startsWith("/") && !to.startsWith("//") ? to : "/";
}

function SignIn() {
  const t = useT();
  const search = Route.useSearch();
  const navigate = useNavigate();
  const signIn = useMutation(AuthService.method.signInWithPassword, { meta: { silent: true } });
  const oidc = useOidc();
  const [error, setError] = useState<string | undefined>(search.error ? t("auth.oidcFailed") : undefined);
  const form = useAppForm({
    defaultValues: { email: "", password: "" },
    onSubmit: async ({ value }) => {
      setError(undefined);
      try {
        await signIn.mutateAsync(value);
        announceSession("signed-in");
        await navigate({ href: safeRedirect(search.redirect), replace: true });
      } catch (err) {
        setError(
          isCode(err, Code.ResourceExhausted)
            ? t("errors.tooManyRequests")
            : isCode(err, Code.Unauthenticated) || isCode(err, Code.InvalidArgument)
              ? t("auth.invalidCredentials")
              : errorMessage(err),
        );
      }
    },
  });
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title-1 text-fg">{t("auth.signInTitle")}</h1>
        <p className="text-callout text-fg-muted">
          {t("auth.noAccount")}{" "}
          <Link to="/sign-up" className="font-medium text-accent-fg hover:underline">
            {t("auth.signUp")}
          </Link>
        </p>
      </div>
      {error && <Callout tone="danger">{error}</Callout>}
      <div className="flex flex-col gap-2">
        <GoogleButton intent={OidcIntent.SIGN_IN} />
        <form.Subscribe selector={(s) => s.values.email}>
          {(email) => (
            <Button
              variant="secondary"
              size="lg"
              icon="lock"
              className="w-full"
              loading={oidc.pending}
              onClick={async () => {
                if (!email.includes("@")) {
                  form.setFieldMeta("email", (m) => ({
                    ...m,
                    isTouched: true,
                    errorMap: { onSubmit: t("auth.email") },
                  }));
                  return;
                }
                try {
                  await oidc.begin("sso", OidcIntent.SIGN_IN, { email });
                } catch (err) {
                  setError(errorMessage(err));
                }
              }}
            >
              {t("auth.continueWithSso")}
            </Button>
          )}
        </form.Subscribe>
      </div>
      <div className="flex items-center gap-3 text-caption text-fg-subtle">
        <span className="h-px flex-1 bg-divider" />
        {t("auth.or")}
        <span className="h-px flex-1 bg-divider" />
      </div>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSubmit();
        }}
      >
        <form.AppField name="email" validators={{ onBlur: z.email() }}>
          {(f) => <f.TextField label={t("auth.email")} type="email" autoComplete="email" required />}
        </form.AppField>
        <form.AppField name="password">
          {(f) => (
            <f.TextField
              label={t("auth.password")}
              type="password"
              autoComplete="current-password"
              required
              aside={
                <Link to="/forgot-password" className="text-accent-fg hover:underline">
                  {t("auth.forgotPassword")}
                </Link>
              }
            />
          )}
        </form.AppField>
        <form.AppForm>
          <form.SubmitButton size="lg" className="mt-1 w-full">
            {t("auth.signIn")}
          </form.SubmitButton>
        </form.AppForm>
      </form>
    </div>
  );
}
