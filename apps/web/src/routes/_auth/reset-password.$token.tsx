// A new password, from the link of a reset email.
import { Code } from "@connectrpc/connect";
import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { AuthService } from "@tanvo/proto/tanvo/access/v1/auth_pb";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { useState } from "react";
import { z } from "zod";
import { useAppForm } from "~/components/form.tsx";
import { errorMessage, isCode } from "~/lib/query.ts";

export const Route = createFileRoute("/_auth/reset-password/$token")({ component: ResetPassword });

function ResetPassword() {
  const t = useT();
  const { token } = Route.useParams();
  const navigate = useNavigate();
  const reset = useMutation(AuthService.method.resetPassword, { meta: { silent: true } });
  const [error, setError] = useState<string>();
  const form = useAppForm({
    defaultValues: { password: "" },
    onSubmit: async ({ value }) => {
      try {
        await reset.mutateAsync({ token, password: value.password });
        await navigate({ to: "/" });
      } catch (err) {
        setError(isCode(err, Code.ResourceExhausted) ? t("errors.tooManyRequests") : errorMessage(err));
      }
    },
  });
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-title-1 text-fg">{t("auth.resetPassword")}</h1>
      {error && <Callout tone="danger">{error}</Callout>}
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSubmit();
        }}
      >
        <form.AppField name="password" validators={{ onBlur: z.string().min(8, t("auth.passwordTooShort")) }}>
          {(f) => <f.TextField label={t("auth.newPassword")} type="password" autoComplete="new-password" required />}
        </form.AppField>
        <form.AppForm>
          <form.SubmitButton size="lg" className="w-full">
            {t("auth.setPassword")}
          </form.SubmitButton>
        </form.AppForm>
      </form>
    </div>
  );
}
