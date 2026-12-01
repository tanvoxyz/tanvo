// The frame of the console: a sidebar of navigation, a top bar and the page.
import type { ReactElement, ReactNode } from "react";
import { cloneElement } from "react";
import { cx } from "./cx.tsx";
import { Icon, type IconName } from "./icon.tsx";
import { Tooltip } from "./tooltip.tsx";

/** The console frame: the sidebar at the start, the page beside it. */
export function Shell({
  sidebar,
  children,
  collapsed,
}: {
  sidebar: ReactNode;
  children: ReactNode;
  collapsed?: boolean;
}) {
  return (
    <div className="flex h-dvh overflow-hidden bg-canvas">
      <aside
        data-collapsed={collapsed || undefined}
        className={cx(
          "group/sidebar hidden shrink-0 flex-col border-r border-border bg-sidebar transition-[width] duration-200 ease-standard md:flex",
          collapsed ? "w-sidebar-collapsed" : "w-sidebar",
        )}
      >
        {sidebar}
      </aside>
      <div className="flex min-w-0 flex-1 flex-col bg-background">{children}</div>
    </div>
  );
}

/** A labelled group of the sidebar's navigation. */
export function NavGroup({ label, children }: { label?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-px">
      {label && (
        <div className="px-2.5 pt-4 pb-1 text-overline text-fg-subtle uppercase group-data-collapsed/sidebar:hidden">
          {label}
        </div>
      )}
      {children}
    </div>
  );
}

/** The classes of a navigation item; data-status="active" marks the current page (TanStack Router's Link sets it). */
export const navItemClass = cx(
  "flex h-8.5 items-center gap-2.5 rounded-md px-2.5 text-body font-medium text-fg-muted transition-colors outline-none",
  "hover:bg-fill hover:text-fg focus-visible:ring-2 focus-visible:ring-focus",
  "data-[status=active]:bg-surface-raised data-[status=active]:text-fg data-[status=active]:shadow-sm data-[status=active]:[&>svg]:text-accent",
  "group-data-collapsed/sidebar:justify-center group-data-collapsed/sidebar:px-0",
);

/** An item of the sidebar: link is the router link it renders as. */
export function NavItem({
  icon,
  label,
  link,
  badge,
  collapsed,
}: {
  icon: IconName;
  label: string;
  link: ReactElement<{ className?: string; children?: ReactNode }>;
  badge?: ReactNode;
  collapsed?: boolean;
}) {
  const item = cloneElement(link, {
    className: navItemClass,
    children: (
      <>
        <Icon name={icon} size={18} />
        {!collapsed && <span className="flex-1 truncate">{label}</span>}
        {!collapsed && badge}
      </>
    ),
  });
  return collapsed ? (
    <Tooltip content={label} side="right">
      {item}
    </Tooltip>
  ) : (
    item
  );
}

/** The top bar of the page area. */
export function TopBar({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div
      className={cx(
        "flex h-header shrink-0 items-center gap-3 border-b border-border bg-background/80 px-4 backdrop-blur",
        className,
      )}
    >
      {children}
    </div>
  );
}

/** The scrolling area of a page, its content centered up to the content width. */
export function Main({ children, wide, className }: { children: ReactNode; wide?: boolean; className?: string }) {
  return (
    <main id="main" className="min-h-0 flex-1 overflow-y-auto">
      <div className={cx("mx-auto w-full pb-16", wide ? "" : "max-w-content", className)}>{children}</div>
    </main>
  );
}

/** A collapse toggle of the sidebar. */
export function SidebarToggle({ onClick, label }: { onClick: () => void; label: string }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      className="flex size-8 items-center justify-center rounded-md text-fg-muted hover:bg-fill hover:text-fg"
    >
      <Icon name="sidebar" size={18} />
    </button>
  );
}
