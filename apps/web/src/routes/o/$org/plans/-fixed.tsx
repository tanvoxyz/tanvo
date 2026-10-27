// The fixed charges of the plan form: add-ons billed per unit each period.
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { type AddOn, AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { RadioGroup, Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { useMemo, useState } from "react";
import { withForm } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { DECIMAL, TaxesInput } from "./-kit.tsx";
import {
  type FixedModelKey,
  fixedInvalid,
  fixedModelKeys,
  fixedPayInAdvanceLocked,
  newFixedCharge,
  planValues,
  propertiesErrors,
} from "./-lib.ts";
import { PropertiesEditor, usePropertiesMessages } from "./-properties.tsx";

/** The fixed charges section; editing shows the option to apply unit changes now. */
export const FixedCharges = withForm({
  defaultValues: planValues(),
  props: { showErrors: false, editing: false },
  render: function Render({ form, showErrors, editing }) {
    const t = useT();
    const addOns = useQuery(AddOnService.method.listAddOns, { pageSize: 1000 });
    const byId = useMemo(() => new Map((addOns.data?.addOns ?? []).map((a) => [a.id, a])), [addOns.data]);
    const [pickerKey, setPickerKey] = useState(0);
    const uids = useStore(form.store, (s) => s.values.fixedCharges.map((c) => c.uid));
    return (
      <form.Field name="fixedCharges" mode="array">
        {(list) => (
          <div className="flex flex-col gap-3">
            {uids.length === 0 && (
              <EmptyState
                compact
                icon="addOns"
                title={t("plans.fixed.emptyTitle")}
                description={t("plans.fixed.emptyHint")}
              />
            )}
            {uids.map((uid, i) => (
              <FixedChargeCard
                key={uid}
                form={form}
                index={i}
                addOnsById={byId}
                showErrors={showErrors}
                editing={editing}
                onRemove={() => list.removeValue(i)}
              />
            ))}
            <div className="w-full sm:w-80">
              <Combobox
                key={pickerKey}
                items={(addOns.data?.addOns ?? []).map((a) => ({ value: a.id, label: a.name, hint: a.code }))}
                loading={addOns.isPending}
                value={null}
                placeholder={t("plans.fixed.add")}
                aria-label={t("plans.fixed.add")}
                onValueChange={(item) => {
                  if (!item) return;
                  list.pushValue(newFixedCharge(item.value, byId.get(item.value)?.amount?.amount ?? ""));
                  setPickerKey((k) => k + 1);
                }}
              />
            </div>
          </div>
        )}
      </form.Field>
    );
  },
});

const FixedChargeCard = withForm({
  defaultValues: planValues(),
  props: {
    index: 0,
    addOnsById: new Map<string, AddOn>(),
    showErrors: false,
    editing: false,
    onRemove: () => {},
  },
  render: function Render({ form, index: i, addOnsById, showErrors, editing, onRemove }) {
    const t = useT();
    const messages = usePropertiesMessages();
    const [open, setOpen] = useState(true);
    const c = useStore(form.store, (s) => s.values.fixedCharges[i]);
    const currency = useStore(form.store, (s) => s.values.currency);
    if (!c) return null;
    const addOn = addOnsById.get(c.addOnId);
    const errors = propertiesErrors(c.model, c.properties, messages);
    const invalid = Object.keys(errors).length > 0;
    const advanceLocked = fixedPayInAdvanceLocked(c.model, c.prorated);
    const base = `fixedCharges[${i}]` as const;
    const settle = (model: FixedModelKey, prorated: boolean) => {
      if (c.payInAdvance && fixedPayInAdvanceLocked(model, prorated)) form.setFieldValue(`${base}.payInAdvance`, false);
    };
    return (
      <Card padded={false} className={showErrors && invalid ? "border-danger" : undefined}>
        <div className="flex items-center gap-3 px-4 py-3">
          <button
            type="button"
            className="flex min-w-0 flex-1 items-center gap-3 text-left"
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
          >
            <Icon name={open ? "chevronDown" : "chevronRight"} className="text-fg-subtle" />
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-body font-medium text-fg">
                {c.invoiceDisplayName || addOn?.name || c.addOnId}
              </span>
              <span className="truncate font-mono text-caption text-fg-muted">{addOn?.code}</span>
            </span>
          </button>
          <Badge>{t(`plans.model.${c.model}`)}</Badge>
          <Button variant="ghost" size="sm" icon="delete" aria-label={t("common.remove")} onClick={onRemove} />
        </div>
        {open && (
          <div className="flex flex-col gap-5 border-t border-divider px-4 py-4">
            <FieldRow>
              <form.AppField name={`${base}.model`} listeners={{ onChange: ({ value }) => settle(value, c.prorated) }}>
                {(f) => (
                  <f.SelectField
                    label={t("plans.charges.model")}
                    options={fixedModelKeys.map((k) => ({
                      value: k,
                      label: t(`plans.model.${k}`),
                      hint: t(`plans.model.${k}Hint`),
                    }))}
                  />
                )}
              </form.AppField>
              <form.AppField
                name={`${base}.units`}
                validators={{
                  onBlur: ({ value }) =>
                    !value.trim() ? t("common.required") : DECIMAL.test(value.trim()) ? undefined : messages.invalid,
                }}
              >
                {(f) => (
                  <f.TextField
                    label={t("plans.fixed.units")}
                    description={t("plans.fixed.unitsHint")}
                    mono
                    inputMode="decimal"
                  />
                )}
              </form.AppField>
            </FieldRow>
            <form.Field
              name={`${base}.properties`}
              validators={{
                onSubmit: ({ fieldApi }) =>
                  fixedInvalid(fieldApi.form.getFieldValue("fixedCharges")[i], messages) ? messages.invalid : undefined,
              }}
            >
              {(f) => (
                <PropertiesEditor
                  model={c.model}
                  value={f.state.value}
                  onChange={(v) => f.handleChange(v)}
                  unit={currency}
                  errors={errors}
                  show={showErrors}
                />
              )}
            </form.Field>
            <div className="flex flex-col gap-4 border-t border-divider pt-4">
              <form.Field name={`${base}.payInAdvance`}>
                {(f) => (
                  <Field label={t("plans.charges.timing")}>
                    <RadioGroup
                      cards
                      aria-label={t("plans.charges.timing")}
                      value={f.state.value ? "advance" : "arrears"}
                      onValueChange={(v) => f.handleChange(v === "advance")}
                      options={[
                        {
                          value: "arrears",
                          label: t("plans.charges.inArrears"),
                          description: t("plans.fixed.inArrearsHint"),
                        },
                        {
                          value: "advance",
                          label: t("plans.charges.inAdvance"),
                          description: advanceLocked
                            ? t("plans.charges.inAdvanceLocked")
                            : t("plans.fixed.inAdvanceHint"),
                          disabled: advanceLocked,
                        },
                      ]}
                    />
                  </Field>
                )}
              </form.Field>
              <form.Field name={`${base}.prorated`} listeners={{ onChange: ({ value }) => settle(c.model, value) }}>
                {(f) => (
                  <Switch
                    label={t("plans.charges.prorated")}
                    description={t("plans.fixed.proratedHint")}
                    checked={f.state.value}
                    onCheckedChange={(v) => f.handleChange(v)}
                  />
                )}
              </form.Field>
              {editing && c.id && (
                <form.AppField name={`${base}.applyUnitsImmediately`}>
                  {(f) => (
                    <f.SwitchField label={t("plans.fixed.applyNow")} description={t("plans.fixed.applyNowHint")} />
                  )}
                </form.AppField>
              )}
              <FieldRow>
                <form.AppField name={`${base}.invoiceDisplayName`}>
                  {(f) => <f.TextField label={t("plans.invoiceDisplayName")} optional placeholder={addOn?.name} />}
                </form.AppField>
                <form.AppField name={`${base}.code`}>
                  {(f) => (
                    <f.TextField
                      label={t("plans.charges.code")}
                      description={t("plans.fixed.codeHint")}
                      optional
                      mono
                      placeholder={addOn?.code}
                    />
                  )}
                </form.AppField>
              </FieldRow>
              <form.Field name={`${base}.taxIds`}>
                {(f) => (
                  <Field label={t("plans.taxes")} description={t("plans.charges.taxesHint")} optional>
                    <TaxesInput value={f.state.value} onChange={(v) => f.handleChange(v)} />
                  </Field>
                )}
              </form.Field>
            </div>
          </div>
        )}
      </Card>
    );
  },
});
