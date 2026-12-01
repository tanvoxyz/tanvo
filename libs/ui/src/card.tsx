// Cards, sections and statistics.
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon } from "./icon.tsx";
import { LoadingValue } from "./loader.tsx";

/** A bordered surface. */
export function Card({
  className,
  children,
  padded = true,
}: {
  className?: string;
  children: ReactNode;
  padded?: boolean;
}) {
  return (
    <div className={cx("rounded-lg border border-border bg-surface-raised shadow-sm", padded && "p-6", className)}>
      {children}
    </div>
  );
}

/** A titled section of a page, its actions at the end of the title row. */
export function Section({
  title,
  description,
  actions,
  children,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cx("flex flex-col gap-3", className)}>
      <div className="flex items-end justify-between gap-4">
        <div className="flex flex-col gap-0.5">
          <h2 className="text-headline text-fg">{title}</h2>
          {description && <p className="text-callout text-fg-muted">{description}</p>}
        </div>
        {actions && <div className="flex items-center gap-2">{actions}</div>}
      </div>
      {children}
    </section>
  );
}

/** A key figure: a label, a value and a change. */
export function Stat({
  label,
  value,
  change,
  hint,
  loading,
  className,
}: {
  label: ReactNode;
  value: ReactNode;
  /** A relative change: positive is up and green, negative down and red. */
  change?: { value: number; label: ReactNode; invert?: boolean };
  hint?: ReactNode;
  loading?: boolean;
  className?: string;
}) {
  const up = change && change.value >= 0;
  const good = change && (change.invert ? !up : up);
  return (
    <Card className={cx("flex flex-col gap-2", className)}>
      <span className="text-callout font-medium text-fg-muted">{label}</span>
      {loading ? (
        <LoadingValue className="text-display" />
      ) : (
        <span className="text-display text-fg tabular">{value}</span>
      )}
      {(change || hint) && !loading && (
        <span className="flex items-center gap-2 text-caption text-fg-muted">
          {change && (
            <span
              className={cx(
                "inline-flex items-center gap-0.5 font-medium",
                good ? "text-success-fg" : "text-danger-fg",
              )}
            >
              <Icon name={up ? "trendUp" : "trendDown"} size={12} />
              {change.label}
            </span>
          )}
          {hint}
        </span>
      )}
    </Card>
  );
}
