// Dropdown menus of actions.
import { Menu as BaseMenu } from "@base-ui/react/menu";
import type { ReactElement, ReactNode } from "react";
import { cx } from "./cx.tsx";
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

/** A menu opened by its trigger. */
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
            {items.filter(Boolean).map((e, i) => {
              const entry = e as MenuEntry;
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
