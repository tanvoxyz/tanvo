// Badges: statuses and labels.
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";

export type Tone = "neutral" | "accent" | "success" | "warning" | "danger" | "info" | "violet";

const tones: Record<Tone, string> = {
  neutral: "bg-fill text-fg-muted ring-border",
  accent: "bg-accent-subtle text-accent-fg ring-accent-fg/15",
  success: "bg-success-subtle text-success-fg ring-success-fg/15",
  warning: "bg-warning-subtle text-warning-fg ring-warning-fg/15",
  danger: "bg-danger-subtle text-danger-fg ring-danger-fg/15",
  info: "bg-info-subtle text-info-fg ring-info-fg/15",
  violet: "bg-violet-subtle text-violet-fg ring-violet-fg/15",
};

const dots: Record<Tone, string> = {
  neutral: "bg-fg-subtle",
  accent: "bg-accent",
  success: "bg-success",
  warning: "bg-warning",
  danger: "bg-danger",
  info: "bg-info",
  violet: "bg-violet",
};

/** A small label in a tone; with dot, a status. */
export function Badge({
  tone = "neutral",
  dot,
  children,
  className,
}: {
  tone?: Tone;
  dot?: boolean;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      className={cx(
        "inline-flex h-5.5 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-sm px-2 text-caption font-medium ring-1 ring-inset",
        tones[tone],
        className,
      )}
    >
      {dot && <span className={cx("size-1.5 rounded-full", dots[tone])} />}
      {children}
    </span>
  );
}
