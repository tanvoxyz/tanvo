import { useMutation } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { IntegrationService } from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue, SecretValue } from "@tanvo/ui/copy";
import { useT } from "@tanvo/ui/i18n";
import { DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { LeaveGuard } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { TabForm } from "../../-layout.tsx";
import { str } from "../../-lib.ts";
import { IntegrationFields, integrationChanges, integrationValues, useIntegrationForm } from "../-form.tsx";
import { infoOf, outputValue, settingsOf } from "../-providers.ts";
import { useIntegration } from "./-integration.ts";

export const Route = createFileRoute("/o/$org/settings/integrations/$integrationId/")({
  component: IntegrationSettings,
});

function IntegrationSettings() {
  const i = useIntegration();
  const p = infoOf(i);
  // A new form when the integration changes, so its values start from it.
  return p ? <SettingsForm key={`${i.id}:${i.updatedAt?.seconds ?? 0}`} /> : null;
}

function SettingsForm() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const i = useIntegration();
  const p = infoOf(i)!;
  const canUpdate = org.can("organization:integrations:update");
  const initial = useMemo(() => integrationValues(p, i), [p, i]);
  const errors = useServerErrors();
  const update = useMutation(IntegrationService.method.updateIntegration, { meta: { silent: true } });
  const form = useIntegrationForm(initial, async (v) => {
    const paths = integrationChanges(p, initial, v);
    if (paths.length === 0) return;
    try {
      await update.mutateAsync({
        integration: {
          id: i.id,
          code: str(v.code),
          name: str(v.name),
          syncInvoices: v.syncInvoices,
          syncCreditNotes: v.syncCreditNotes,
          syncPayments: v.syncPayments,
          syncSubscriptions: v.syncSubscriptions,
          settings: settingsOf(p, v.settings),
        },
        updateMask: { paths },
      });
      form.reset(v);
      await queryClient.invalidateQueries();
      toast(t("common.saved"), { type: "success" });
    } catch (err) {
      errors.capture(err);
    }
  });
  const dirty = useStore(form.store, (s) => s.isDirty);
  const outputs = p.outputs.map((o) => ({ ...o, value: outputValue(i, o.key) }));
  return (
    <ServerErrors value={errors.value}>
      <TabForm
        onSubmit={() => form.handleSubmit()}
        disabled={!canUpdate}
        actions={
          canUpdate && (
            <form.AppForm>
              <form.SubmitButton disabled={!dirty} disabledReason={t("common.noChanges")}>
                {t("common.save")}
              </form.SubmitButton>
            </form.AppForm>
          )
        }
      >
        <IntegrationFields form={form} provider={p} editing disabled={!canUpdate} />
        <Section title={t("settings.sectionAbout")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("common.id"), value: <CopyValue value={i.id} /> },
                { label: t("integrations.provider"), value: p.label },
                ...outputs.map((o) => ({
                  label: t(o.label),
                  value: o.value ? (
                    o.secret ? (
                      <SecretValue value={o.value} />
                    ) : (
                      <CopyValue value={o.value} />
                    )
                  ) : (
                    <span className="text-fg-subtle">{t("integrations.notYet")}</span>
                  ),
                })),
              ]}
            />
          </Card>
        </Section>
        <LeaveGuard dirty={dirty} />
      </TabForm>
    </ServerErrors>
  );
}
