// Router links that look like buttons.
import { createLink } from "@tanstack/react-router";
import { type ButtonSize, type ButtonVariant, buttonClass } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { Icon, type IconName } from "@tanvo/ui/icon";
import { type AnchorHTMLAttributes, forwardRef } from "react";

type Props = AnchorHTMLAttributes<HTMLAnchorElement> & { variant?: ButtonVariant; size?: ButtonSize; icon?: IconName };

const Anchor = forwardRef<HTMLAnchorElement, Props>(function Anchor(
  { variant = "secondary", size = "md", icon, className, children, ...props },
  ref,
) {
  return (
    <a ref={ref} className={cx(buttonClass(variant, size, !!icon && !children), className)} {...props}>
      {icon && <Icon name={icon} size={size === "sm" ? 14 : 16} />}
      {children}
    </a>
  );
});

/** A link to a route, styled as a button. */
export const ButtonLink = createLink(Anchor);
