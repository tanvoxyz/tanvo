// Popovers: floating panels anchored to their trigger.
import { Popover as BasePopover } from "@base-ui/react/popover";
import type { ReactElement, ReactNode } from "react";
import { cx } from "./cx.tsx";
import { popupClass } from "./popup.tsx";

/** A popover opened by its trigger. */
export function Popover({
  trigger,
  children,
  open,
  onOpenChange,
  align = "start",
  className,
  title,
}: {
  trigger: ReactElement;
  children: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  align?: "start" | "center" | "end";
  className?: string;
  title?: ReactNode;
}) {
  return (
    <BasePopover.Root open={open} onOpenChange={(o) => onOpenChange?.(o)}>
      <BasePopover.Trigger render={trigger} />
      <BasePopover.Portal>
        <BasePopover.Positioner sideOffset={6} align={align} className="z-50 outline-none">
          <BasePopover.Popup className={cx(popupClass, "p-3", className)}>
            {title && <BasePopover.Title className="mb-2 text-headline text-fg">{title}</BasePopover.Title>}
            {children}
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  );
}

/** Closes the popover it is in. */
export const PopoverClose = BasePopover.Close;
