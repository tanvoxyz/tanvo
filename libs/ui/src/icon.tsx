// Icons of libs/design (Phosphor), drawn from their path data.
import { type IconName, type IconWeight, icons, iconViewBox } from "@tanvo/design/icons";
import { cx } from "./cx.tsx";

export type { IconName };

/** An icon in the current text color, 16 px unless sized. */
export function Icon({
  name,
  weight = "regular",
  size = 16,
  className,
  label,
}: {
  name: IconName;
  weight?: IconWeight;
  size?: number;
  className?: string;
  /** The accessible name; without it the icon is decorative. */
  label?: string;
}) {
  return (
    <svg
      viewBox={`0 0 ${iconViewBox} ${iconViewBox}`}
      width={size}
      height={size}
      fill="currentColor"
      className={cx("shrink-0", className)}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    >
      {icons[name][weight].map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}
