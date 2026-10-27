// The billable metric form, shared by the creation, duplication and edit pages.
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import {
  AggregationType,
  type BillableMetric,
  BillableMetricSchema,
  BillableMetricService,
  RoundingFunction,
  WeightedInterval,
} from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input, Textarea } from "@tanvo/ui/input";
import { useState } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { enumKey } from "~/lib/proto.ts";
import { errorMessage } from "~/lib/query.ts";
import { changedPaths, codeOf, str, ValuesInput } from "../plans/-kit.tsx";
import { type AggregationKey, aggregationKeys, type RoundingKey, roundingKeys } from "./-lib.ts";

/** The values of the metric form. */
export type MetricValues = {
  name: string;
  code: string;
  description: string;
  kind: "metered" | "recurring";
  aggregationType: AggregationKey | "";
  fieldName: string;
  useExpression: boolean;
  expression: string;
  roundingFunction: RoundingKey | "none";
  roundingPrecision: string;
  filters: { key: string; values: string[] }[];
};

const aggregationOf: Record<AggregationKey, AggregationType> = {
  count: AggregationType.COUNT,
  sum: AggregationType.SUM,
  max: AggregationType.MAX,
  uniqueCount: AggregationType.UNIQUE_COUNT,
  weightedSum: AggregationType.WEIGHTED_SUM,
  latest: AggregationType.LATEST,
};

const roundingOf: Record<RoundingKey, RoundingFunction> = {
  round: RoundingFunction.ROUND,
  floor: RoundingFunction.FLOOR,
  ceil: RoundingFunction.CEIL,
};

/** The aggregations a recurring metric may use. */
export const recurringAggregations: readonly AggregationKey[] = ["sum", "uniqueCount", "weightedSum"];

/** The form values of a metric, or of a new one; copy makes a duplicate's. */
export function metricValues(m?: BillableMetric, copy = false): MetricValues {
  const agg = m ? (enumKey(AggregationType, m.aggregationType) as AggregationKey) : "";
  return {
    name: m?.name ?? "",
    code: m ? (copy ? `${m.code}_copy` : m.code) : "",
    description: m?.description ?? "",
    kind: m?.recurring ? "recurring" : "metered",
    aggregationType: agg === ("unspecified" as string) ? "" : agg,
    fieldName: m?.fieldName ?? "",
    useExpression: !!m?.expression,
    expression: m?.expression ?? "",
    roundingFunction: m?.roundingFunction ? (enumKey(RoundingFunction, m.roundingFunction) as RoundingKey) : "none",
    roundingPrecision: m?.roundingFunction ? String(m.roundingPrecision) : "",
    filters: (m?.filters ?? []).map((f) => ({ key: f.key, values: [...f.values] })),
  };
}

const fieldsOf: Partial<Record<keyof MetricValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  kind: ["recurring"],
  aggregationType: ["aggregation_type", "weighted_interval"],
  fieldName: ["field_name"],
  useExpression: ["expression"],
  expression: ["expression"],
  roundingFunction: ["rounding_function", "rounding_precision"],
  roundingPrecision: ["rounding_precision"],
  filters: ["filters"],
};

/** The update mask of the values that changed. */
export function metricChanges(initial: MetricValues, v: MetricValues): string[] {
  return changedPaths(fieldsOf, initial, v);
}

/** The metric the values describe. */
export function metricOf(v: MetricValues, id?: string): BillableMetric {
  const agg = v.aggregationType || undefined;
  const init: MessageInitShape<typeof BillableMetricSchema> = {
    id,
    name: str(v.name),
    code: str(v.code),
    description: str(v.description),
    recurring: v.kind === "recurring",
    aggregationType: agg ? aggregationOf[agg] : undefined,
    fieldName: agg && agg !== "count" ? str(v.fieldName) : undefined,
    weightedInterval: agg === "weightedSum" ? WeightedInterval.SECONDS : undefined,
    expression: v.useExpression && agg !== "count" ? str(v.expression) : undefined,
    filters: v.filters
      .filter((f) => f.key.trim() && f.values.length)
      .map((f) => ({ key: f.key.trim(), values: f.values })),
  };
  if (v.roundingFunction !== "none") {
    init.roundingFunction = roundingOf[v.roundingFunction];
    init.roundingPrecision = Number(v.roundingPrecision || "0");
  }
  return create(BillableMetricSchema, init);
}

