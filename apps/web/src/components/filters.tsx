// The filters of a list kept in the page's URL: each list declares how its
// filters become clauses of its AIP-160 filter (for the loader and the
// table alike) and the fields of its filter popover; ListFilters shows the
// popover and the active filters as chips.
import { useNavigate, useSearch } from "@tanstack/react-router";
import { Field } from "@tanvo/ui/field";
import { FilterChip, FilterPopover, type Range, RangeInput } from "@tanvo/ui/filters";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { type Option, Select } from "@tanvo/ui/select";
import { type ReactNode, useEffect, useState } from "react";

/** The values of a list's filters, by key, as kept in the URL. */
export type FilterValues = Record<string, string | undefined>;

/** A filter's clause of the AIP-160 filter for its value; "" adds none. */
export type FilterClause = (value: string, all: FilterValues) => string;

/** The clauses of a list's filters, by key; a filter without one is applied otherwise (a request field). */
export type FilterSpecs = Record<string, FilterClause | null>;

/** The values of the filters in a search, for a route's validateSearch. */
export function filterValues(specs: FilterSpecs, search: Record<string, unknown>): FilterValues {
  const out: FilterValues = {};
  for (const k of Object.keys(specs)) {
    const v = search[k];
    if (typeof v === "string" && v) out[k] = v;
    else if (typeof v === "number" || typeof v === "boolean") out[k] = String(v);
  }
  return out;
}

/** The AIP-160 filter of the values: their clauses and the extra ones, joined by AND. */
export function filterOf(specs: FilterSpecs, values: FilterValues, ...extra: string[]): string {
  const clauses = Object.entries(specs).flatMap(([k, clause]) => {
    const v = values[k];
    return v && clause ? [clause(v, values)] : [];
  });
  return [...extra, ...clauses].filter(Boolean).join(" AND ");
}

/** A string quoted for an AIP-160 filter. */
export const quote = (s: string) => JSON.stringify(s);

/** A clause comparing field to the value as a string. */
export const equals =
  (field: string): FilterClause =>
  (v) =>
    `${field} = ${quote(v)}`;

/** A clause comparing a boolean field to a yes or no value. */
export const isTrue =
  (field: string): FilterClause =>
  (v) =>
    `${field} = ${v === "yes"}`;

/** The bounds of a range value, "from~to", either of which may be empty. */
export function rangeOf(v: string | undefined): Range {
  const [from, to] = (v ?? "").split("~");
  return { from: from || undefined, to: to || undefined };
}

/** The value of a range; none when both bounds are missing. */
export function rangeValue(r: Range): string | undefined {
  return r.from || r.to ? `${r.from ?? ""}~${r.to ?? ""}` : undefined;
}

/** A clause bounding field, inclusively, by a range of dates. */
export const dateRange =
  (field: string): FilterClause =>
  (v) => {
    const r = rangeOf(v);
    return [r.from && `${field} >= ${quote(r.from)}`, r.to && `${field} <= ${quote(r.to)}`]
      .filter(Boolean)
      .join(" AND ");
  };

