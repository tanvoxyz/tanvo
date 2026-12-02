// Buttons: the ink primary, the jade accent, outlined, ghost and danger.
import { Button as BaseButton } from "@base-ui/react/button";
import { type ComponentProps, forwardRef, type ReactNode } from "react";
import { cx } from "./cx.tsx";
import { Icon, type IconName } from "./icon.tsx";
import { Spinner } from "./spinner.tsx";
import { DisabledReason, Tooltip } from "./tooltip.tsx";

export type ButtonVariant = "primary" | "accent" | "secondary" | "ghost" | "danger";
export type ButtonSize = "sm" | "md" | "lg";

const variants: Record<ButtonVariant, string> = {
  primary: "bg-button text-on-button hover:bg-button-hover shadow-sm",
  accent: "bg-accent text-on-accent hover:bg-accent-hover shadow-sm",
  secondary: "bg-surface-raised text-fg border border-border hover:bg-fill shadow-sm",
  ghost: "text-fg-muted hover:bg-fill hover:text-fg",
  danger: "bg-danger text-white hover:opacity-90 shadow-sm",
};

const sizes: Record<ButtonSize, string> = {
  sm: "h-control-small px-2.5 gap-1.5 text-callout rounded-sm",
  md: "h-control px-3.5 gap-2 text-body rounded-md",
  lg: "h-12 px-5 gap-2 text-body rounded-md",
};

const iconOnly: Record<ButtonSize, string> = {
  sm: "size-control-small rounded-sm",
  md: "size-control rounded-md",
  lg: "size-12 rounded-md",
};

/** The classes of a button, for links styled as one. */
export function buttonClass(variant: ButtonVariant = "secondary", size: ButtonSize = "md", icon = false): string {
  return cx(
    "inline-flex shrink-0 select-none items-center justify-center whitespace-nowrap font-medium transition-[background-color,color,opacity,scale] duration-150 active:not-disabled:scale-[0.98] disabled:pointer-events-none",
    "disabled:pointer-events-none disabled:opacity-50 data-disabled:pointer-events-none data-disabled:opacity-50",
    variants[variant],
    icon ? iconOnly[size] : sizes[size],
  );
}

export type ButtonProps = Omit<ComponentProps<typeof BaseButton>, "className" | "ref"> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** An icon before the label. */
  icon?: IconName;
  /** An icon after the label. */
  iconEnd?: IconName;
  /** Shows a spinner and disables the button. */
  loading?: boolean;
  /** A tooltip; an icon-only button shows its aria-label unless this is false. */
  tooltip?: ReactNode | false;
  /** Why the button is disabled, shown in a tooltip while it is. */
  disabledReason?: ReactNode;
  className?: string;
};

/**
 * A button. With an icon and no children, label it with aria-label: it
 * shows in a tooltip too.
 */
export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  {
    variant = "secondary",
    size = "md",
    icon,
    iconEnd,
    loading,
    disabled,
    className,
    children,
    type = "button",
    tooltip,
    disabledReason,
    ...props
  },
  ref,
) {
  const only = icon && !children;
  const s = size === "sm" ? 14 : 16;
  const tip = tooltip === false ? undefined : (tooltip ?? (only ? props["aria-label"] : undefined));
  const button = (
    <BaseButton
      ref={ref}
      type={type}
      disabled={disabled || loading}
      focusableWhenDisabled={loading}
      aria-busy={loading || undefined}
      className={cx(buttonClass(variant, size, !!only), className)}
      {...props}
    >
      {loading ? <Spinner size={s} /> : icon && <Icon name={icon} size={s} />}
      {children}
      {iconEnd && <Icon name={iconEnd} size={s} className="-mr-0.5 opacity-70" />}
    </BaseButton>
  );
  if (disabled && !loading && disabledReason) return <DisabledReason reason={disabledReason}>{button}</DisabledReason>;
  return <Tooltip content={tip}>{button}</Tooltip>;
});
