// The building blocks of a console page: header, breadcrumbs, toolbar,
// description lists and properties.
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon } from "./icon.tsx";
import { Truncate } from "./tooltip.tsx";

/** The header of a page: its title, a description, badges and the main actions. */
export function PageHeader({
  title,
  description,
  badges,
  actions,
  breadcrumbs,
  avatar,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  badges?: ReactNode;
  actions?: ReactNode;
  breadcrumbs?: ReactNode;
  avatar?: ReactNode;
  className?: string;
}) {
  return (
    <header className={cx("flex flex-col gap-3 px-6 pt-6 pb-5", className)}>
      {breadcrumbs}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 items-center gap-3.5">
          {avatar}
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex min-w-0 flex-wrap items-center gap-2.5">
              <h1 className="min-w-0 text-title-1 text-fg">
                <Truncate className="block">{title}</Truncate>
              </h1>
              {badges}
            </div>
            {description && <p className="text-callout text-fg-muted">{description}</p>}
          </div>
        </div>
        {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      </div>
    </header>
  );
}

/** A trail of links to the parents of a page; the last item is the page. */
export function Breadcrumbs({ items }: { items: readonly ReactNode[] }) {
  return (
    <nav aria-label="Breadcrumb">
      <ol className="flex items-center gap-1 text-callout text-fg-muted">
        {items.map((item, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: breadcrumbs are positional
          <li key={i} className="flex items-center gap-1">
            {i > 0 && <Icon name="chevronRight" size={12} className="text-fg-subtle" />}
            <span className={cx(i === items.length - 1 ? "text-fg" : "hover:text-fg [&_a]:hover:text-fg")}>{item}</span>
          </li>
        ))}
      </ol>
    </nav>
  );
}

/** The bar above a list: search and filters at the start, actions at the end. */
export function Toolbar({
  children,
  actions,
  className,
}: {
  children?: ReactNode;
  actions?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cx("flex flex-wrap items-center justify-between gap-2 px-6 pb-3", className)}>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">{children}</div>
      {actions && <div className="flex items-center gap-2">{actions}</div>}
    </div>
  );
}

/** A list of labelled values, in one or two columns. */
export function DescriptionList({
  items,
  columns = 1,
  className,
}: {
  items: readonly ({ label: ReactNode; value: ReactNode; hidden?: boolean } | false | null | undefined)[];
  columns?: 1 | 2 | 3;
  className?: string;
}) {
  return (
    <dl
      className={cx(
        "grid gap-x-8 gap-y-3.5",
        columns === 2 && "sm:grid-cols-2",
        columns === 3 && "sm:grid-cols-2 lg:grid-cols-3",
        className,
      )}
    >
      {items.map((item, i) =>
        item && !item.hidden ? (
          // biome-ignore lint/suspicious/noArrayIndexKey: items are positional
          <div key={i} className="flex min-w-0 flex-col gap-0.5">
            <dt className="text-caption text-fg-muted">{item.label}</dt>
            <dd className="min-w-0 break-words text-body text-fg">{item.value ?? "—"}</dd>
          </div>
        ) : null,
      )}
    </dl>
  );
}

/** A keyboard shortcut. */
export function Kbd({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <kbd
      className={cx(
        "inline-flex h-5 min-w-5 items-center justify-center rounded-xs border border-border bg-surface-raised px-1 font-sans text-caption text-fg-muted shadow-sm",
        className,
      )}
    >
      {children}
    </kbd>
  );
}

/** A monospaced value: a code, an ID, a key. */
export function Code({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <code className={cx("rounded-xs bg-fill px-1 py-0.5 font-mono text-[0.9em] text-fg", className)}>{children}</code>
  );
}
