// Loading indicators: the blueprint of the Tanvo mark, a hatched T and
// its two bars among dashed construction circles that turn, over
// "Loading" and three dots appearing in turn; and the dots alone for a
// value loading inside text. Both appear only after 300 ms, fading in, so
// that content arriving sooner never shows them.
import { useId } from "react";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";

// The construction circles: center, radius, turn period (s) and direction.
const circles = [
  { cx: 104, cy: 66, r: 38, period: 22, reverse: false },
  { cx: 152, cy: 90, r: 28, period: 16, reverse: true },
  { cx: 84, cy: 102, r: 22, period: 26, reverse: false },
  { cx: 126, cy: 50, r: 14, period: 12, reverse: true },
] as const;

const turning = (period: number, reverse: boolean) => ({
  transformBox: "fill-box" as const,
  transformOrigin: "center",
  animation: `tanvo-turn ${period}s linear infinite${reverse ? " reverse" : ""}`,
});

const rising = (delay: number) => ({
  transformBox: "fill-box" as const,
  transformOrigin: "bottom",
  animation: `tanvo-rise 1.4s ease-in-out ${delay}s infinite`,
});

/** Three dots appearing in turn: a value loading inside text. */
export function LoadingDots({ className }: { className?: string }) {
  return (
    <span aria-hidden className={cx("inline-flex", className)}>
      {[0, 0.2, 0.4].map((delay) => (
        <span key={delay} style={{ animation: `tanvo-dot 1.4s ${delay}s infinite` }}>
          .
        </span>
      ))}
    </span>
  );
}

/** A value being loaded, in the place of the value. */
export function LoadingValue({ className }: { className?: string }) {
  const t = useT();
  return (
    <span role="status" aria-label={t("common.loading")} className={cx("loading-appear text-fg-subtle", className)}>
      <LoadingDots />
    </span>
  );
}

/**
 * Content being loaded: the blueprint of the mark over "Loading…",
 * centered in the space className gives it; compact for a small space.
 */
export function Loader({ className, compact }: { className?: string; compact?: boolean }) {
  const t = useT();
  const hatch = useId();
  return (
    <div
      role="status"
      aria-label={t("common.loading")}
      className={cx("loading-appear flex flex-col items-center justify-center gap-1 py-6", className)}
    >
      <svg viewBox="0 0 240 150" className={cx("h-auto shrink-0", compact ? "w-36" : "w-56")} aria-hidden fill="none">
        <defs>
          <pattern
            id={hatch}
            className="text-accent"
            width="4"
            height="4"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(45)"
          >
            <line x1="0" y1="0" x2="0" y2="4" stroke="currentColor" strokeWidth="1" strokeOpacity="0.55" />
          </pattern>
        </defs>
        <g className="text-fg-subtle" stroke="currentColor" strokeWidth="0.8" strokeDasharray="2 3">
          <line x1="10" y1="96" x2="230" y2="96" />
          <line x1="150" y1="8" x2="96" y2="146" />
          {circles.map((c) => (
            <circle key={c.r} cx={c.cx} cy={c.cy} r={c.r} style={turning(c.period, c.reverse)} />
          ))}
        </g>
        <g
          className="text-accent"
          stroke="currentColor"
          strokeWidth="0.8"
          fill={`url(#${hatch})`}
          transform="translate(120 76) scale(1.55) translate(-32 -32)"
        >
          <path d="M16 17a3 3 0 0 1 3-3h26a3 3 0 0 1 3 3v4a3 3 0 0 1-3 3H37v23a3 3 0 0 1-3 3h-4a3 3 0 0 1-3-3V24h-8a3 3 0 0 1-3-3v-4Z" />
          <rect x="40" y="31" width="8" height="19" rx="3" style={rising(0)} />
          <rect x="16" y="39" width="8" height="11" rx="3" style={rising(0.3)} />
        </g>
      </svg>
      <span aria-hidden className="text-callout tracking-wide text-fg-muted">
        {t("common.loadingText")}
        <LoadingDots />
      </span>
    </div>
  );
}
