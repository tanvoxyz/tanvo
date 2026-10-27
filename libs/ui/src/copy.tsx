// Copying values to the clipboard.
import { useState } from "react";
import { Button } from "./button.tsx";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon } from "./icon.tsx";
import { Tooltip } from "./tooltip.tsx";

/** A small button copying value. */
export function CopyButton({ value, className }: { value: string; className?: string }) {
  const t = useT();
  const [done, setDone] = useState(false);
  return (
    <Tooltip content={done ? t("common.copied") : t("common.copy")}>
      <Button
        variant="ghost"
        size="sm"
        icon={done ? "check" : "copy"}
        aria-label={t("common.copy")}
        className={className}
        onClick={async (e) => {
          e.stopPropagation();
          await navigator.clipboard.writeText(value);
          setDone(true);
          setTimeout(() => setDone(false), 1500);
        }}
      />
    </Tooltip>
  );
}

/** A monospaced value with a copy button: IDs, codes, keys. */
export function CopyValue({ value, display, className }: { value: string; display?: string; className?: string }) {
  return (
    <span className={cx("inline-flex min-w-0 items-center gap-1", className)}>
      <span className="truncate font-mono text-callout text-fg">{display ?? value}</span>
      <CopyButton value={value} className="-my-1 size-6" />
    </span>
  );
}

/** A secret shown once: masked until revealed, with a copy button. */
export function SecretValue({ value }: { value: string }) {
  const t = useT();
  const [shown, setShown] = useState(false);
  return (
    <span className="inline-flex min-w-0 items-center gap-1 rounded-md border border-border bg-fill px-2 py-1">
      <span className="truncate font-mono text-callout">{shown ? value : "•".repeat(Math.min(value.length, 32))}</span>
      <Button
        variant="ghost"
        size="sm"
        className="size-6"
        aria-label={shown ? t("common.hide") : t("common.show")}
        onClick={() => setShown(!shown)}
      >
        <Icon name={shown ? "hide" : "show"} size={14} />
      </Button>
      <CopyButton value={value} className="size-6" />
    </span>
  );
}
