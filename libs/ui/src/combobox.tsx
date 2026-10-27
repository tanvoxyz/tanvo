// A searchable select, over a fixed list or the results of a search.
import { Combobox as BaseCombobox } from "@base-ui/react/combobox";
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon } from "./icon.tsx";
import { controlClass } from "./input.tsx";
import { itemClass, popupClass } from "./popup.tsx";
import { Spinner } from "./spinner.tsx";

/** An item of a combobox. */
export type ComboboxItem = { value: string; label: string; hint?: ReactNode };

export type ComboboxProps = {
  items: readonly ComboboxItem[];
  value?: ComboboxItem | null;
  onValueChange?: (item: ComboboxItem | null) => void;
  /** Called with the typed text: for a search on the server. Without it, items are filtered locally. */
  onInputValueChange?: (text: string) => void;
  loading?: boolean;
  placeholder?: string;
  disabled?: boolean;
  className?: string;
  id?: string;
  "aria-label"?: string;
};

/** A combobox choosing one item. */
export function Combobox({
  items,
  value,
  onValueChange,
  onInputValueChange,
  loading,
  placeholder,
  disabled,
  className,
  id,
  "aria-label": ariaLabel,
}: ComboboxProps) {
  const t = useT();
  return (
    <BaseCombobox.Root
      items={items as ComboboxItem[]}
      value={value ?? null}
      onValueChange={(v) => onValueChange?.((v as ComboboxItem | null) ?? null)}
      onInputValueChange={onInputValueChange ? (text) => onInputValueChange(text) : undefined}
      filter={onInputValueChange ? null : undefined}
      itemToStringLabel={(i: ComboboxItem) => i.label}
      isItemEqualToValue={(a: ComboboxItem, b: ComboboxItem) => a.value === b.value}
      disabled={disabled}
    >
      <BaseCombobox.InputGroup className={cx(controlClass, "flex h-control items-center gap-1 pr-1 pl-3", className)}>
        <BaseCombobox.Input
          id={id}
          aria-label={ariaLabel}
          placeholder={placeholder}
          // Enter picks the highlighted item; it never submits the form around the combobox.
          onKeyDown={(e) => {
            if (e.key === "Enter") e.preventDefault();
          }}
          className="h-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-fg-subtle"
        />
        {loading && <Spinner size={14} className="text-fg-subtle" />}
        <BaseCombobox.Trigger
          aria-label={t("common.showOptions")}
          className="flex size-7 items-center justify-center rounded-sm text-fg-subtle hover:bg-fill"
        >
          <Icon name="chevronUpDown" size={14} />
        </BaseCombobox.Trigger>
      </BaseCombobox.InputGroup>
      <BaseCombobox.Portal>
        <BaseCombobox.Positioner sideOffset={4} className="z-50 outline-none">
          <BaseCombobox.Popup
            className={cx(
              popupClass,
              "max-h-[min(var(--available-height),20rem)] w-(--anchor-width) overflow-y-auto p-1",
            )}
          >
            <BaseCombobox.Empty className="px-2 py-3 text-center text-callout text-fg-muted empty:hidden">
              {t("common.noResults")}
            </BaseCombobox.Empty>
            <BaseCombobox.List>
              {(item: ComboboxItem) => (
                <BaseCombobox.Item key={item.value} value={item} className={cx(itemClass, "pr-2")}>
                  <BaseCombobox.ItemIndicator className="w-4">
                    <Icon name="check" size={14} className="text-accent-fg" />
                  </BaseCombobox.ItemIndicator>
                  <span className="flex-1 truncate">{item.label}</span>
                  {item.hint && <span className="text-caption text-fg-subtle">{item.hint}</span>}
                </BaseCombobox.Item>
              )}
            </BaseCombobox.List>
          </BaseCombobox.Popup>
        </BaseCombobox.Positioner>
      </BaseCombobox.Portal>
    </BaseCombobox.Root>
  );
}
