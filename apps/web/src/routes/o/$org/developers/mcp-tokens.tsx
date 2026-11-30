import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceTokenService } from "@tanvo/proto/tanvo/access/v1/service_token_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { SecretValue } from "@tanvo/ui/copy";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Main } from "@tanvo/ui/shell";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { dateOf } from "~/lib/proto.ts";
import { durationOf } from "./-keys.ts";

export const Route = createFileRoute("/o/$org/developers/mcp-tokens")({
  component: McpTokens,
});

/** The validities offered, in seconds. */
const validities = [
  { value: "86400", label: "developers.mcpValidity1d" },
  { value: "604800", label: "developers.mcpValidity7d" },
  { value: "2592000", label: "developers.mcpValidity30d" },
] as const;

/** A token just created, shown once. */
type Created = { token: string; expiresAt?: Date; allowWrites: boolean };

/**
 * Creates MCP tokens: short-lived tokens with which an AI assistant calls
 * the API through the MCP server, as the member who created them. Tokens
 * are not stored, so there is nothing to list.
 */
function McpTokens() {
  const t = useT();
  const errors = useServerErrors();
  const create = useMutation(ServiceTokenService.method.createMcpToken, { meta: { silent: true } });
  const [access, setAccess] = useState<"read" | "write">("read");
  const [validity, setValidity] = useState<string>("86400");
  const [created, setCreated] = useState<Created | null>(null);
  const submit = async () => {
    try {
      const r = await create.mutateAsync({ allowWrites: access === "write", ttl: durationOf(Number(validity)) });
      setCreated({ token: r.token, expiresAt: dateOf(r.expiresAt), allowWrites: r.allowWrites });
    } catch (err) {
      errors.capture(err);
    }
  };
  return (
    <Main>
      <PageHeader title={t("developers.mcpTokens")} description={t("developers.mcpTokensHint")} />
      <Card className="max-w-2xl">
        <ServerErrors value={errors.value}>
          <form
            noValidate
            className="flex flex-col gap-6"
            onSubmit={(e) => {
              e.preventDefault();
              void submit();
            }}
          >
            <Field label={t("developers.mcpAccess")} name="allow_writes">
              <RadioGroup
                cards
                aria-label={t("developers.mcpAccess")}
                value={access}
                onValueChange={setAccess}
                options={[
                  { value: "read", label: t("developers.mcpReadOnly"), description: t("developers.mcpReadOnlyHint") },
                  {
                    value: "write",
                    label: t("developers.mcpReadWrite"),
                    description: t("developers.mcpReadWriteHint"),
                  },
                ]}
              />
            </Field>
            <Field label={t("developers.mcpValidity")} description={t("developers.mcpValidityHint")} name="ttl">
              <Select
                aria-label={t("developers.mcpValidity")}
                value={validity}
                onValueChange={setValidity}
                options={validities.map((v) => ({ value: v.value, label: t(v.label) }))}
              />
            </Field>
            <div>
              <Button variant="primary" type="submit" icon="add" loading={create.isPending}>
                {t("developers.newMcpToken")}
              </Button>
            </div>
          </form>
        </ServerErrors>
      </Card>
      {created && (
        <Dialog
          open
          onOpenChange={(o) => !o && setCreated(null)}
          title={t("developers.mcpTokenCreated")}
          description={created.allowWrites ? t("developers.mcpReadWrite") : t("developers.mcpReadOnly")}
          footer={<DialogClose>{t("developers.secretSaved")}</DialogClose>}
        >
          <div className="flex flex-col gap-4">
            <Callout tone="warning">{t("developers.mcpTokenOnce")}</Callout>
            <SecretValue value={created.token} />
            {created.expiresAt && (
              <p className="text-callout text-fg-muted">
                {t("developers.mcpExpires")} <DateTime value={created.expiresAt} />
              </p>
            )}
            <p className="text-callout text-fg-muted">{t("developers.mcpUsage")}</p>
          </div>
        </Dialog>
      )}
    </Main>
  );
}
