// A select of a fixed list of options.
import { Select as BaseSelect } from "@base-ui/react/select";
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon } from "./icon.tsx";
import { controlClass } from "./input.tsx";
import { itemClass, popupClass } from "./popup.tsx";

/** An option of a select. */
export type Option<V extends string = string> = {
  value: V;
  label: ReactNode;
  /** A second line or trailing hint. */
  hint?: ReactNode;
  disabled?: boolean;
};

export type SelectProps<V extends string> = {
  options: readonly Option<V>[];
  value?: V | null;
  defaultValue?: V | null;
  onValueChange?: (value: V) => void;
  placeholder?: ReactNode;
  disabled?: boolean;
  name?: string;
  size?: "sm" | "md";
  className?: string;
  id?: string;
  "aria-label"?: string;
};

/** A select; inside a Field it takes the field's label. */
export function Select<V extends string>({
  options,
  value,
  defaultValue,
  onValueChange,
  placeholder,
  disabled,
  name,
  size = "md",
  className,
  id,
  "aria-label": ariaLabel,
}: SelectProps<V>) {
  const items = options.map((o) => ({ value: o.value, label: o.label }));
  return (
    <BaseSelect.Root
      items={items}
      value={value}
      defaultValue={defaultValue}
      onValueChange={(v) => v != null && onValueChange?.(v as V)}
      disabled={disabled}
      name={name}
    >
      <BaseSelect.Trigger
        id={id}
        aria-label={ariaLabel}
        className={cx(
          controlClass,
          size === "sm" ? "h-control-small text-callout" : "h-control",
          "flex cursor-default items-center justify-between gap-2 px-3 text-left focus:outline-none data-popup-open:border-accent",
          className,
        )}
      >
        <BaseSelect.Value className="truncate data-placeholder:text-fg-subtle" placeholder={placeholder} />
        <BaseSelect.Icon>
          <Icon name="chevronUpDown" size={14} className="text-fg-subtle" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner sideOffset={4} alignItemWithTrigger={false} className="z-50 outline-none">
          <BaseSelect.Popup
            className={cx(popupClass, "max-h-(--available-height) min-w-(--anchor-width) overflow-y-auto p-1")}
          >
            <BaseSelect.List>
              {options.map((o) => (
                <BaseSelect.Item key={o.value} value={o.value} disabled={o.disabled} className={cx(itemClass, "pr-8")}>
                  <BaseSelect.ItemIndicator className="w-4">
                    <Icon name="check" size={14} className="text-accent-fg" />
                  </BaseSelect.ItemIndicator>
                  <BaseSelect.ItemText className="flex-1 truncate">{o.label}</BaseSelect.ItemText>
                  {o.hint && <span className="text-caption text-fg-subtle">{o.hint}</span>}
                </BaseSelect.Item>
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );
}
