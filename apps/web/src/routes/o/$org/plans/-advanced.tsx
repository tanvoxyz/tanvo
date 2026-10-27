// The advanced sections of the plan form: progressive billing, the minimum
// commitment and metadata.
import { useStore } from "@tanstack/react-form";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { withForm } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { DECIMAL, TaxesInput } from "./-kit.tsx";
import { type PlanValues, planValues } from "./-lib.ts";

// A positive amount, checked only while its section is on (guard reads the switch).
const amountCheck = (required: string, invalid: string, guard: (v: PlanValues) => boolean) => ({
  onSubmit: ({ value, fieldApi }: { value: string; fieldApi: { form: { state: { values: PlanValues } } } }) =>
    !guard(fieldApi.form.state.values)
      ? undefined
      : !value.trim()
        ? required
        : DECIMAL.test(value.trim()) && Number(value) > 0
          ? undefined
          : invalid,
});

/** Progressive billing: invoices issued when usage reaches thresholds. */
export const Thresholds = withForm({
  defaultValues: planValues(),
  render: function Render({ form }) {
    const t = useT();
    const enabled = useStore(form.store, (s) => s.values.progressiveBilling);
    const recurring = useStore(form.store, (s) => s.values.recurringThreshold.enabled);
    const count = useStore(form.store, (s) => s.values.thresholds.length);
    const currency = useStore(form.store, (s) => s.values.currency);
    const check = amountCheck(t("common.required"), t("plans.props.invalidNumber"), (v) => v.progressiveBilling);
    const recurringCheck = amountCheck(
      t("common.required"),
      t("plans.props.invalidNumber"),
      (v) => v.progressiveBilling && v.recurringThreshold.enabled,
    );
    return (
      <div className="flex flex-col gap-4">
        <form.AppField name="progressiveBilling">
          {(f) => <f.SwitchField label={t("plans.thresholds.enable")} description={t("plans.thresholds.enableHint")} />}
        </form.AppField>
        {enabled && (
          <Card className="flex flex-col gap-4">
            <form.Field name="thresholds" mode="array">
              {(list) => (
                <div className="flex flex-col gap-2">
                  {Array.from({ length: count }, (_, i) => (
                    // biome-ignore lint/suspicious/noArrayIndexKey: TanStack Form addresses array items by index.
                    <div key={i} className="flex items-start gap-2">
                      <div className="grid flex-1 gap-2 sm:grid-cols-2">
                        <form.AppField name={`thresholds[${i}].amount`} validators={check}>
                          {(f) => (
                            <f.TextField
                              label={i === 0 ? t("plans.thresholds.amount") : undefined}
                              aria-label={t("plans.thresholds.amount")}
                              mono
                              inputMode="decimal"
                              prefix={currency}
                            />
                          )}
                        </form.AppField>
                        <form.AppField name={`thresholds[${i}].name`}>
                          {(f) => (
                            <f.TextField
                              label={i === 0 ? t("plans.thresholds.name") : undefined}
                              aria-label={t("plans.thresholds.name")}
                              optional={i === 0}
                            />
                          )}
                        </form.AppField>
                      </div>
                      <Button
                        variant="ghost"
                        icon="delete"
                        aria-label={t("common.remove")}
                        onClick={() => list.removeValue(i)}
                        disabled={count === 1}
                        className={i === 0 ? "mt-6" : undefined}
                      />
                    </div>
                  ))}
                  <div>
                    <Button
                      variant="secondary"
                      size="sm"
                      icon="add"
                      onClick={() => list.pushValue({ amount: "", name: "" })}
                      disabled={count >= 20}
                    >
                      {t("plans.thresholds.add")}
                    </Button>
                  </div>
                </div>
              )}
            </form.Field>
            <div className="flex flex-col gap-3 border-t border-divider pt-4">
              <form.AppField name="recurringThreshold.enabled">
                {(f) => (
                  <f.SwitchField
                    label={t("plans.thresholds.recurring")}
                    description={t("plans.thresholds.recurringHint")}
                  />
                )}
              </form.AppField>
              {recurring && (
                <FieldRow>
                  <form.AppField name="recurringThreshold.amount" validators={recurringCheck}>
                    {(f) => (
                      <f.TextField label={t("plans.thresholds.every")} mono inputMode="decimal" prefix={currency} />
                    )}
                  </form.AppField>
                  <form.AppField name="recurringThreshold.name">
                    {(f) => <f.TextField label={t("plans.thresholds.name")} optional />}
                  </form.AppField>
                </FieldRow>
              )}
            </div>
          </Card>
        )}
      </div>
    );
  },
});

