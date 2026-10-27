// The prices of a charge, fixed charge or rate: one editor per charge model.
import { Button } from "@tanvo/ui/button";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import type { ReactNode } from "react";
import { FieldRow } from "~/components/page.tsx";
import { ValuesInput } from "./-kit.tsx";
import {
  type ChargeModelKey,
  type PercentageRangeValues,
  type PropertiesMessages,
  type PropertiesValues,
  type RangeValues,
  rangeStarts,
} from "./-lib.ts";

/** The messages of propertiesErrors, translated. */
export function usePropertiesMessages(): PropertiesMessages {
  const t = useT();
  return {
    required: t("common.required"),
    invalid: t("plans.props.invalidNumber"),
    tierOrder: t("plans.props.tierOrder"),
    percentage: t("plans.props.percentageMax"),
  };
}

type EditorProps = {
  model: ChargeModelKey;
  value: PropertiesValues;
  onChange: (v: PropertiesValues) => void;
  /** The currency or pricing unit amounts are in. */
  unit: string;
  /** The errors of propertiesErrors, by path; shown when show is set. */
  errors: Record<string, string>;
  show: boolean;
  disabled?: boolean;
  /** Offers the grouping of usage by event properties. */
  grouping?: boolean;
};

/** The editor of a model's prices. */
export function PropertiesEditor(props: EditorProps) {
  const { model, value, onChange, unit, disabled } = props;
  const t = useT();
  const err = (path: string) => (props.show ? props.errors[path] : undefined);
  const set = (patch: Partial<PropertiesValues>) => onChange({ ...value, ...patch });
  const num = (
    key: keyof PropertiesValues,
    label: ReactNode,
    opts: { suffix?: ReactNode; hint?: ReactNode; optional?: boolean; prefix?: ReactNode } = {},
  ) => (
    <Field label={label} description={opts.hint} optional={opts.optional} error={err(key)}>
      <Input
        mono
        inputMode="decimal"
        value={value[key] as string}
        onChange={(e) => set({ [key]: e.target.value })}
        prefix={opts.prefix}
        suffix={opts.suffix}
        placeholder="0"
        disabled={disabled}
      />
    </Field>
  );
  let body: ReactNode = null;
  switch (model) {
    case "standard":
      body = num("amount", t("plans.props.perUnit"), { prefix: unit });
      break;
    case "package":
      body = (
        <>
          <FieldRow>
            {num("amount", t("plans.props.packagePrice"), { prefix: unit })}
            {num("packageSize", t("plans.props.packageSize"), { suffix: t("plans.props.units") })}
          </FieldRow>
          {num("freeUnits", t("plans.props.freeUnits"), {
            optional: true,
            hint: t("plans.props.freeUnitsHint"),
            suffix: t("plans.props.units"),
          })}
        </>
      );
      break;
    case "percentage":
      body = (
        <>
          <FieldRow>
            {num("rate", t("plans.props.rate"), { suffix: "%" })}
            {num("fixedAmount", t("plans.props.fixedAmount"), {
              optional: true,
              hint: t("plans.props.fixedAmountHint"),
              prefix: unit,
            })}
          </FieldRow>
          <FieldRow>
            {num("freeUnitsPerEvents", t("plans.props.freeEvents"), {
              optional: true,
              hint: t("plans.props.freeEventsHint"),
            })}
            {num("freeUnitsPerTotalAggregation", t("plans.props.freeAmount"), {
              optional: true,
              hint: t("plans.props.freeAmountHint"),
              prefix: unit,
            })}
          </FieldRow>
          <FieldRow>
            {num("perTransactionMin", t("plans.props.perTransactionMin"), { optional: true, prefix: unit })}
            {num("perTransactionMax", t("plans.props.perTransactionMax"), { optional: true, prefix: unit })}
          </FieldRow>
        </>
      );
      break;
    case "graduated":
    case "volume":
      body = (
        <Tiers
          ranges={value.ranges}
          onChange={(ranges) => set({ ranges })}
          priceKey="perUnit"
          priceLabel={t("plans.props.perUnit")}
          pricePrefix={unit}
          unit={unit}
          prefix="ranges"
          err={err}
          disabled={disabled}
          blank={{ to: "", perUnit: "", flat: "0" }}
        />
      );
      break;
    case "graduatedPercentage":
      body = (
        <Tiers
          ranges={value.percentageRanges}
          onChange={(percentageRanges) => set({ percentageRanges })}
          priceKey="rate"
          priceLabel={t("plans.props.rate")}
          priceSuffix="%"
          unit={unit}
          prefix="percentageRanges"
          err={err}
          disabled={disabled}
          blank={{ to: "", rate: "", flat: "0" }}
        />
      );
      break;
    case "dynamic":
      body = <Callout tone="info">{t("plans.props.dynamicHint")}</Callout>;
      break;
  }
  return (
    <div className="flex flex-col gap-4">
      {body}
      {props.grouping && model !== "dynamic" && (
        <FieldRow>
          <Field label={t("plans.props.pricingGroupKeys")} description={t("plans.props.pricingGroupKeysHint")} optional>
            <ValuesInput
              aria-label={t("plans.props.pricingGroupKeys")}
              value={value.pricingGroupKeys}
              onChange={(pricingGroupKeys) => set({ pricingGroupKeys })}
              placeholder="region"
              max={10}
            />
          </Field>
          <Field
            label={t("plans.props.presentationGroupKeys")}
            description={t("plans.props.presentationGroupKeysHint")}
            optional
          >
            <ValuesInput
              aria-label={t("plans.props.presentationGroupKeys")}
              value={value.presentationGroupKeys.map((k) => k.value)}
              onChange={(keys) =>
                set({ presentationGroupKeys: keys.map((k) => ({ value: k, displayInInvoice: true })) })
              }
              placeholder="workspace"
              max={2}
            />
          </Field>
        </FieldRow>
      )}
    </div>
  );
}

