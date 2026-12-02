// Tooltips: on icon-only buttons their name, on disabled controls the
// reason, on truncated text the whole of it.
import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import { type ReactElement, type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { cx } from "./cx.tsx";

/** Shares the hover delay between the tooltips under it. */
export const TooltipProvider = BaseTooltip.Provider;

/** A tooltip on its trigger; none without content or while disabled. */
export function Tooltip({
  content,
  children,
  side = "top",
  disabled,
}: {
  content: ReactNode;
  /** The element the tooltip describes. */
  children: ReactElement;
  side?: "top" | "bottom" | "left" | "right";
  disabled?: boolean;
}) {
  if (!content) return children;
  return (
    <BaseTooltip.Root disabled={disabled}>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner side={side} sideOffset={6} className="z-50">
          <BaseTooltip.Popup className="max-w-72 origin-(--transform-origin) rounded-md bg-button px-2 py-1 text-caption break-words text-on-button shadow-md transition-[transform,opacity] duration-100 data-ending-style:opacity-0 data-instant:transition-none data-starting-style:scale-95 data-starting-style:opacity-0">
            {content}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}

/**
 * Says why the control in it is disabled: a disabled control takes no
 * pointer or focus, so the tooltip sits on a focusable wrapper around it.
 */
export function DisabledReason({ reason, children }: { reason: ReactNode; children: ReactNode }) {
  return (
    <Tooltip content={reason}>
      {/* biome-ignore lint/a11y/noNoninteractiveTabindex: the wrapper takes focus for the disabled control it describes. */}
      <span tabIndex={0} className="inline-flex rounded-md outline-none focus-visible:ring-2 focus-visible:ring-focus">
        {children}
      </span>
    </Tooltip>
  );
}

/** Text on one line, cut with an ellipsis; its whole shows in a tooltip when it is cut. */
export function Truncate({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const check = () => setCut(el.scrollWidth > el.clientWidth + 1);
    check();
    const ro = new ResizeObserver(check);
    ro.observe(el);
    return () => ro.disconnect();
  });
  return (
    <Tooltip content={children} disabled={!cut}>
      <span ref={ref} className={cx("min-w-0 truncate", className)}>
        {children}
      </span>
    </Tooltip>
  );
}
