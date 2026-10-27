import { createFileRoute } from "@tanstack/react-router";
import { EmailSetting } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Section } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { useOrg } from "~/lib/org.tsx";
import { Row, RowList } from "../../-layout.tsx";
import { useEntity, useUpdateEntity } from "./-entity.ts";

export const Route = createFileRoute("/o/$org/settings/billing-entities/$entityId/emails")({
  component: EntityEmails,
});

const settings = [
  { value: EmailSetting.INVOICE_FINALIZED, key: "Invoice" },
  { value: EmailSetting.CREDIT_NOTE_CREATED, key: "CreditNote" },
  { value: EmailSetting.PAYMENT_RECEIPT_CREATED, key: "Receipt" },
] as const;

function EntityEmails() {
  const t = useT();
  const org = useOrg();
  const e = useEntity();
  const update = useUpdateEntity();
  const canUpdate = org.can("billing_entities:update") && !e.archivedAt;
  const toggle = (value: EmailSetting, on: boolean) => {
    const next = on ? [...e.emailSettings, value] : e.emailSettings.filter((s) => s !== value);
    void update.run(e.id, { emailSettings: next }, ["email_settings"]);
  };
  return (
    <div className="flex w-full max-w-4xl flex-col gap-8 px-6 py-6">
      {!e.email && (
        <Callout tone="warning" title={t("settings.emailsNoSender")}>
          {t("settings.emailsNoSenderHint")}
        </Callout>
      )}
      <Section title={t("settings.emailsTitle")} description={t("settings.emailsHint")}>
        <RowList>
          {settings.map((s) => (
            <Row
              key={s.value}
              title={t(`settings.email${s.key}`)}
              subtitle={t(`settings.email${s.key}Hint`)}
              trailing={
                <Switch
                  aria-label={t(`settings.email${s.key}`)}
                  checked={e.emailSettings.includes(s.value)}
                  disabled={!canUpdate || update.pending}
                  onCheckedChange={(on) => toggle(s.value, on)}
                />
              }
            />
          ))}
        </RowList>
      </Section>
    </div>
  );
}