/** Maps the API's field paths to the form's. */
export function metricFieldName(path: string): string | undefined {
  return path.replace(/^billableMetric\./, "");
}

/** A new form over the metric values. */
export function useMetricForm(defaultValues: MetricValues, onSubmit: (values: MetricValues) => Promise<void>) {
  return useAppForm({ defaultValues, onSubmit: ({ value }) => onSubmit(value) });
}

const precisionSchema = z.string().regex(/^(-?\d{1,2})?$/);

/** The sections of the metric form. used locks what a metric in use may not change. */
export const MetricFields = withForm({
  defaultValues: metricValues(),
  props: { editing: false, used: false },
  render: function Render({ form, editing, used }) {
    const t = useT();
    const recurring = useStore(form.store, (s) => s.values.kind === "recurring");
    const agg = useStore(form.store, (s) => s.values.aggregationType);
    const useExpression = useStore(form.store, (s) => s.values.useExpression);
    const rounding = useStore(form.store, (s) => s.values.roundingFunction);
    const filterCount = useStore(form.store, (s) => s.values.filters.length);
    const [codeTouched, setCodeTouched] = useState(editing);
    const aggregations = (recurring ? recurringAggregations : aggregationKeys).map((k) => ({
      value: k,
      label: t(`metrics.aggregation.${k}`),
      description: t(`metrics.aggregation.${k}Hint`),
    }));
    return (
      <>
        {used && <Callout tone="warning">{t("metrics.usedWarning")}</Callout>}
        <FormSection title={t("metrics.sectionGeneral")} description={t("metrics.sectionGeneralHint")}>
          <FieldRow>
            <form.AppField
              name="name"
              validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}
              listeners={{
                onChange: ({ value }) => {
                  if (!codeTouched) form.setFieldValue("code", codeOf(value));
                },
              }}
            >
              {(f) => <f.TextField label={t("common.name")} placeholder={t("metrics.namePlaceholder")} />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => <f.TextField label={t("common.code")} description={t("metrics.codeHint")} mono disabled={used} />}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
        </FormSection>

        <FormSection title={t("metrics.sectionAggregation")} description={t("metrics.sectionAggregationHint")}>
          <form.AppField
            name="kind"
            listeners={{
              onChange: ({ value }) => {
                const a = form.getFieldValue("aggregationType");
                if (value === "recurring" && a && !recurringAggregations.includes(a))
                  form.setFieldValue("aggregationType", "");
              },
            }}
          >
            {(f) => (
              <f.RadioField
                label={t("metrics.type")}
                cards
                options={[
                  { value: "metered", label: t("metrics.metered"), description: t("metrics.meteredHint") },
                  { value: "recurring", label: t("metrics.recurring"), description: t("metrics.recurringHint") },
                ]}
              />
            )}
          </form.AppField>
          <form.AppField
            name="aggregationType"
            validators={{ onSubmit: ({ value }) => (value ? undefined : t("common.required")) }}
          >
            {(f) => (
              <f.SelectField
                label={t("metrics.aggregationType")}
                options={aggregations.map((a) => ({ value: a.value, label: a.label, hint: a.description }))}
                placeholder={t("metrics.aggregationPlaceholder")}
                disabled={used}
              />
            )}
          </form.AppField>
          {agg && agg !== "count" && (
            <>
              <form.AppField name="fieldName" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
                {(f) => (
                  <f.TextField
                    label={t("metrics.fieldName")}
                    description={t("metrics.fieldNameHint")}
                    placeholder="properties.tokens"
                    mono
                    disabled={used}
                  />
                )}
              </form.AppField>
              <form.AppField name="useExpression">
                {(f) => (
                  <f.SwitchField
                    label={t("metrics.useExpression")}
                    description={t("metrics.useExpressionHint")}
                    disabled={used}
                  />
                )}
              </form.AppField>
              {useExpression && <ExpressionField form={form} disabled={used} />}
            </>
          )}
        </FormSection>

        <FormSection title={t("metrics.sectionRounding")} description={t("metrics.sectionRoundingHint")}>
          <FieldRow>
            <form.AppField name="roundingFunction">
              {(f) => (
                <f.SelectField
                  label={t("metrics.roundingFunction")}
                  options={[
                    { value: "none", label: t("metrics.rounding.none") },
                    ...roundingKeys.map((k) => ({ value: k, label: t(`metrics.rounding.${k}`) })),
                  ]}
                  disabled={used}
                />
              )}
            </form.AppField>
            {rounding !== "none" && (
              <form.AppField name="roundingPrecision" validators={{ onChange: precisionSchema }}>
                {(f) => (
                  <f.TextField
                    label={t("metrics.roundingPrecision")}
                    description={t("metrics.roundingPrecisionHint")}
                    inputMode="numeric"
                    placeholder="0"
                    disabled={used}
                  />
                )}
              </form.AppField>
            )}
          </FieldRow>
        </FormSection>

        <FormSection title={t("metrics.sectionFilters")} description={t("metrics.sectionFiltersHint")}>
          <form.Field name="filters" mode="array">
            {(list) => (
              <div className="flex flex-col gap-3">
                {list.state.value.map((_, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: TanStack Form addresses array items by index.
                  <Card key={i} className="flex flex-col gap-3">
                    <div className="flex items-end gap-2">
                      <form.Field name={`filters[${i}].key`}>
                        {(f) => (
                          <Field label={t("metrics.filterKey")} className="flex-1">
                            <Input
                              mono
                              value={f.state.value}
                              onChange={(e) => f.handleChange(e.target.value)}
                              placeholder="region"
                              maxLength={255}
                            />
                          </Field>
                        )}
                      </form.Field>
                      <Button
                        variant="ghost"
                        icon="delete"
                        aria-label={t("common.remove")}
                        onClick={() => list.removeValue(i)}
                      />
                    </div>
                    <form.Field name={`filters[${i}].values`}>
                      {(f) => (
                        <Field label={t("metrics.filterValues")} description={t("metrics.filterValuesHint")}>
                          <ValuesInput
                            aria-label={t("metrics.filterValues")}
                            value={f.state.value}
                            onChange={(v) => f.handleChange(v)}
                            placeholder={t("metrics.filterValuesPlaceholder")}
                          />
                        </Field>
                      )}
                    </form.Field>
                  </Card>
                ))}
                {filterCount < 50 && (
                  <div>
                    <Button
                      variant="secondary"
                      size="sm"
                      icon="add"
                      onClick={() => list.pushValue({ key: "", values: [] })}
                    >
                      {t("metrics.addFilter")}
                    </Button>
                  </div>
                )}
              </div>
            )}
          </form.Field>
        </FormSection>
      </>
    );
  },
});

