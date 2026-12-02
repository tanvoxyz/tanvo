// Dropdown menus of actions.
import { Menu as BaseMenu } from "@base-ui/react/menu";
import type { ReactElement, ReactNode } from "react";
import { Button } from "./button.tsx";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon, type IconName } from "./icon.tsx";
import { groupLabelClass, itemClass, popupClass, separatorClass } from "./popup.tsx";

/** An entry of a menu: an action, a link, a separator or a group label. */
export type MenuEntry =
  | {
      label: ReactNode;
      icon?: IconName;
      onClick?: () => void;
      /** Renders the item as this element, such as a router link. */
      render?: ReactElement;
      danger?: boolean;
      disabled?: boolean;
      /** A keyboard shortcut shown at the end. */
      shortcut?: string;
    }
  | "separator"
  | { group: ReactNode };

/** A menu opened by its trigger; separators only ever stand between entries. */
export function Menu({
  trigger,
  items,
  align = "end",
  className,
}: {
  /** The button opening the menu. */
  trigger: ReactElement;
  items: readonly (MenuEntry | false | null | undefined)[];
  align?: "start" | "center" | "end";
  className?: string;
}) {
  return (
    <BaseMenu.Root>
      <BaseMenu.Trigger render={trigger} />
      <BaseMenu.Portal>
        <BaseMenu.Positioner sideOffset={4} align={align} className="z-50 outline-none">
          <BaseMenu.Popup className={cx(popupClass, "min-w-48 p-1", className)}>
            {tidy(items.filter((e): e is MenuEntry => !!e)).map((entry, i) => {
              // biome-ignore lint/suspicious/noArrayIndexKey: menu entries are positional
              if (entry === "separator") return <BaseMenu.Separator key={`s${i}`} className={separatorClass} />;
              if ("group" in entry)
                return (
                  // biome-ignore lint/suspicious/noArrayIndexKey: menu entries are positional
                  <div key={`g${i}`} className={groupLabelClass}>
                    {entry.group}
                  </div>
                );
              return (
                <BaseMenu.Item
                  // biome-ignore lint/suspicious/noArrayIndexKey: menu entries are positional
                  key={i}
                  onClick={entry.onClick}
                  render={entry.render}
                  disabled={entry.disabled}
                  className={cx(itemClass, entry.danger && "text-danger-fg data-highlighted:bg-danger-subtle")}
                >
                  {entry.icon && <Icon name={entry.icon} className={entry.danger ? "" : "text-fg-muted"} />}
                  <span className="flex-1">{entry.label}</span>
                  {entry.shortcut && <span className="text-caption text-fg-subtle">{entry.shortcut}</span>}
                </BaseMenu.Item>
              );
            })}
          </BaseMenu.Popup>
        </BaseMenu.Positioner>
      </BaseMenu.Portal>
    </BaseMenu.Root>
  );
}

/**
 * The menu of actions at the end of a table row: a small button opening
 * the menu, nothing when no action applies. Its clicks stay off the row.
 */
export function RowMenu({
  items,
  children,
}: {
  items: readonly (MenuEntry | false | null | undefined)[];
  /** What the actions open, such as their dialogs: their clicks stay off the row too. */
  children?: ReactNode;
}) {
  const t = useT();
  const shown = items.filter((i): i is MenuEntry => !!i);
  if (!shown.some((i) => i !== "separator")) return null;
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: stops the row's click.
    <span onClick={(e) => e.stopPropagation()} className="inline-flex">
      <Menu trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />} items={shown} />
      {children}
    </span>
  );
}

/** Drops the separators at the ends and the repeated ones. */
export function tidy(items: readonly MenuEntry[]): MenuEntry[] {
  const out: MenuEntry[] = [];
  for (const i of items) if (i !== "separator" || (out.length > 0 && out[out.length - 1] !== "separator")) out.push(i);
  while (out[out.length - 1] === "separator") out.pop();
  return out;
}
