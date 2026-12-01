// The frame of a page of the developers panel: a scrolling area and a
// header one level below the console page's, since the panel sits under
// that page.
import { cx } from "@tanvo/ui/cx";
import type { ReactNode } from "react";

/** The scrolling area of a panel page, its content centered up to the content width. */
export function DevMain({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-content pb-10">{children}</div>
    </div>
  );
}

/** The header of a panel page: its title, a description, breadcrumbs and actions. */
export function DevHeader({
  title,
  description,
  badges,
  actions,
  breadcrumbs,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  badges?: ReactNode;
  actions?: ReactNode;
  breadcrumbs?: ReactNode;
  className?: string;
}) {
  return (
    <header className={cx("flex flex-col gap-2 px-6 pt-5 pb-4", className)}>
      {breadcrumbs}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <h2 className="truncate text-title-3 text-fg">{title}</h2>
            {badges}
          </div>
          {description && <p className="text-callout text-fg-muted">{description}</p>}
        </div>
        {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
      </div>
    </header>
  );
}
