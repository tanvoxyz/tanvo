// The frame of the console: a sidebar of navigation, a top bar and the page.
import type { ReactElement, ReactNode } from "react";
import { cloneElement } from "react";
import { cx } from "./cx.tsx";
import { Icon, type IconName } from "./icon.tsx";
import { Tooltip } from "./tooltip.tsx";

/**
 * The console frame: the sidebar at the start, the page beside it and a
 * panel under both. On phones the sidebar is a drawer over the page,
 * shown while drawerOpen; onDrawerClose closes it.
 */
export function Shell({
  sidebar,
  children,
  collapsed,
  panel,
  aside,
  drawerOpen = false,
  onDrawerClose,
  drawerLabel,
}: {
  sidebar: ReactNode;
  children: ReactNode;
  collapsed?: boolean;
  panel?: ReactNode;
  /** A panel at the end of the page, beside it, such as the assistant. */
  aside?: ReactNode;
  drawerOpen?: boolean;
  onDrawerClose?: () => void;
  /** The accessible name of the backdrop closing the drawer. */
  drawerLabel?: string;
}) {
  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-canvas">
      <div className="relative flex min-h-0 flex-1">
        <button
          type="button"
          tabIndex={-1}
          aria-label={drawerLabel}
          onClick={onDrawerClose}
          className={cx(
            "fixed inset-0 z-40 bg-scrim transition-opacity duration-200 md:hidden",
            drawerOpen ? "opacity-100" : "pointer-events-none opacity-0",
          )}
        />
        <aside
          data-collapsed={collapsed || undefined}
          className={cx(
            "group/sidebar flex shrink-0 flex-col border-r border-border bg-sidebar",
            // Phones: a drawer sliding in over the page.
            "max-md:fixed max-md:inset-y-0 max-md:left-0 max-md:z-50 max-md:w-sidebar max-md:shadow-lg max-md:transition-[translate,visibility] max-md:duration-200 max-md:ease-standard",
            drawerOpen ? "max-md:translate-x-0" : "max-md:invisible max-md:-translate-x-full",
            // Wider: a column, collapsible to a rail of icons.
            "md:transition-[width] md:duration-200 md:ease-standard",
            collapsed ? "md:w-sidebar-collapsed" : "md:w-sidebar",
          )}
        >
          {sidebar}
        </aside>
        <div className="flex min-w-0 flex-1 flex-col bg-background">{children}</div>
        {aside}
      </div>
      {panel}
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
  "flex h-8.5 items-center gap-2.5 rounded-md px-2.5 text-left text-body font-medium text-fg-muted transition-colors outline-none",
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

/** The toggle of the sidebar: it collapses it, or on phones opens its drawer (expanded). */
export function SidebarToggle({
  onClick,
  label,
  expanded,
}: {
  onClick: () => void;
  label: string;
  expanded?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      aria-expanded={expanded}
      className="flex size-8 items-center justify-center rounded-md text-fg-muted hover:bg-fill hover:text-fg"
    >
      <Icon name="sidebar" size={18} />
    </button>
  );
}
