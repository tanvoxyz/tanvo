// Text inputs and text areas.
import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import { type ComponentProps, forwardRef, type ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon, type IconName } from "./icon.tsx";

/** The classes of a text control's box. */
export const controlClass = cx(
  "w-full min-w-0 rounded-md border border-border bg-surface-raised text-body text-fg shadow-sm transition-[border-color,box-shadow] duration-150",
  "placeholder:text-fg-subtle hover:border-border-strong",
  "focus-within:border-accent focus-within:outline-none focus-within:ring-4 focus-within:ring-focus-ring",
  "has-[[data-invalid]]:border-danger data-invalid:border-danger aria-invalid:border-danger",
  "has-[:disabled]:cursor-not-allowed has-[:disabled]:bg-fill has-[:disabled]:text-fg-disabled disabled:cursor-not-allowed disabled:bg-fill disabled:text-fg-disabled",
);

export type InputProps = Omit<ComponentProps<typeof BaseInput>, "className" | "prefix" | "ref" | "size"> & {
  /** An icon at the start of the box. */
  icon?: IconName;
  /** Text or a node at the start, such as a currency. */
  prefix?: ReactNode;
  /** Text or a node at the end, such as a unit. */
  suffix?: ReactNode;
  size?: "sm" | "md";
  className?: string;
  /** Monospaced, tabular content: codes, IDs and amounts. */
  mono?: boolean;
};

/** A single-line text input; inside a Field it takes the field's label and errors. */
export const Input = forwardRef<HTMLInputElement, InputProps>(function Input(
  { icon, prefix, suffix, size = "md", className, mono, ...props },
  ref,
) {
  const h = size === "sm" ? "h-control-small text-callout" : "h-control";
  if (!icon && !prefix && !suffix) {
    return (
      <BaseInput
        ref={ref}
        className={cx(controlClass, h, "px-3 focus:outline-none", mono && "font-mono tabular", className)}
        {...props}
      />
    );
  }
  return (
    <div className={cx(controlClass, h, "flex items-center gap-2 px-3", className)}>
      {icon && <Icon name={icon} className="text-fg-subtle" />}
      {prefix && <span className="shrink-0 text-fg-muted">{prefix}</span>}
      <BaseInput
        ref={ref}
        className={cx("h-full min-w-0 flex-1 bg-transparent outline-none", mono && "font-mono tabular")}
        {...props}
      />
      {suffix && <span className="shrink-0 text-fg-muted">{suffix}</span>}
    </div>
  );
});

/** A multi-line text input; inside a Field it takes the field's label and errors. */
export const Textarea = forwardRef<HTMLTextAreaElement, ComponentProps<"textarea">>(function Textarea(
  { className, rows = 3, ...props },
  ref,
) {
  // As a field's control, so that the field's label and errors name and describe it.
  return (
    <BaseField.Control
      render={
        <textarea
          ref={ref}
          rows={rows}
          className={cx(controlClass, "px-3 py-2 focus:outline-none", className)}
          {...props}
        />
      }
    />
  );
});
