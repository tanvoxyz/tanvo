// Router links that look like buttons.
import { createLink } from "@tanstack/react-router";
import { type ButtonSize, type ButtonVariant, buttonClass } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { Icon, type IconName } from "@tanvo/ui/icon";
import { Tooltip } from "@tanvo/ui/tooltip";
import { type AnchorHTMLAttributes, forwardRef } from "react";

type Props = AnchorHTMLAttributes<HTMLAnchorElement> & { variant?: ButtonVariant; size?: ButtonSize; icon?: IconName };

const Anchor = forwardRef<HTMLAnchorElement, Props>(function Anchor(
  { variant = "secondary", size = "md", icon, className, children, ...props },
  ref,
) {
  const only = !!icon && !children;
  return (
    // An icon-only link shows its name in a tooltip, as an icon-only button does.
    <Tooltip content={only ? props["aria-label"] : undefined}>
      <a ref={ref} className={cx(buttonClass(variant, size, only), className)} {...props}>
        {icon && <Icon name={icon} size={size === "sm" ? 14 : 16} />}
        {children}
      </a>
    </Tooltip>
  );
});

/** A link to a route, styled as a button. */
export const ButtonLink = createLink(Anchor);
