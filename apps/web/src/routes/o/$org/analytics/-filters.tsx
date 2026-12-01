// The filter row of the analytics pages: the period, its granularity, the
// currency, the billing entity and, for the Data API's reports, the
// customer dimensions. Every filter lives in the URL's search params.
import { useQuery } from "@connectrpc/connect-query";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Button } from "@tanvo/ui/button";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { useFormat, useI18n, useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { Input } from "@tanvo/ui/input";
import { Popover } from "@tanvo/ui/popover";
import { Select } from "@tanvo/ui/select";
import { Segmented } from "@tanvo/ui/tabs";
import { type ReactNode, useEffect, useState } from "react";
import { countryItems } from "~/lib/options.ts";
import { customerName } from "../customers/-lib.ts";
import {
  type AnalyticsSearch,
  CORE_RANGES,
  coreRange,
  type Dimension,
  type Granularity,
  periodOf,
  RANGES,
  type Range,
  useAnalyticsSearch,
  useScope,
  useSetSearch,
} from "./-lib.ts";

const rangeKey = {
  "7d": "analytics.range7d",
  "30d": "analytics.range30d",
  "3m": "analytics.range3m",
  "6m": "analytics.range6m",
  "12m": "analytics.range12m",
  ytd: "analytics.rangeYtd",
  custom: "analytics.rangeCustom",
} as const;

const granularityKey = {
  day: "analytics.daily",
  week: "analytics.weekly",
  month: "analytics.monthly",
} as const;

/**
 * The filter row. With core, only the whole-month ranges and the
 * dimensions given (the core analytics take few) are offered.
 */
export function Filters({
  core,
  dims = [],
  granularity = !core,
  entity = true,
  period = true,
  leading,
  extra,
}: {
  /** The report is the core analytics' rather than the Data API's. */
  core?: boolean;
  /** The dimensions the report can be restricted to. */
  dims?: readonly Dimension[];
  /** Offers the granularity of the periods. */
  granularity?: boolean;
  /** Offers the billing entity. */
  entity?: boolean;
  /** Offers the period; a page with its own window picker leaves it out. */
  period?: boolean;
  /** Controls at the start of the row. */
  leading?: ReactNode;
  /** Controls at the end of the row. */
  extra?: ReactNode;
}) {
  const t = useT();
  const s = useAnalyticsSearch();
  const set = useSetSearch();
  const scope = useScope();
  const p = periodOf(s);
  const ranges: readonly Range[] = core ? CORE_RANGES : RANGES;
  const range = core ? coreRange(s) : p.range;
  const active = dims.filter((d) => isSet(s, d));

  return (
    <div className="flex flex-wrap items-center gap-2">
      {leading}
      {period && (
        <div className="w-40">
          <Select
            size="sm"
            aria-label={t("analytics.period")}
            value={range}
            onValueChange={(v) =>
              set(
                v === "custom"
                  ? { range: v, from: s.from ?? p.from, to: s.to ?? p.to }
                  : { range: v === "12m" ? undefined : v, from: undefined, to: undefined },
              )
            }
            options={ranges.map((r) => ({ value: r, label: t(rangeKey[r]) }))}
          />
        </div>
      )}
      {period && !core && range === "custom" && <CustomRange from={p.from} to={p.to} />}
      {period && granularity && (
        <Segmented
          size="sm"
          aria-label={t("analytics.granularity")}
          value={p.granularity}
          onValueChange={(v: Granularity) => set({ granularity: v })}
          options={p.granularities.map((g) => ({ value: g, label: t(granularityKey[g]) }))}
        />
      )}
      {scope.currencies.length > 1 && (
        <div className="w-24">
          <Select
            size="sm"
            aria-label={t("analytics.currency")}
            value={scope.currency}
            onValueChange={(v) => set({ currency: v })}
            options={scope.currencies.map((c) => ({ value: c, label: c }))}
          />
        </div>
      )}
      {entity && scope.entities.length > 1 && (
        <div className="w-48">
          <Select
            size="sm"
            aria-label={t("analytics.billingEntity")}
            value={s.entity ?? ""}
            onValueChange={(v) => set({ entity: v || undefined })}
            options={[
              { value: "", label: t("analytics.allEntities") },
              ...scope.entities.map((e) => ({ value: e.code, label: e.name || e.code })),
            ]}
          />
        </div>
      )}
      {dims.length > 0 && <MoreFilters dims={dims} count={active.length} />}
      {active.map((d) => (
        <Chip key={d} dim={d} search={s} onRemove={() => set(clear(d))} />
      ))}
      {active.length > 1 && (
        <Button size="sm" variant="ghost" onClick={() => set(Object.assign({}, ...active.map(clear)))}>
          {t("common.clearFilters")}
        </Button>
      )}
      {extra && <div className="ml-auto flex flex-wrap items-center gap-2">{extra}</div>}
    </div>
  );
}

const isSet = (s: AnalyticsSearch, d: Dimension) => s[d] !== undefined;
const clear = (d: Dimension): Partial<AnalyticsSearch> => ({ [d]: undefined });

const dimKey = {
  customer: "analytics.customer",
  plan: "analytics.plan",
  subscription: "analytics.subscription",
  country: "analytics.country",
  customerType: "analytics.customerType",
  tin: "analytics.taxId",
} as const;

/** The custom range's first and last days. */
function CustomRange({ from, to }: { from: string; to: string }) {
  const t = useT();
  const set = useSetSearch();
  return (
    <div className="flex items-center gap-1.5">
      <div className="w-36">
        <Input
          size="sm"
          type="date"
          aria-label={t("analytics.from")}
          value={from}
          max={to}
          onChange={(e) => e.target.value && set({ from: e.target.value })}
        />
      </div>
      <Icon name="arrowRight" size={12} className="text-fg-subtle" />
      <div className="w-36">
        <Input
          size="sm"
          type="date"
          aria-label={t("analytics.to")}
          value={to}
          min={from}
          onChange={(e) => e.target.value && set({ to: e.target.value })}
        />
      </div>
    </div>
  );
}

/** An active dimension filter, removable. */
function Chip({ dim, search, onRemove }: { dim: Dimension; search: AnalyticsSearch; onRemove: () => void }) {
  const t = useT();
  const f = useFormat();
  const value =
    dim === "country"
      ? f.displayName("region", search.country ?? "")
      : dim === "customerType"
        ? t(search.customerType === "company" ? "analytics.company" : "analytics.individual")
        : dim === "tin"
          ? t(search.tin === "with" ? "analytics.withTaxId" : "analytics.withoutTaxId")
          : search[dim];
  return (
    <span className="inline-flex h-control-small items-center gap-1 rounded-full border border-border bg-surface-raised pr-1 pl-2.5 text-caption shadow-sm">
      <span className="text-fg-muted">{t(dimKey[dim])}</span>
      <span className="max-w-40 truncate font-medium text-fg">{value}</span>
      <button
        type="button"
        onClick={onRemove}
        aria-label={t("analytics.removeFilter", { name: t(dimKey[dim]) })}
        className="flex size-5 items-center justify-center rounded-full text-fg-subtle hover:bg-fill hover:text-fg"
      >
        <Icon name="close" size={12} />
      </button>
    </span>
  );
}

/** The popover of the dimension filters. */
function MoreFilters({ dims, count }: { dims: readonly Dimension[]; count: number }) {
  const t = useT();
  const { locale } = useI18n();
  const s = useAnalyticsSearch();
  const set = useSetSearch();
  const has = (d: Dimension) => dims.includes(d);
  return (
    <Popover
      title={t("analytics.filters")}
      className="w-80"
      trigger={
        <Button size="sm" icon="filter">
          {t("analytics.filters")}
          {count > 0 && <span className="rounded-full bg-fill px-1.5 text-caption text-fg-muted tabular">{count}</span>}
        </Button>
      }
    >
      <div className="flex flex-col gap-3">
        {has("customer") && (
          <Field label={t("analytics.customer")}>
            <CustomerPicker value={s.customer} onChange={(v) => set({ customer: v })} />
          </Field>
        )}
        {has("plan") && (
          <Field label={t("analytics.plan")}>
            <PlanCodePicker value={s.plan} onChange={(v) => set({ plan: v })} />
          </Field>
        )}
        {has("subscription") && (
          <Field label={t("analytics.subscription")} description={t("analytics.subscriptionHint")}>
            <TextFilter value={s.subscription} onChange={(v) => set({ subscription: v })} />
          </Field>
        )}
        {has("country") && (
          <Field label={t("analytics.country")}>
            <Combobox
              items={countryItems(locale)}
              value={countryItems(locale).find((c) => c.value === s.country) ?? null}
              onValueChange={(i) => set({ country: i?.value })}
              placeholder={t("analytics.anyCountry")}
            />
          </Field>
        )}
        {has("customerType") && (
          <Field label={t("analytics.customerType")}>
            <Select
              value={s.customerType ?? ""}
              onValueChange={(v) => set({ customerType: (v || undefined) as AnalyticsSearch["customerType"] })}
              options={[
                { value: "", label: t("analytics.anyType") },
                { value: "company", label: t("analytics.company") },
                { value: "individual", label: t("analytics.individual") },
              ]}
            />
          </Field>
        )}
        {has("tin") && (
          <Field label={t("analytics.taxId")}>
            <Select
              value={s.tin ?? ""}
              onValueChange={(v) => set({ tin: (v || undefined) as AnalyticsSearch["tin"] })}
              options={[
                { value: "", label: t("analytics.anyTaxId") },
                { value: "with", label: t("analytics.withTaxId") },
                { value: "without", label: t("analytics.withoutTaxId") },
              ]}
            />
          </Field>
        )}
      </div>
    </Popover>
  );
}

/** A text filter applied on Enter or when it loses focus. */
function TextFilter({ value, onChange }: { value?: string; onChange: (v: string | undefined) => void }) {
  const [text, setText] = useState(value ?? "");
  useEffect(() => setText(value ?? ""), [value]);
  const apply = () => text.trim() !== (value ?? "") && onChange(text.trim() || undefined);
  return (
    <Input
      mono
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={apply}
      onKeyDown={(e) => e.key === "Enter" && apply()}
    />
  );
}

/** A customer, by external ID, searched on the server. */
function CustomerPicker({ value, onChange }: { value?: string; onChange: (v: string | undefined) => void }) {
  const t = useT();
  const [search, setSearch] = useState("");
  const q = useQuery(CustomerService.method.listCustomers, { pageSize: 20, search: search || undefined });
  const items: ComboboxItem[] =
    q.data?.customers.map((c) => ({ value: c.externalId, label: customerName(c), hint: c.externalId })) ?? [];
  const selected = value ? (items.find((i) => i.value === value) ?? { value, label: value }) : null;
  return (
    <Combobox
      items={selected && !items.some((i) => i.value === selected.value) ? [selected, ...items] : items}
      value={selected}
      onValueChange={(i) => onChange(i?.value)}
      onInputValueChange={setSearch}
      loading={q.isFetching}
      placeholder={t("analytics.anyCustomer")}
    />
  );
}

/** A plan, by code, searched on the server. */
export function PlanCodePicker({
  value,
  onChange,
  label,
  placeholder,
}: {
  value?: string;
  onChange: (v: string | undefined) => void;
  label?: string;
  placeholder?: string;
}) {
  const t = useT();
  const [search, setSearch] = useState("");
  const q = useQuery(PlanService.method.listPlans, { pageSize: 20, search: search || undefined });
  const items: ComboboxItem[] =
    q.data?.plans.map((p) => ({ value: p.code, label: p.name || p.code, hint: p.code })) ?? [];
  const selected = value ? (items.find((i) => i.value === value) ?? { value, label: value }) : null;
  return (
    <Combobox
      items={selected && !items.some((i) => i.value === selected.value) ? [selected, ...items] : items}
      value={selected}
      onValueChange={(i) => onChange(i?.value)}
      onInputValueChange={setSearch}
      loading={q.isFetching}
      aria-label={label}
      placeholder={placeholder ?? t("analytics.anyPlan")}
    />
  );
}
