// A JSON document shown in a log or event: indented, scrollable, copyable.
import { CopyButton } from "@tanvo/ui/copy";
import { cx } from "@tanvo/ui/cx";
import { useT } from "@tanvo/ui/i18n";
import type { ReactNode } from "react";

/** The text of a JSON value: indented; bytes are decoded, and kept as text when they are not JSON. */
export function jsonText(value: unknown): string {
  if (value instanceof Uint8Array) {
    const s = new TextDecoder().decode(value);
    try {
      return JSON.stringify(JSON.parse(s), null, 2);
    } catch {
      return s;
    }
  }
  if (typeof value === "string") {
    try {
      return JSON.stringify(JSON.parse(value), null, 2);
    } catch {
      return value;
    }
  }
  return JSON.stringify(value ?? null, null, 2);
}

const empty = (v: unknown) =>
  v == null ||
  (v instanceof Uint8Array && v.length === 0) ||
  (typeof v === "object" && !(v instanceof Uint8Array) && Object.keys(v as object).length === 0) ||
  v === "";

/** A JSON document with a title and a copy button; a placeholder when it is empty. */
export function JsonView({
  title,
  value,
  className,
  maxHeight = "24rem",
}: {
  title?: ReactNode;
  value: unknown;
  className?: string;
  maxHeight?: string;
}) {
  const t = useT();
  const text = empty(value) ? "" : jsonText(value);
  return (
    <div className={cx("flex min-w-0 flex-col gap-1.5", className)}>
      {(title || text) && (
        <div className="flex items-center justify-between gap-2">
          <span className="text-callout font-medium text-fg">{title}</span>
          {text && <CopyButton value={text} />}
        </div>
      )}
      {text ? (
        <pre
          className="overflow-auto rounded-md border border-border bg-fill-subtle p-3 font-mono text-caption leading-relaxed text-fg"
          style={{ maxHeight }}
        >
          {text}
        </pre>
      ) : (
        <span className="rounded-md border border-dashed border-border px-3 py-2 text-caption text-fg-subtle">
          {t("developers.noContent")}
        </span>
      )}
    </div>
  );
}
