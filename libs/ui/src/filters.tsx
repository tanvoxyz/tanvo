// The filters of a list: a button opening a popover of fields, and the
// active filters as removable chips beside it.
import type { ReactNode } from "react";
import { Button } from "./button.tsx";
import { useT } from "./i18n.tsx";
import { Icon } from "./icon.tsx";
import { Input } from "./input.tsx";
import { Popover } from "./popover.tsx";
import { Truncate } from "./tooltip.tsx";

/** The Filters button, counting the active filters, and the popover of their fields. */
export function FilterPopover({
  count,
  onClear,
  children,
  label,
}: {
  /** The active filters. */
  count: number;
  /** Clears every filter; offered while one is active. */
  onClear: () => void;
  /** The fields of the filters. */
  children: ReactNode;
  /** The button's label; Filters by default. */
  label?: string;
}) {
  const t = useT();
  const text = label ?? t("common.filters");
  return (
    <Popover
      title={text}
      className="max-h-[min(36rem,var(--available-height))] w-80 overflow-y-auto"
      trigger={
        <Button size="sm" icon="filter">
          {text}
          {count > 0 && <span className="rounded-full bg-fill px-1.5 text-caption text-fg-muted tabular">{count}</span>}
        </Button>
      }
    >
      <div className="flex flex-col gap-3">
        {children}
        {count > 0 && (
          <div className="flex justify-end border-divider border-t pt-3">
            <Button size="sm" variant="ghost" onClick={onClear}>
              {t("common.clearFilters")}
            </Button>
          </div>
        )}
      </div>
    </Popover>
  );
}

/** An active filter, its name and value, with a button removing it. */
export function FilterChip({ label, value, onRemove }: { label: string; value: ReactNode; onRemove: () => void }) {
  const t = useT();
  return (
    <span className="inline-flex h-control-small max-w-full items-center gap-1 rounded-full border border-border bg-surface-raised pr-1 pl-2.5 text-caption shadow-sm">
      <span className="shrink-0 text-fg-muted">{label}</span>
      <Truncate className="max-w-48 font-medium text-fg">{value}</Truncate>
      <button
        type="button"
        onClick={onRemove}
        aria-label={t("common.removeFilter", { name: label })}
        className="flex size-5 shrink-0 items-center justify-center rounded-full text-fg-subtle hover:bg-fill hover:text-fg"
      >
        <Icon name="close" size={12} />
      </button>
    </span>
  );
}

/** A range of two values, either of which may be missing. */
export type Range = { from?: string; to?: string };

/** Two inputs for the bounds of a range of dates or numbers, both inclusive. */
export function RangeInput({
  type,
  value,
  onChange,
  label,
}: {
  type: "date" | "number";
  value: Range;
  onChange: (value: Range) => void;
  /** The name of what the range bounds, for the inputs' accessible names. */
  label: string;
}) {
  const t = useT();
  const from = type === "date" ? t("common.from") : t("common.min");
  const to = type === "date" ? t("common.to") : t("common.max");
  return (
    <div className="flex items-center gap-1.5">
      <Input
        size="sm"
        type={type}
        inputMode={type === "number" ? "decimal" : undefined}
        placeholder={type === "number" ? from : undefined}
        aria-label={`${label}: ${from}`}
        value={value.from ?? ""}
        max={type === "date" ? value.to : undefined}
        onChange={(e) => onChange({ ...value, from: e.target.value || undefined })}
      />
      <Icon name="arrowRight" size={12} className="shrink-0 text-fg-subtle" />
      <Input
        size="sm"
        type={type}
        inputMode={type === "number" ? "decimal" : undefined}
        placeholder={type === "number" ? to : undefined}
        aria-label={`${label}: ${to}`}
        value={value.to ?? ""}
        min={type === "date" ? value.from : undefined}
        onChange={(e) => onChange({ ...value, to: e.target.value || undefined })}
      />
    </div>
  );
}
