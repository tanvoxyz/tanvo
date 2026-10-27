// The rates of a rate card: their values, the editor of one rate, and the
// sheet adding or changing a rate.
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { type Rate, type RateCard, RateCardService, RateSchema } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { dateOf } from "~/lib/proto.ts";
import { DECIMAL, FormSheet, INTEGER, str } from "../plans/-kit.tsx";
import {
  type ChargeModelKey,
  chargeModelEnum,
  chargeModelKey,
  chargeModelKeys,
  fixedModelKeys,
  type PropertiesMessages,
  type PropertiesValues,
  propertiesErrors,
  propertiesOf,
  propertiesValues,
} from "../plans/-lib.ts";
import { PropertiesEditor, usePropertiesMessages } from "../plans/-properties.tsx";
import {
  type IntervalUnitKey,
  inAdvance,
  intervalUnitEnum,
  intervalUnitKey,
  intervalUnitKeys,
  rateStatusKey,
  today,
  utcDay,
} from "./-lib.ts";

/** The values of the rate editor. */
export type RateValues = {
  code: string;
  effectiveFrom: string;
  model: ChargeModelKey;
  properties: PropertiesValues;
  intervalCount: string;
  intervalUnit: IntervalUnitKey;
  minAmount: string;
  conversionRate: string;
};

/** What the rate editor depends on: the card's product type, timing and pricing unit. */
export type RateContext = { fixed: boolean; arrears: boolean; pricingUnit: boolean };

/** The values of a rate; a new one, effective today, when r is unset. */
export function rateValues(r?: Rate): RateValues {
  return {
    code: r?.code ?? "",
    effectiveFrom: r ? utcDay(dateOf(r.effectiveFrom)) : today(),
    model: r ? chargeModelKey(r.rateModel) : "standard",
    properties: propertiesValues(r?.properties),
    intervalCount: String(r?.billingInterval?.count ?? 1),
    intervalUnit: intervalUnitKey(r?.billingInterval?.unit),
    minAmount: r?.minAmount ?? "",
    conversionRate: r?.pricingUnitConversionRate ?? "",
  };
}

/** The rate of the values. */
export function rateOf(v: RateValues, ctx: RateContext, id?: string): MessageInitShape<typeof RateSchema> {
  return {
    id,
    code: str(v.code),
    effectiveFrom: timestampFromDate(new Date(`${v.effectiveFrom}T00:00:00Z`)),
    rateModel: chargeModelEnum(v.model),
    properties: propertiesOf(v.model, v.properties),
    billingInterval: { count: Number(v.intervalCount), unit: intervalUnitEnum(v.intervalUnit) },
    minAmount: ctx.arrears ? str(v.minAmount) : undefined,
    pricingUnitConversionRate: ctx.pricingUnit ? str(v.conversionRate) : undefined,
  };
}

/** The errors of the values, by field. */
export function rateErrors(
  v: RateValues,
  ctx: RateContext,
  m: PropertiesMessages & { past?: string },
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, e] of Object.entries(propertiesErrors(v.model, v.properties, m))) out[`properties.${k}`] = e;
  if (!v.effectiveFrom) out.effectiveFrom = m.required;
  const n = v.intervalCount.trim();
  if (!n) out.intervalCount = m.required;
  else if (!INTEGER.test(n) || Number(n) < 1) out.intervalCount = m.invalid;
  if (ctx.arrears && v.minAmount.trim() && !DECIMAL.test(v.minAmount.trim())) out.minAmount = m.invalid;
  if (ctx.pricingUnit) {
    const c = v.conversionRate.trim();
    if (!c) out.conversionRate = m.required;
    else if (!DECIMAL.test(c)) out.conversionRate = m.invalid;
  }
  return out;
}

/**
 * The editor of a rate. locked is what an active rate keeps: its effective
 * date, model, minimum and interval; only its prices change.
 */