type Tier = RangeValues | PercentageRangeValues;

function Tiers<R extends Tier>({
  ranges,
  onChange,
  priceKey,
  priceLabel,
  pricePrefix,
  priceSuffix,
  unit,
  prefix,
  err,
  disabled,
  blank,
}: {
  ranges: R[];
  onChange: (r: R[]) => void;
  priceKey: keyof R & string;
  priceLabel: ReactNode;
  pricePrefix?: ReactNode;
  priceSuffix?: ReactNode;
  unit: string;
  prefix: string;
  err: (path: string) => string | undefined;
  disabled?: boolean;
  blank: R;
}) {
  const t = useT();
  const starts = rangeStarts(ranges);
  const setAt = (i: number, patch: Partial<R>) => onChange(ranges.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  // A new tier goes before the open-ended last one.
  const add = () => onChange([...ranges.slice(0, -1), { ...blank }, ranges[ranges.length - 1]!]);
  const remove = (i: number) => {
    const next = ranges.filter((_, j) => j !== i);
    if (next.length) next[next.length - 1] = { ...next[next.length - 1]!, to: "" };
    onChange(next);
  };
  return (
    <div className="flex flex-col gap-2">
      <div className="overflow-x-auto">
        <table className="w-full min-w-[36rem] text-callout">
          <thead>
            <tr className="text-left text-caption text-fg-muted">
              <th className="pb-1.5 font-medium">{t("plans.props.from")}</th>
              <th className="pb-1.5 font-medium">{t("plans.props.to")}</th>
              <th className="pb-1.5 font-medium">{priceLabel}</th>
              <th className="pb-1.5 font-medium">{t("plans.props.flatFee")}</th>
              <th className="w-9" />
            </tr>
          </thead>
          <tbody>
            {ranges.map((r, i) => {
              const last = i === ranges.length - 1;
              return (
                // biome-ignore lint/suspicious/noArrayIndexKey: tiers are positional.
                <tr key={i} className="align-top">
                  <td className="py-1 pr-2">
                    <Input mono size="sm" value={starts[i]} disabled aria-label={t("plans.props.from")} />
                  </td>
                  <td className="py-1 pr-2">
                    {last ? (
                      <Input size="sm" value="∞" disabled aria-label={t("plans.props.to")} />
                    ) : (
                      <Field error={err(`${prefix}.${i}.to`)}>
                        <Input
                          mono
                          size="sm"
                          inputMode="decimal"
                          value={r.to}
                          onChange={(e) => setAt(i, { to: e.target.value } as Partial<R>)}
                          aria-label={t("plans.props.to")}
                          disabled={disabled}
                        />
                      </Field>
                    )}
                  </td>
                  <td className="py-1 pr-2">
                    <Field error={err(`${prefix}.${i}.${priceKey}`)}>
                      <Input
                        mono
                        size="sm"
                        inputMode="decimal"
                        prefix={pricePrefix}
                        suffix={priceSuffix}
                        value={r[priceKey] as string}
                        onChange={(e) => setAt(i, { [priceKey]: e.target.value } as Partial<R>)}
                        placeholder="0"
                        aria-label={typeof priceLabel === "string" ? priceLabel : undefined}
                        disabled={disabled}
                      />
                    </Field>
                  </td>
                  <td className="py-1 pr-2">
                    <Field error={err(`${prefix}.${i}.flat`)}>
                      <Input
                        mono
                        size="sm"
                        inputMode="decimal"
                        prefix={unit}
                        value={r.flat}
                        onChange={(e) => setAt(i, { flat: e.target.value } as Partial<R>)}
                        placeholder="0"
                        aria-label={t("plans.props.flatFee")}
                        disabled={disabled}
                      />
                    </Field>
                  </td>
                  <td className="py-1">
                    {ranges.length > 1 && (
                      <Button
                        variant="ghost"
                        size="sm"
                        icon="close"
                        aria-label={t("plans.props.removeTier")}
                        onClick={() => remove(i)}
                        disabled={disabled}
                      />
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <div>
        <Button variant="secondary" size="sm" icon="add" onClick={add} disabled={disabled || ranges.length >= 50}>
          {t("plans.props.addTier")}
        </Button>
      </div>
    </div>
  );
}
