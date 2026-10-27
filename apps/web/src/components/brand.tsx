// The Tanvo brand: the mark and the wordmark.
import { cx } from "@tanvo/ui/cx";

/** The mark: a jade square with a T between two bars. */
export function Mark({ size = 28, className }: { size?: number; className?: string }) {
  return (
    <svg viewBox="0 0 64 64" width={size} height={size} className={cx("shrink-0", className)} aria-hidden>
      <defs>
        <linearGradient id="tanvo-mark" x1="0" y1="0" x2="64" y2="64" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#33C79E" />
          <stop offset="1" stopColor="#0B6F57" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill="url(#tanvo-mark)" />
      <path
        d="M16 17a3 3 0 0 1 3-3h26a3 3 0 0 1 3 3v4a3 3 0 0 1-3 3H37v23a3 3 0 0 1-3 3h-4a3 3 0 0 1-3-3V24h-8a3 3 0 0 1-3-3v-4Z"
        fill="#fff"
      />
      <rect x="40" y="31" width="8" height="19" rx="3" fill="#fff" fillOpacity="0.55" />
      <rect x="16" y="39" width="8" height="11" rx="3" fill="#fff" fillOpacity="0.55" />
    </svg>
  );
}

/** The mark and the name. */
export function Logo({ className }: { className?: string }) {
  return (
    <span className={cx("inline-flex items-center gap-2", className)}>
      <Mark />
      <span className="text-title-3 font-semibold tracking-tight text-fg">Tanvo</span>
    </span>
  );
}