export function RateFields({
  value,
  onChange,
  ctx,
  currency,
  errors,
  show,
  locked,
}: {
  value: RateValues;
  onChange: (v: RateValues) => void;
  ctx: RateContext;
  currency: string;
  errors: Record<string, string>;
  show: boolean;
  locked?: boolean;
}) {
  const t = useT();
  const set = (patch: Partial<RateValues>) => onChange({ ...value, ...patch });
  const err = (k: string) => (show ? errors[k] : undefined);
  const props: Record<string, string> = {};
  for (const [k, e] of Object.entries(errors)) if (k.startsWith("properties.")) props[k.slice(11)] = e;
  const models = ctx.fixed ? fixedModelKeys : chargeModelKeys;
  return (
    <div className="flex flex-col gap-4">
      <FieldRow>
        <Field label={t("products.rates.effectiveFrom")} error={err("effectiveFrom")}>
          <Input
            type="date"
            value={value.effectiveFrom}
            min={locked ? undefined : today()}
            onChange={(e) => set({ effectiveFrom: e.target.value })}
            disabled={locked}
          />
        </Field>
        <Field label={t("products.rates.code")} description={t("products.rates.codeHint")} optional>
          <Input mono value={value.code} onChange={(e) => set({ code: e.target.value })} />
        </Field>
      </FieldRow>
      <FieldRow>
        <Field label={t("products.rates.interval")} error={err("intervalCount")}>
          <div className="flex gap-2">
            <Input
              mono
              inputMode="numeric"
              className="w-20"
              aria-label={t("products.rates.intervalCount")}
              value={value.intervalCount}
              onChange={(e) => set({ intervalCount: e.target.value })}
              disabled={locked}
            />
            <Select
              aria-label={t("products.rates.intervalUnit")}
              options={intervalUnitKeys.map((k) => ({ value: k, label: t(`products.rates.units.${k}`) }))}
              value={value.intervalUnit}
              onValueChange={(intervalUnit) => set({ intervalUnit })}
              disabled={locked}
            />
          </div>
        </Field>
        <Field label={t("plans.charges.model")}>
          <Select
            options={models.map((k) => ({ value: k, label: t(`plans.model.${k}`) }))}
            value={value.model}
            onValueChange={(model) => set({ model })}
            disabled={locked}
          />
        </Field>
      </FieldRow>
      <PropertiesEditor
        model={value.model}
        value={value.properties}
        onChange={(properties) => set({ properties })}
        unit={currency}
        errors={props}
        show={show}
        grouping={!ctx.fixed}
      />
      {(ctx.arrears || ctx.pricingUnit) && (
        <FieldRow>
          {ctx.arrears && (
            <Field
              label={t("plans.charges.minAmount")}
              description={t("products.rates.minAmountHint")}
              optional
              error={err("minAmount")}
            >
              <Input
                mono
                inputMode="decimal"
                prefix={currency}
                value={value.minAmount}
                onChange={(e) => set({ minAmount: e.target.value })}
                disabled={locked}
              />
            </Field>
          )}
          {ctx.pricingUnit && (
            <Field
              label={t("plans.charges.conversionRate")}
              description={t("products.rates.conversionRateHint")}
              error={err("conversionRate")}
            >
              <Input
                mono
                inputMode="decimal"
                value={value.conversionRate}
                onChange={(e) => set({ conversionRate: e.target.value })}
              />
            </Field>
          )}
        </FieldRow>
      )}
    </div>
  );
}

/** The messages of rateErrors, translated. */
export function useRateMessages() {
  return usePropertiesMessages();
}

/** The rate card's context for its rates. */
export function rateContext(card: RateCard, fixed: boolean): RateContext {
  return { fixed, arrears: !inAdvance(card.billingTiming), pricingUnit: !!card.pricingUnitId };
}

/** Adds a rate to the card (rate unset) or changes one. */
export function RateSheet({
  card,
  fixed,
  rate,
  onClose,
}: {
  card: RateCard;
  fixed: boolean;
  rate?: Rate;
  onClose: () => void;
}) {
  const t = useT();
  const messages = useRateMessages();
  const queryClient = useQueryClient();
  const ctx = rateContext(card, fixed);
  const locked = !!rate && rateStatusKey(rate.status) === "active";
  const [v, setV] = useState(() => rateValues(rate));
  const [initial] = useState(v);
  const [tried, setTried] = useState(false);
  const server = useServerErrors((path) => path.replace(/^rate\./, ""));
  const createRate = useMutation(RateCardService.method.createRate, { meta: { silent: true } });
  const updateRate = useMutation(RateCardService.method.updateRate, { meta: { silent: true } });
  const errors = rateErrors(v, ctx, messages);
  const submit = async () => {
    setTried(true);
    if (Object.keys(errors).length) return;
    const r = create(RateSchema, rateOf(v, ctx, rate?.id));
    try {
      if (rate) {
        const changed = (k: keyof RateValues) => JSON.stringify(initial[k]) !== JSON.stringify(v[k]);
        const paths = [
          changed("code") && "code",
          !locked && changed("effectiveFrom") && "effective_from",
          !locked && changed("model") && "rate_model",
          (changed("properties") || changed("model")) && "properties",
          !locked && ctx.arrears && changed("minAmount") && "min_amount",
          !locked && changed("intervalCount") && "billing_interval.count",
          !locked && changed("intervalUnit") && "billing_interval.unit",
          ctx.pricingUnit && changed("conversionRate") && "pricing_unit_conversion_rate",
        ].filter((p): p is string => !!p);
        if (paths.length === 0) return onClose();
        await updateRate.mutateAsync({ rateCardId: card.id, rate: r, updateMask: { paths } });
      } else {
        await createRate.mutateAsync({ rateCardId: card.id, rate: r });
      }
    } catch (err) {
      server.capture(err);
      return;
    }
    await queryClient.invalidateQueries();
    toast(rate ? t("products.rates.updated") : t("products.rates.created"), { type: "success" });
    onClose();
  };
  return (
    <ServerErrors value={server.value}>
      <FormSheet
        id="rate-form"
        width="lg"
        title={rate ? t("products.rates.edit") : t("products.rates.new")}
        description={t("products.rates.hint")}
        onClose={onClose}
        onSubmit={submit}
        submit={
          <Button
            type="submit"
            form="rate-form"
            variant="primary"
            loading={createRate.isPending || updateRate.isPending}
          >
            {rate ? t("common.save") : t("common.create")}
          </Button>
        }
      >
        {locked && <Callout tone="info">{t("products.rates.activeHint")}</Callout>}
        <RateFields
          value={v}
          onChange={setV}
          ctx={ctx}
          currency={card.currency}
          errors={errors}
          show={tried}
          locked={locked}
        />
      </FormSheet>
    </ServerErrors>
  );
}
