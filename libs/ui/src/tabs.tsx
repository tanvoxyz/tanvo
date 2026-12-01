// Tabs: underlined for page sections, segmented for small choices.
import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import type { ReactElement, ReactNode } from "react";
import { cx } from "./cx.tsx";

/** A tab of a tab bar. */
export type Tab<V extends string> = {
  value: V;
  label: ReactNode;
  /** A count shown after the label. */
  count?: ReactNode;
  /** Renders the tab as this element, such as a router link. */
  render?: ReactElement;
};

/** An underlined tab bar; the panels are the children, or the routes under it. */
export function Tabs<V extends string>({
  tabs,
  value,
  onValueChange,
  children,
  className,
}: {
  tabs: readonly Tab<V>[];
  value: V;
  onValueChange?: (value: V) => void;
  children?: ReactNode;
  className?: string;
}) {
  return (
    <BaseTabs.Root value={value} onValueChange={(v) => onValueChange?.(v as V)} className={className}>
      <BaseTabs.List className="relative flex gap-5 border-b border-divider">
        {tabs.map((tab) => (
          <BaseTabs.Tab
            key={tab.value}
            value={tab.value}
            render={tab.render}
            className="flex h-10 items-center gap-1.5 text-body font-medium text-fg-muted outline-none hover:text-fg data-active:text-fg focus-visible:text-accent-fg"
          >
            {tab.label}
            {tab.count != null && (
              <span className="rounded-full bg-fill px-1.5 text-caption text-fg-muted tabular">{tab.count}</span>
            )}
          </BaseTabs.Tab>
        ))}
        <BaseTabs.Indicator className="absolute bottom-[-1px] left-(--active-tab-left) h-0.5 w-(--active-tab-width) rounded-full bg-fg transition-[left,width] duration-200 ease-standard" />
      </BaseTabs.List>
      {children}
    </BaseTabs.Root>
  );
}

/** The panel of a tab. */
export function TabPanel({ value, children, className }: { value: string; children: ReactNode; className?: string }) {
  return (
    <BaseTabs.Panel value={value} className={cx("pt-5 outline-none", className)}>
      {children}
    </BaseTabs.Panel>
  );
}

/** A segmented control choosing one of a few values. */
export function Segmented<V extends string>({
  options,
  value,
  onValueChange,
  size = "md",
  className,
  "aria-label": ariaLabel,
}: {
  options: readonly { value: V; label: ReactNode; "aria-label"?: string }[];
  value: V;
  onValueChange: (value: V) => void;
  size?: "sm" | "md";
  className?: string;
  "aria-label"?: string;
}) {
  return (
    <ToggleGroup
      value={[value]}
      onValueChange={(v) => v[0] && onValueChange(v[0] as V)}
      aria-label={ariaLabel}
      className={cx(
        "inline-flex items-center gap-0.5 rounded-md bg-fill p-0.5",
        size === "sm" ? "h-control-small" : "h-control",
        className,
      )}
    >
      {options.map((o) => (
        <Toggle
          key={o.value}
          value={o.value}
          aria-label={o["aria-label"]}
          className={cx(
            "flex h-full items-center justify-center gap-1.5 rounded-sm px-2.5 font-medium text-fg-muted transition-colors hover:text-fg",
            "data-pressed:bg-surface-raised data-pressed:text-fg data-pressed:shadow-sm",
            size === "sm" ? "text-caption" : "text-callout",
          )}
        >
          {o.label}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}
