// The request of a password reset link.
import { Code } from "@connectrpc/connect";
import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { z } from "zod";
import { useAppForm } from "~/components/form.tsx";
import { errorMessage, isCode } from "~/lib/query.ts";

export const Route = createFileRoute("/_auth/forgot-password")({ component: ForgotPassword });

function ForgotPassword() {
  const t = useT();
  const request = useMutation(AuthService.method.requestPasswordReset, { meta: { silent: true } });
  const [error, setError] = useState<string>();
  const form = useAppForm({
    defaultValues: { email: "" },
    onSubmit: async ({ value }) => {
      setError(undefined);
      try {
        await request.mutateAsync(value);
      } catch (err) {
        setError(isCode(err, Code.ResourceExhausted) ? t("errors.tooManyRequests") : errorMessage(err));
      }
    },
  });
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-title-1 text-fg">{t("auth.resetPassword")}</h1>
        <p className="text-callout text-fg-muted">{t("auth.resetPasswordHint")}</p>
      </div>
      {error && <Callout tone="danger">{error}</Callout>}
      {request.isSuccess ? (
        <Callout tone="success">{t("auth.resetLinkSent")}</Callout>
      ) : (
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
          <form.AppForm>
            <form.SubmitButton size="lg" className="w-full">
              {t("auth.sendResetLink")}
            </form.SubmitButton>
          </form.AppForm>
        </form>
      )}
      <Link to="/sign-in" className="text-callout font-medium text-accent-fg hover:underline">
        {t("common.back")}
      </Link>
    </div>
  );
}