// The expression with a test against a sample event.
const ExpressionField = withForm({
  defaultValues: metricValues(),
  props: { disabled: false },
  render: function Render({ form, disabled }) {
    const t = useT();
    const evaluate = useMutation(BillableMetricService.method.evaluateExpression, { meta: { silent: true } });
    const [sample, setSample] = useState('{\n  "duration": 125\n}');
    const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);
    const run = async () => {
      let properties: Record<string, unknown>;
      try {
        properties = JSON.parse(sample || "{}");
      } catch {
        setResult({ ok: false, text: t("metrics.sampleInvalid") });
        return;
      }
      try {
        const res = await evaluate.mutateAsync({
          expression: form.getFieldValue("expression"),
          code: str(form.getFieldValue("code")),
          properties: properties as never,
        });
        setResult({ ok: true, text: res.value });
      } catch (err) {
        setResult({ ok: false, text: errorMessage(err) });
      }
    };
    return (
      <Card className="flex flex-col gap-4 bg-fill/40">
        <form.AppField name="expression" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
          {(f) => (
            <Field label={t("metrics.expression")} description={t("metrics.expressionHint")}>
              <Textarea
                rows={3}
                className="font-mono"
                value={f.state.value}
                onChange={(e) => f.handleChange(e.target.value)}
                onBlur={f.handleBlur}
                placeholder="round(event.properties.duration / 60, 0)"
                disabled={disabled}
              />
            </Field>
          )}
        </form.AppField>
        <Field label={t("metrics.sampleProperties")} description={t("metrics.samplePropertiesHint")}>
          <Textarea rows={3} className="font-mono" value={sample} onChange={(e) => setSample(e.target.value)} />
        </Field>
        <div className="flex flex-wrap items-center gap-3">
          <Button size="sm" icon="play" onClick={run} loading={evaluate.isPending}>
            {t("metrics.testExpression")}
          </Button>
          {result && (
            <span className={result.ok ? "font-mono text-callout text-success-fg" : "text-callout text-danger-fg"}>
              {result.ok ? t("metrics.testResult", { value: result.text }) : result.text}
            </span>
          )}
        </div>
      </Card>
    );
  },
});