/** The digits of a currency's minor unit, 2 when it is not known. */
export function minorDigits(currency: string | undefined): number {
  if (!currency) return 2;
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

/**
 * A clause bounding field, in minor units, by a range of amounts in the
 * units of the currency of the currency filter (two decimals without one).
 */
export const amountRange =
  (field: string, currencyKey = "currency"): FilterClause =>
  (v, all) => {
    const r = rangeOf(v);
    const scale = 10 ** minorDigits(all[currencyKey]);
    const minor = (s: string) => {
      const n = Number(s);
      return Number.isFinite(n) ? String(Math.round(n * scale)) : undefined;
    };
    const from = r.from && minor(r.from);
    const to = r.to && minor(r.to);
    return [from && `${field} >= ${from}`, to && `${field} <= ${to}`].filter(Boolean).join(" AND ");
  };

/** A field of a filter popover. */
export type FilterField = {
  key: string;
  label: string;
  /**
   * select: one of the options; boolean: yes or no; text: typed, applied on
   * Enter or when left; dates and amount: a range; custom: render's control.
   */
  kind: "select" | "boolean" | "text" | "dates" | "amount" | "custom";
  options?: readonly Option[];
  hint?: string;
  /** The control of a custom field. */
  render?: (value: string | undefined, set: (v: string | undefined) => void) => ReactNode;
  /** The value shown in the field's chip, the raw value by default. */
  show?: (value: string) => ReactNode;
  /** Monospaced text. */
  mono?: boolean;
};

/** The filter popover of a list and its active filters as chips; the values live in the URL. */
export function ListFilters({ fields }: { fields: readonly (FilterField | false | null | undefined)[] }) {
  const t = useT();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as Record<string, unknown>;
  const shown = fields.filter((f): f is FilterField => !!f);
  const current = (k: string) => {
    const v = search[k];
    return typeof v === "string" && v ? v : typeof v === "number" || typeof v === "boolean" ? String(v) : undefined;
  };
  const set = (patch: FilterValues) =>
    void navigate({ to: ".", search: ((s: Record<string, unknown>) => ({ ...s, ...patch })) as never, replace: true });
  const active = shown.filter((f) => current(f.key));
  const clear = () => set(Object.fromEntries(active.map((f) => [f.key, undefined])));
  return (
    <>
      <FilterPopover count={active.length} onClear={clear}>
        {shown.map((f) => (
          <Field key={f.key} label={f.label} description={f.hint}>
            <FieldControl field={f} value={current(f.key)} onChange={(v) => set({ [f.key]: v })} />
          </Field>
        ))}
      </FilterPopover>
      {active.map((f) => (
        <FilterChip
          key={f.key}
          label={f.label}
          value={<ChipValue field={f} value={current(f.key) ?? ""} />}
          onRemove={() => set({ [f.key]: undefined })}
        />
      ))}
      {active.length > 1 && (
        <button type="button" onClick={clear} className="text-caption text-fg-muted hover:text-fg hover:underline">
          {t("common.clearFilters")}
        </button>
      )}
    </>
  );
}

function FieldControl({
  field: f,
  value,
  onChange,
}: {
  field: FilterField;
  value: string | undefined;
  onChange: (v: string | undefined) => void;
}) {
  const t = useT();
  switch (f.kind) {
    case "select":
    case "boolean": {
      const options =
        f.kind === "boolean"
          ? [
              { value: "yes", label: t("common.yes") },
              { value: "no", label: t("common.no") },
            ]
          : (f.options ?? []);
      return (
        <Select
          size="sm"
          aria-label={f.label}
          value={value ?? ""}
          onValueChange={(v) => onChange(v || undefined)}
          options={[{ value: "", label: t("common.any") }, ...options]}
        />
      );
    }
    case "text":
      return <TextFilter label={f.label} value={value} onChange={onChange} mono={f.mono} />;
    case "dates":
    case "amount":
      return (
        <RangeInput
          type={f.kind === "dates" ? "date" : "number"}
          label={f.label}
          value={rangeOf(value)}
          onChange={(r) => onChange(rangeValue(r))}
        />
      );
    case "custom":
      return f.render?.(value, onChange) ?? null;
  }
}

function ChipValue({ field: f, value }: { field: FilterField; value: string }) {
  const t = useT();
  const fmt = useFormat();
  if (f.show) return f.show(value);
  switch (f.kind) {
    case "boolean":
      return value === "yes" ? t("common.yes") : t("common.no");
    case "select":
      return f.options?.find((o) => o.value === value)?.label ?? value;
    case "dates":
    case "amount": {
      const r = rangeOf(value);
      const show = (s: string) => (f.kind === "dates" ? fmt.date(new Date(`${s}T00:00:00`)) : s);
      if (r.from && r.to) return `${show(r.from)} – ${show(r.to)}`;
      return r.from ? `≥ ${show(r.from)}` : `≤ ${show(r.to ?? "")}`;
    }
    default:
      return value;
  }
}

/** A text filter applied on Enter or when it loses focus. */
export function TextFilter({
  value,
  onChange,
  label,
  mono,
}: {
  value?: string;
  onChange: (v: string | undefined) => void;
  label: string;
  mono?: boolean;
}) {
  const [text, setText] = useState(value ?? "");
  useEffect(() => setText(value ?? ""), [value]);
  const apply = () => text.trim() !== (value ?? "") && onChange(text.trim() || undefined);
  return (
    <Input
      size="sm"
      mono={mono}
      aria-label={label}
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={apply}
      onKeyDown={(e) => e.key === "Enter" && apply()}
    />
  );
}
