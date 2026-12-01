// Sign-up: a user and their first organization; in Tanvo Cloud, the user
// alone, who then creates an organization in the region they choose.
import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { useT } from "@tanvo/ui/i18n";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { GoogleButton, OidcIntent } from "~/components/oidc.tsx";
import { fetchCapabilities } from "~/lib/cloud.tsx";

export const Route = createFileRoute("/_auth/sign-up")({
  head: () => ({ meta: [{ title: "Sign up · Tanvo" }] }),
  loader: ({ context }) => fetchCapabilities(context.queryClient),
  component: SignUp,
});

function SignUp() {
  const t = useT();
  const navigate = useNavigate();
  const { cloud } = Route.useLoaderData();
  const signUp = useMutation(AuthService.method.signUp, { meta: { silent: true } });
  const server = useServerErrors((path) => path);
  const form = useAppForm({
    defaultValues: { organizationName: "", email: "", password: "" },
    onSubmit: async ({ value }) => {
      try {
        const res = await signUp.mutateAsync(value);
        const org = res.organization?.organizationId;
        await navigate(org ? { to: "/o/$org", params: { org } } : { to: "/" });
      } catch (err) {
        server.capture(err);
      }
    },
  });
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title-1 text-fg">{t("auth.signUpTitle")}</h1>
        <p className="text-callout text-fg-muted">
          {t("auth.haveAccount")}{" "}
          <Link to="/sign-in" className="font-medium text-accent-fg hover:underline">
            {t("auth.signIn")}
          </Link>
        </p>
      </div>
      <GoogleButton intent={OidcIntent.SIGN_UP} />
      <div className="flex items-center gap-3 text-caption text-fg-subtle">
        <span className="h-px flex-1 bg-divider" />
        {t("auth.or")}
        <span className="h-px flex-1 bg-divider" />
      </div>
      <ServerErrors value={server.value}>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            form.handleSubmit();
          }}
        >
          {!cloud && (
            <form.AppField
              name="organizationName"
              validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}
            >
              {(f) => <f.TextField label={t("auth.organizationName")} autoComplete="organization" required />}
            </form.AppField>
          )}
          <form.AppField name="email" validators={{ onBlur: z.email() }}>
            {(f) => <f.TextField label={t("auth.email")} type="email" autoComplete="email" required />}
          </form.AppField>
          <form.AppField name="password" validators={{ onBlur: z.string().min(8, t("auth.passwordTooShort")) }}>
            {(f) => (
              <f.TextField
                label={t("auth.password")}
                type="password"
                autoComplete="new-password"
                required
                description={t("auth.passwordTooShort")}
              />
            )}
          </form.AppField>
          <form.AppForm>
            <form.SubmitButton size="lg" className="mt-1 w-full">
              {t("auth.signUp")}
            </form.SubmitButton>
          </form.AppForm>
        </form>
      </ServerErrors>
    </div>
  );
}
