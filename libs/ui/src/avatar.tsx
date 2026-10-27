// Avatars: initials on a color picked from the name, or an image.
import { Avatar as BaseAvatar } from "@base-ui/react/avatar";
import { cx } from "./cx.tsx";

const colors = [
  "bg-accent-subtle text-accent-fg",
  "bg-info-subtle text-info-fg",
  "bg-violet-subtle text-violet-fg",
  "bg-warning-subtle text-warning-fg",
  "bg-success-subtle text-success-fg",
  "bg-danger-subtle text-danger-fg",
];

function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  const chars = [...words[0]];
  if (words.length === 1) return chars.slice(0, 2).join("").toUpperCase();
  return (chars[0] + [...words[words.length - 1]][0]).toUpperCase();
}

function hash(s: string): number {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) | 0;
  return Math.abs(h);
}

/** An avatar of a person, a customer or an organization. */
export function Avatar({
  name,
  src,
  size = 32,
  square,
  className,
}: {
  name: string;
  src?: string;
  size?: number;
  /** Organizations and companies are square. */
  square?: boolean;
  className?: string;
}) {
  return (
    <BaseAvatar.Root
      style={{ width: size, height: size, fontSize: Math.round(size * 0.38) }}
      className={cx(
        "inline-flex shrink-0 select-none items-center justify-center overflow-hidden font-semibold",
        square ? "rounded-md" : "rounded-full",
        colors[hash(name) % colors.length],
        className,
      )}
    >
      {src && <BaseAvatar.Image src={src} alt="" className="size-full object-cover" />}
      <BaseAvatar.Fallback>{initials(name)}</BaseAvatar.Fallback>
    </BaseAvatar.Root>
  );
}
