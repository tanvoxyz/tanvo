// Shared classes of floating popups (menus, selects, popovers).
import { cx } from "./cx.tsx";

/** The surface of a floating popup, with its open and close transitions. */
export const popupClass = cx(
  "origin-(--transform-origin) rounded-lg border border-border bg-overlay text-fg shadow-md outline-none",
  "transition-[transform,opacity] duration-150 ease-enter data-ending-style:scale-[0.97] data-ending-style:opacity-0 data-starting-style:scale-[0.97] data-starting-style:opacity-0",
);

/** An item of a list in a popup. */
export const itemClass = cx(
  "flex h-8 cursor-default select-none items-center gap-2 rounded-md px-2 text-body text-fg outline-none",
  "data-highlighted:bg-fill data-disabled:text-fg-disabled",
);

/** A separator in a popup. */
export const separatorClass = "my-1 h-px bg-divider";

/** A group label in a popup. */
export const groupLabelClass = "px-2 pt-2 pb-1 text-overline text-fg-subtle uppercase";
