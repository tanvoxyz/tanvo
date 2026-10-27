// The usage charges of the plan form: one card per charge with its model,
// prices, filters and billing options.
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import type { BillableMetric } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type PricingUnit, PricingUnitService } from "@tanvo/proto/tanvo/catalog/v1/pricing_unit_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { RadioGroup, Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { useMemo, useState } from "react";
import { withForm } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { type AggregationKey, aggregationKey } from "../billable-metrics/-lib.ts";
import { DECIMAL, MultiPicker, TaxesInput } from "./-kit.tsx";
import {
  ALL_VALUES,
  type ChargeFilterValues,
  type ChargeModelKey,
  chargeInvalid,
  type Invoicing,
  modelsFor,
  newCharge,
  newFilter,
  payInAdvanceLocked,
  planValues,
  propertiesErrors,
  proratedLocked,
} from "./-lib.ts";
import { PropertiesEditor, usePropertiesMessages } from "./-properties.tsx";

/** The metrics and pricing units the charges pick from. */
export function useChargeSources() {
  const org = useOrg();
  const metrics = useQuery(BillableMetricService.method.listBillableMetrics, { pageSize: 1000 });
  const units = useQuery(
    PricingUnitService.method.listPricingUnits,
    { pageSize: 1000 },
    { enabled: org.can("pricing_units:read") },
  );
  return useMemo(
    () => ({
      metrics: metrics.data?.billableMetrics ?? [],
      metricsLoading: metrics.isPending,
      pricingUnits: units.data?.pricingUnits ?? [],
    }),
    [metrics.data, metrics.isPending, units.data],
  );
}