/** The minimum commitment of each period. */
export const Commitment = withForm({
  defaultValues: planValues(),
  render: function Render({ form }) {
    const t = useT();
    const enabled = useStore(form.store, (s) => s.values.commitment.enabled);
    const currency = useStore(form.store, (s) => s.values.currency);
    return (
      <div className="flex flex-col gap-4">
        <form.AppField name="commitment.enabled">
          {(f) => <f.SwitchField label={t("plans.commitment.enable")} description={t("plans.commitment.enableHint")} />}
        </form.AppField>
        {enabled && (
          <Card className="flex flex-col gap-4">
            <FieldRow>
              <form.AppField
                name="commitment.amount"
                validators={amountCheck(
                  t("common.required"),
                  t("plans.props.invalidNumber"),
                  (v) => v.commitment.enabled,
                )}
              >
                {(f) => (
                  <f.TextField
                    label={t("plans.commitment.amount")}
                    description={t("plans.commitment.amountHint")}
                    mono
                    inputMode="decimal"
                    prefix={currency}
                  />
                )}
              </form.AppField>
              <form.AppField name="commitment.invoiceDisplayName">
                {(f) => <f.TextField label={t("plans.invoiceDisplayName")} optional />}
              </form.AppField>
            </FieldRow>
            <form.Field name="commitment.taxIds">
              {(f) => (
                <Field label={t("plans.taxes")} optional>
                  <TaxesInput value={f.state.value} onChange={(v) => f.handleChange(v)} />
                </Field>
              )}
            </form.Field>
          </Card>
        )}
      </div>
    );
  },
});

/** Metadata: keys and values for the caller's own use. */
export const Metadata = withForm({
  defaultValues: planValues(),
  render: function Render({ form }) {
    const t = useT();
    const count = useStore(form.store, (s) => s.values.metadata.length);
    return (
      <form.Field name="metadata" mode="array">
        {(list) => (
          <div className="flex flex-col gap-2">
            {Array.from({ length: count }, (_, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: TanStack Form addresses array items by index.
              <div key={i} className="flex items-center gap-2">
                <form.Field name={`metadata[${i}].key`}>
                  {(f) => (
                    <Input
                      mono
                      aria-label={t("common.key")}
                      placeholder={t("common.key")}
                      value={f.state.value}
                      onChange={(e) => f.handleChange(e.target.value)}
                      maxLength={255}
                    />
                  )}
                </form.Field>
                <form.Field name={`metadata[${i}].value`}>
                  {(f) => (
                    <Input
                      aria-label={t("common.value")}
                      placeholder={t("common.value")}
                      value={f.state.value}
                      onChange={(e) => f.handleChange(e.target.value)}
                    />
                  )}
                </form.Field>
                <Button
                  variant="ghost"
                  icon="delete"
                  aria-label={t("common.remove")}
                  onClick={() => list.removeValue(i)}
                />
              </div>
            ))}
            <div>
              <Button
                variant="secondary"
                size="sm"
                icon="add"
                onClick={() => list.pushValue({ key: "", value: "", displayInInvoice: false })}
                disabled={count >= 50}
              >
                {t("plans.addMetadata")}
              </Button>
            </div>
          </div>
        )}
      </form.Field>
    );
  },
});
