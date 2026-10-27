// Empty states and error states.
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon, type IconName } from "./icon.tsx";

/** What a page or list shows with nothing in it: what it is for and how to start. */
export function EmptyState({
  icon = "sparkle",
  title,
  description,
  actions,
  className,
  compact,
}: {
  icon?: IconName;
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  className?: string;
  compact?: boolean;
}) {
  return (
    <div
      className={cx(
        "flex flex-col items-center justify-center gap-3 text-center",
        compact ? "px-6 py-10" : "px-6 py-20",
        className,
      )}
    >
      <span className="flex size-11 items-center justify-center rounded-lg border border-border bg-surface text-fg-muted shadow-sm">
        <Icon name={icon} size={20} />
      </span>
      <div className="flex max-w-sm flex-col gap-1">
        <h3 className="text-headline text-fg">{title}</h3>
        {description && <p className="text-callout text-fg-muted">{description}</p>}
      </div>
      {actions && <div className="mt-1 flex items-center gap-2">{actions}</div>}
    </div>
  );
}

/** An inline notice: information, a warning or an error. */
export function Callout({
  tone = "info",
  title,
  children,
  actions,
  className,
}: {
  tone?: "info" | "warning" | "danger" | "success" | "neutral";
  title?: ReactNode;
  children?: ReactNode;
  actions?: ReactNode;
  className?: string;
}) {
  const styles = {
    info: ["bg-info-subtle text-info-fg", "info"],
    warning: ["bg-warning-subtle text-warning-fg", "warning"],
    danger: ["bg-danger-subtle text-danger-fg", "error"],
    success: ["bg-success-subtle text-success-fg", "success"],
    neutral: ["bg-fill text-fg-muted", "info"],
  } as const;
  const [cls, icon] = styles[tone];
  return (
    <div
      role={tone === "danger" ? "alert" : "status"}
      className={cx("flex gap-3 rounded-lg px-4 py-3", cls, className)}
    >
      <Icon name={icon} size={18} className="mt-px" />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 text-callout">
        {title && <span className="font-medium">{title}</span>}
        {children && <div className="text-fg-muted">{children}</div>}
      </div>
      {actions && <div className="flex shrink-0 items-start gap-2">{actions}</div>}
    </div>
  );
}
