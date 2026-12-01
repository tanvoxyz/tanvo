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
        "flex flex-col items-center justify-center text-center",
        compact ? "gap-3 px-6 py-10" : "gap-4 px-6 py-24",
        className,
      )}
    >
      <span className="relative flex items-center justify-center">
        {!compact && <span aria-hidden className="absolute size-24 rounded-full bg-accent-subtle opacity-60" />}
        <span
          className={cx(
            "relative flex items-center justify-center rounded-lg border border-border bg-surface-raised text-accent-fg shadow-sm",
            compact ? "size-10" : "size-14",
          )}
        >
          <Icon name={icon} size={compact ? 18 : 24} />
        </span>
      </span>
      <div className="flex max-w-md flex-col gap-1.5">
        <h3 className={cx("text-fg", compact ? "text-headline" : "text-title-3")}>{title}</h3>
        {description && <p className={cx("text-fg-muted", compact ? "text-callout" : "text-body")}>{description}</p>}
      </div>
      {actions && <div className="mt-2 flex items-center gap-2">{actions}</div>}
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