/** The usage charges section. */
export const UsageCharges = withForm({
  defaultValues: planValues(),
  props: { showErrors: false },
  render: function Render({ form, showErrors }) {
    const t = useT();
    const sources = useChargeSources();
    const byId = useMemo(() => new Map(sources.metrics.map((m) => [m.id, m])), [sources.metrics]);
    const [pickerKey, setPickerKey] = useState(0);
    const uids = useStore(form.store, (s) => s.values.charges.map((c) => c.uid));
    return (
      <form.Field name="charges" mode="array">
        {(list) => (
          <div className="flex flex-col gap-3">
            {uids.length === 0 && (
              <EmptyState
                compact
                icon="billableMetrics"
                title={t("plans.charges.emptyTitle")}
                description={t("plans.charges.emptyHint")}
              />
            )}
            {uids.map((uid, i) => (
              <ChargeCard
                key={uid}
                form={form}
                index={i}
                metricsById={byId}
                pricingUnits={sources.pricingUnits}
                showErrors={showErrors}
                onRemove={() => list.removeValue(i)}
              />
            ))}
            <div className="w-full sm:w-80">
              <Combobox
                key={pickerKey}
                items={sources.metrics.map((m) => ({ value: m.id, label: m.name, hint: m.code }))}
                loading={sources.metricsLoading}
                value={null}
                placeholder={t("plans.charges.add")}
                aria-label={t("plans.charges.add")}
                onValueChange={(item) => {
                  if (!item) return;
                  list.pushValue(newCharge(item.value));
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

const invoicingKeys: readonly Invoicing[] = ["each", "regroup", "none"];

/** One usage charge. */
const ChargeCard = withForm({
  defaultValues: planValues(),
  props: {
    index: 0,
    metricsById: new Map<string, BillableMetric>(),
    pricingUnits: [] as PricingUnit[],
    showErrors: false,
    onRemove: () => {},
  },
  render: function Render({ form, index: i, metricsById, pricingUnits, showErrors, onRemove }) {
    const t = useT();
    const messages = usePropertiesMessages();
    const [open, setOpen] = useState(true);
    const c = useStore(form.store, (s) => s.values.charges[i]);
    const currency = useStore(form.store, (s) => s.values.currency);
    if (!c) return null;
    const metric = metricsById.get(c.billableMetricId);
    const agg: AggregationKey | undefined = metric ? aggregationKey(metric) : undefined;
    const recurring = !!metric?.recurring;
    const unitOf = pricingUnits.find((u) => u.id === c.pricingUnitId);
    const unit = unitOf?.shortName || currency;
    const models = modelsFor(agg);
    const advanceLocked = payInAdvanceLocked(agg, c.model, c.prorated, recurring);
    const prorateLocked = proratedLocked(agg, c.model, c.payInAdvance);
    const errors = propertiesErrors(c.model, c.properties, messages);
    const filterErrors = c.filters.map((f) => propertiesErrors(c.model, f.properties, messages));
    const emptyFilter = c.filters.some((f) => Object.values(f.values).every((v) => v.length === 0));
    const invalid =
      emptyFilter || Object.keys(errors).length > 0 || filterErrors.some((e) => Object.keys(e).length > 0);
    const base = `charges[${i}]` as const;
    // Changing a setting turns off the options it rules out.
    const settle = (model: ChargeModelKey, payInAdvance: boolean, prorated: boolean) => {
      if (payInAdvance && payInAdvanceLocked(agg, model, prorated, recurring))
        form.setFieldValue(`${base}.payInAdvance`, false);
      if (prorated && proratedLocked(agg, model, payInAdvance)) form.setFieldValue(`${base}.prorated`, false);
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
                {c.invoiceDisplayName || metric?.name || c.billableMetricId}
              </span>
              <span className="truncate font-mono text-caption text-fg-muted">{metric?.code}</span>
            </span>
          </button>
          <Badge>{t(`plans.model.${c.model}`)}</Badge>
          {c.payInAdvance && <Badge tone="info">{t("plans.charges.inAdvance")}</Badge>}
          <Button variant="ghost" size="sm" icon="delete" aria-label={t("common.remove")} onClick={onRemove} />
        </div>
        {open && (
          <div className="flex flex-col gap-5 border-t border-divider px-4 py-4">
            <form.AppField
              name={`${base}.model`}
              listeners={{ onChange: ({ value }) => settle(value, c.payInAdvance, c.prorated) }}
            >
              {(f) => (
                <f.SelectField
                  label={t("plans.charges.model")}
                  options={models.map((k) => ({
                    value: k,
                    label: t(`plans.model.${k}`),
                    hint: t(`plans.model.${k}Hint`),
                  }))}
                />
              )}
            </form.AppField>
            <form.Field
              name={`${base}.properties`}
              validators={{
                onSubmit: ({ fieldApi }) =>
                  chargeInvalid(fieldApi.form.getFieldValue("charges")[i], messages) ? messages.invalid : undefined,
              }}
            >
              {(f) => (
                <div className="flex flex-col gap-2">
                  {c.filters.length > 0 && (
                    <h4 className="text-callout font-medium text-fg">{t("plans.charges.defaultPrice")}</h4>
                  )}
                  <PropertiesEditor
                    model={c.model}
                    value={f.state.value}
                    onChange={(v) => f.handleChange(v)}
                    unit={unit}
                    errors={errors}
                    show={showErrors}
                    grouping
                  />
                </div>
              )}
            </form.Field>

            {metric && metric.filters.length > 0 && (
              <form.Field name={`${base}.filters`} mode="array">
                {(list) => (
                  <div className="flex flex-col gap-3">
                    <div className="flex flex-col gap-0.5">
                      <h4 className="text-callout font-medium text-fg">{t("plans.charges.filters")}</h4>
                      <p className="text-caption text-fg-muted">{t("plans.charges.filtersHint")}</p>
                    </div>
                    {c.filters.map((flt, j) => (
                      <FilterCard
                        // biome-ignore lint/suspicious/noArrayIndexKey: TanStack Form addresses array items by index.
                        key={j}
                        filter={flt}
                        metric={metric}
                        model={c.model}
                        unit={unit}
                        errors={filterErrors[j] ?? {}}
                        showErrors={showErrors}
                        onChange={(v) => form.setFieldValue(`${base}.filters[${j}]`, v)}
                        onRemove={() => list.removeValue(j)}
                      />
                    ))}
                    <div>
                      <Button
                        variant="secondary"
                        size="sm"
                        icon="add"
                        onClick={() => list.pushValue(newFilter())}
                        disabled={c.filters.length >= 100}
                      >
                        {t("plans.charges.addFilter")}
                      </Button>
                    </div>
                  </div>
                )}
              </form.Field>
            )}

            <div className="flex flex-col gap-4 border-t border-divider pt-4">
              <form.Field
                name={`${base}.payInAdvance`}
                listeners={{ onChange: ({ value }) => settle(c.model, value, c.prorated) }}
              >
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
                          description: t("plans.charges.inArrearsHint"),
                        },
                        {
                          value: "advance",
                          label: t("plans.charges.inAdvance"),
                          description: advanceLocked
                            ? t("plans.charges.inAdvanceLocked")
                            : t("plans.charges.inAdvanceHint"),
                          disabled: advanceLocked,
                        },
                      ]}
                    />
                  </Field>
                )}
              </form.Field>
              {c.payInAdvance && (
                <form.AppField name={`${base}.invoicing`}>
                  {(f) => (
                    <f.RadioField
                      label={t("plans.charges.invoicing")}
                      options={invoicingKeys.map((k) => ({
                        value: k,
                        label: t(`plans.charges.invoicing.${k}`),
                        description: t(`plans.charges.invoicing.${k}Hint`),
                      }))}
                    />
                  )}
                </form.AppField>
              )}
              {recurring && (
                <form.Field
                  name={`${base}.prorated`}
                  listeners={{ onChange: ({ value }) => settle(c.model, c.payInAdvance, value) }}
                >
                  {(f) => (
                    <Switch
                      label={t("plans.charges.prorated")}
                      description={prorateLocked ? t("plans.charges.proratedLocked") : t("plans.charges.proratedHint")}
                      checked={f.state.value}
                      onCheckedChange={(v) => f.handleChange(v)}
                      disabled={prorateLocked}
                    />
                  )}
                </form.Field>
              )}
              <FieldRow>
                {!c.payInAdvance && (
                  <form.AppField
                    name={`${base}.minAmount`}
                    validators={{
                      onBlur: ({ value }) =>
                        value.trim() && !DECIMAL.test(value.trim()) ? messages.invalid : undefined,
                    }}
                  >
                    {(f) => (
                      <f.TextField
                        label={t("plans.charges.minAmount")}
                        description={t("plans.charges.minAmountHint")}
                        optional
                        mono
                        inputMode="decimal"
                        prefix={currency}
                      />
                    )}
                  </form.AppField>
                )}
                <form.AppField name={`${base}.invoiceDisplayName`}>
                  {(f) => <f.TextField label={t("plans.invoiceDisplayName")} optional placeholder={metric?.name} />}
                </form.AppField>
              </FieldRow>
              <FieldRow>
                <form.AppField name={`${base}.code`}>
                  {(f) => (
                    <f.TextField
                      label={t("plans.charges.code")}
                      description={t("plans.charges.codeHint")}
                      optional
                      mono
                      placeholder={metric?.code}
                    />
                  )}
                </form.AppField>
                <form.Field name={`${base}.taxIds`}>
                  {(f) => (
                    <Field label={t("plans.taxes")} description={t("plans.charges.taxesHint")} optional>
                      <TaxesInput value={f.state.value} onChange={(v) => f.handleChange(v)} />
                    </Field>
                  )}
                </form.Field>
              </FieldRow>
              {pricingUnits.length > 0 && (
                <FieldRow>
                  <form.Field name={`${base}.pricingUnitId`}>
                    {(f) => (
                      <Field label={t("plans.charges.pricingUnit")} description={t("plans.charges.pricingUnitHint")}>
                        <Select
                          options={[
                            { value: "none", label: currency || t("plans.charges.planCurrency") },
                            ...pricingUnits.map((u) => ({ value: u.id, label: `${u.name} (${u.shortName})` })),
                          ]}
                          value={f.state.value || "none"}
                          onValueChange={(v) => f.handleChange(v === "none" ? "" : v)}
                        />
                      </Field>
                    )}
                  </form.Field>
                  {c.pricingUnitId && (
                    <form.AppField
                      name={`${base}.conversionRate`}
                      validators={{
                        onSubmit: ({ value, fieldApi }) =>
                          !fieldApi.form.getFieldValue("charges")[i]?.pricingUnitId
                            ? undefined
                            : !value.trim()
                              ? t("common.required")
                              : DECIMAL.test(value.trim())
                                ? undefined
                                : messages.invalid,
                      }}
                    >
                      {(f) => (
                        <f.TextField
                          label={t("plans.charges.conversionRate")}
                          description={t("plans.charges.conversionRateHint", {
                            unit: unitOf?.shortName ?? "",
                            currency,
                          })}
                          mono
                          inputMode="decimal"
                          suffix={currency}
                        />
                      )}
                    </form.AppField>
                  )}
                </FieldRow>
              )}
              <form.AppField name={`${base}.acceptsTargetWallet`}>
                {(f) => (
                  <f.SwitchField
                    label={t("plans.charges.targetWallet")}
                    description={t("plans.charges.targetWalletHint")}
                  />
                )}
              </form.AppField>
            </div>
          </div>
        )}
      </Card>
    );
  },
});

/** One filter of a charge: the matched values and their prices. */
function FilterCard({
  filter,
  metric,
  model,
  unit,
  errors,
  showErrors,
  onChange,
  onRemove,
}: {
  filter: ChargeFilterValues;
  metric: BillableMetric;
  model: ChargeModelKey;
  unit: string;
  errors: Record<string, string>;
  showErrors: boolean;
  onChange: (v: ChargeFilterValues) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const empty = Object.values(filter.values).every((v) => v.length === 0);
  return (
    <div className="flex flex-col gap-4 rounded-lg border border-border bg-fill/40 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="grid flex-1 gap-3 sm:grid-cols-2">
          {metric.filters.map((mf) => (
            <Field key={mf.key} label={<span className="font-mono">{mf.key}</span>}>
              <MultiPicker
                aria-label={mf.key}
                items={[
                  { value: ALL_VALUES, label: t("plans.charges.anyValue") },
                  ...mf.values.map((v) => ({ value: v, label: v })),
                ]}
                value={filter.values[mf.key] ?? []}
                onChange={(v) => {
                  // Every value excludes the others.
                  const next = v.includes(ALL_VALUES) ? [ALL_VALUES] : v;
                  onChange({ ...filter, values: { ...filter.values, [mf.key]: next } });
                }}
                placeholder={t("plans.charges.pickValues")}
              />
            </Field>
          ))}
        </div>
        <Button variant="ghost" size="sm" icon="delete" aria-label={t("common.remove")} onClick={onRemove} />
      </div>
      {showErrors && empty && <Callout tone="danger">{t("plans.charges.filterEmpty")}</Callout>}
      <Field label={t("plans.invoiceDisplayName")} optional>
        <Input
          value={filter.invoiceDisplayName}
          onChange={(e) => onChange({ ...filter, invoiceDisplayName: e.target.value })}
        />
      </Field>
      <PropertiesEditor
        model={model}
        value={filter.properties}
        onChange={(properties) => onChange({ ...filter, properties })}
        unit={unit}
        errors={errors}
        show={showErrors}
      />
    </div>
  );
}
