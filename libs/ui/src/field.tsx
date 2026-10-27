// Form fields: a label, a control, a description and the errors.
import { Field as BaseField } from "@base-ui/react/field";
import { Fieldset as BaseFieldset } from "@base-ui/react/fieldset";
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";

export type FieldProps = {
  label?: ReactNode;
  /** Help under the control. */
  description?: ReactNode;
  /** The errors to show; the first one is. */
  error?: ReactNode | readonly unknown[];
  /** Marks the label optional. */
  optional?: boolean;
  /** Shown at the end of the label row, such as a link. */
  aside?: ReactNode;
  name?: string;
  disabled?: boolean;
  className?: string;
  children: ReactNode;
};

function firstError(error: FieldProps["error"]): ReactNode {
  if (Array.isArray(error)) {
    const e = error.find(Boolean);
    if (e === undefined) return null;
    if (typeof e === "string") return e;
    if (typeof e === "object" && e && "message" in e) return String((e as { message: unknown }).message);
    return String(e);
  }
  return error as ReactNode;
}

/** A labelled control. The control inside (Input, Select…) takes its label, description and error. */
export function Field({ label, description, error, optional, aside, name, disabled, className, children }: FieldProps) {
  const t = useT();
  const err = firstError(error);
  return (
    <BaseField.Root name={name} disabled={disabled} invalid={!!err} className={cx("flex flex-col gap-1.5", className)}>
      {(label || aside) && (
        <div className="flex items-baseline justify-between gap-3">
          {label && (
            <BaseField.Label className="text-callout font-medium text-fg">
              {label}
              {optional && <span className="ml-1.5 font-normal text-fg-subtle">{t("common.optional")}</span>}
            </BaseField.Label>
          )}
          {aside && <div className="text-caption text-fg-muted">{aside}</div>}
        </div>
      )}
      {children}
      {err ? (
        <BaseField.Error match className="text-caption text-danger-fg">
          {err}
        </BaseField.Error>
      ) : (
        description && (
          <BaseField.Description className="text-caption text-fg-muted">{description}</BaseField.Description>
        )
      )}
    </BaseField.Root>
  );
}

/** A group of fields with a legend. */
export function Fieldset({
  legend,
  description,
  className,
  children,
}: {
  legend?: ReactNode;
  description?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <BaseFieldset.Root className={cx("flex flex-col gap-4", className)}>
      {legend && (
        <div className="flex flex-col gap-1">
          <BaseFieldset.Legend className="text-headline text-fg">{legend}</BaseFieldset.Legend>
          {description && <p className="text-callout text-fg-muted">{description}</p>}
        </div>
      )}
      {children}
    </BaseFieldset.Root>
  );
}
