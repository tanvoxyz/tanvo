// Amounts, numbers and dates in the locale of the user.
import { cx } from "./cx.tsx";
import { useFormat } from "./i18n.tsx";
import { Tooltip } from "./tooltip.tsx";

/** An amount of a decimal string in its currency, in tabular figures. */
export function Money({
  amount,
  currency,
  compact,
  className,
  signed,
}: {
  amount: string | number | undefined;
  currency: string;
  compact?: boolean;
  className?: string;
  /** Shows a + before positive amounts. */
  signed?: boolean;
}) {
  const f = useFormat();
  if (amount === undefined || amount === "") return <span className="text-fg-subtle">—</span>;
  const text = f.money(amount, currency, { compact });
  const plus = signed && !String(amount).startsWith("-") && Number(amount) !== 0 ? "+" : "";
  return <span className={cx("tabular whitespace-nowrap", className)}>{plus + text}</span>;
}

/** A date, with its time in a tooltip. */
export function DateTime({
  value,
  time,
  relative,
  className,
}: {
  value: Date | string | undefined;
  /** Shows the time too. */
  time?: boolean;
  /** Shows the time from now, the date in a tooltip. */
  relative?: boolean;
  className?: string;
}) {
  const f = useFormat();
  if (!value) return <span className="text-fg-subtle">—</span>;
  if (typeof value === "string") return <span className={cx("whitespace-nowrap", className)}>{f.date(value)}</span>;
  const shown = relative ? f.relative(value) : time ? f.dateTime(value) : f.date(value);
  return (
    <Tooltip content={f.dateTime(value)}>
      <time dateTime={value.toISOString()} className={cx("whitespace-nowrap", className)}>
        {shown}
      </time>
    </Tooltip>
  );
}
