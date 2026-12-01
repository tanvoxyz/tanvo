// Toasts: short confirmations and errors at the bottom of the screen.
import { Toast } from "@base-ui/react/toast";
import type { ReactNode } from "react";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";
import { Icon } from "./icon.tsx";

/** The manager of the toasts, for code outside React (the query client's error handler). */
export const toastManager = Toast.createToastManager();

/** The kind of a toast. */
export type ToastType = "success" | "error" | "info";

/** Shows a toast. */
export function toast(title: ReactNode, opts: { type?: ToastType; description?: ReactNode; timeout?: number } = {}) {
  return toastManager.add({
    title,
    description: opts.description,
    type: opts.type ?? "success",
    timeout: opts.timeout,
  });
}

function Toasts() {
  const t = useT();
  const { toasts } = Toast.useToastManager();
  return toasts.map((item) => (
    <Toast.Root
      key={item.id}
      toast={item}
      className={cx(
        "absolute right-0 bottom-0 left-auto z-[calc(1000-var(--toast-index))] w-full origin-bottom rounded-lg border border-border bg-surface-raised p-3.5 pr-10 shadow-md select-none",
        "[transform:translateY(calc(var(--toast-swipe-movement-y)-var(--toast-index)*-0.6rem))_scale(calc(1-var(--toast-index)*0.05))]",
        "transition-[transform,opacity] duration-300 ease-standard data-ending-style:opacity-0 data-limited:opacity-0 data-starting-style:[transform:translateY(150%)]",
        "data-expanded:[transform:translateY(calc(var(--toast-offset-y)*-1-var(--toast-index)*0.75rem))]",
        "after:absolute after:top-full after:left-0 after:h-3 after:w-full after:content-['']",
      )}
    >
      <Toast.Content className="flex gap-2.5">
        <Icon
          name={item.type === "error" ? "error" : item.type === "info" ? "info" : "success"}
          weight="fill"
          size={18}
          className={item.type === "error" ? "text-danger" : item.type === "info" ? "text-info" : "text-success"}
        />
        <div className="flex min-w-0 flex-col gap-0.5">
          <Toast.Title className="text-body font-medium text-fg" />
          <Toast.Description className="text-callout text-fg-muted" />
        </div>
        <Toast.Close
          aria-label={t("common.close")}
          className="absolute top-2.5 right-2.5 flex size-6 items-center justify-center rounded-sm text-fg-subtle hover:bg-fill hover:text-fg"
        >
          <Icon name="close" size={14} />
        </Toast.Close>
      </Toast.Content>
    </Toast.Root>
  ));
}

/** Provides the toasts and renders them; put it once around the app. */
export function ToastProvider({ children }: { children: ReactNode }) {
  return (
    <Toast.Provider toastManager={toastManager} limit={3}>
      {children}
      <Toast.Portal>
        <Toast.Viewport className="fixed right-4 bottom-4 z-50 mx-auto flex w-[22rem] max-w-[calc(100vw-2rem)]">
          <Toasts />
        </Toast.Viewport>
      </Toast.Portal>
    </Toast.Provider>
  );
}
