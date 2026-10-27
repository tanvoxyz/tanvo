// Tooltips.
import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import type { ReactElement, ReactNode } from "react";

/** Shares the hover delay between the tooltips under it. */
export const TooltipProvider = BaseTooltip.Provider;

/** A tooltip on its trigger. */
export function Tooltip({
  content,
  children,
  side = "top",
}: {
  content: ReactNode;
  /** The element the tooltip describes. */
  children: ReactElement;
  side?: "top" | "bottom" | "left" | "right";
}) {
  if (!content) return children;
  return (
    <BaseTooltip.Root>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner side={side} sideOffset={6} className="z-50">
          <BaseTooltip.Popup className="max-w-72 origin-(--transform-origin) rounded-md bg-button px-2 py-1 text-caption text-on-button shadow-md transition-[transform,opacity] duration-100 data-ending-style:opacity-0 data-instant:transition-none data-starting-style:scale-95 data-starting-style:opacity-0">
            {content}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}
