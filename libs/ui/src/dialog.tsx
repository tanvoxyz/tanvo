// Modal dialogs, confirmation dialogs and side sheets.
import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { type ReactNode, useState } from "react";
import { Button } from "./button.tsx";
import { cx } from "./cx.tsx";
import { useT } from "./i18n.tsx";

const backdropClass =
  "fixed inset-0 z-40 bg-scrim transition-opacity duration-150 data-ending-style:opacity-0 data-starting-style:opacity-0";

export type DialogProps = {
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** The element opening the dialog. */
  trigger?: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  /** The buttons at the bottom, end-aligned. */
  footer?: ReactNode;
  size?: "sm" | "md" | "lg";
  children?: ReactNode;
};

const widths = { sm: "w-[26rem]", md: "w-[34rem]", lg: "w-[46rem]" };

/** A modal dialog with a title, a body and a footer. */
export function Dialog({
  open,
  onOpenChange,
  trigger,
  title,
  description,
  footer,
  size = "md",
  children,
}: DialogProps) {
  return (
    <BaseDialog.Root open={open} onOpenChange={(o) => onOpenChange?.(o)}>
      {trigger && <BaseDialog.Trigger render={trigger as React.ReactElement} />}
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={backdropClass} />
        <BaseDialog.Popup
          className={cx(
            "fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-4rem)] max-w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col rounded-xl border border-border bg-surface-raised shadow-lg outline-none",
            "transition-[transform,opacity] duration-150 ease-enter data-ending-style:scale-[0.97] data-ending-style:opacity-0 data-starting-style:scale-[0.97] data-starting-style:opacity-0",
            widths[size],
          )}
        >
          <div className="flex flex-col gap-1 px-6 pt-5 pb-2">
            <BaseDialog.Title className="text-title-3 text-fg">{title}</BaseDialog.Title>
            {description && (
              <BaseDialog.Description className="text-callout text-fg-muted">{description}</BaseDialog.Description>
            )}
          </div>
          {children && <div className="min-h-0 flex-1 overflow-y-auto px-6 py-3">{children}</div>}
          {footer && <div className="flex justify-end gap-2 border-t border-divider px-6 py-3.5">{footer}</div>}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

/** A close button for a dialog's footer. */
export function DialogClose({ children }: { children?: ReactNode }) {
  const t = useT();
  return <BaseDialog.Close render={<Button variant="secondary" />}>{children ?? t("common.cancel")}</BaseDialog.Close>;
}

export type ConfirmProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: ReactNode;
  description?: ReactNode;
  confirmLabel?: ReactNode;
  /** The label of the button closing the dialog; Cancel by default. */
  cancelLabel?: ReactNode;
  /** A destructive action: the button is red. */
  danger?: boolean;
  /** Runs the action; the dialog stays open, its button loading, until the promise settles. */
  onConfirm: () => unknown | Promise<unknown>;
  children?: ReactNode;
};

/** A dialog confirming an action. */
export function Confirm({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel,
  danger,
  onConfirm,
  children,
}: ConfirmProps) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    try {
      await onConfirm();
      onOpenChange(false);
    } finally {
      setBusy(false);
    }
  };
  return (
    <AlertDialog.Root open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup
          className={cx(
            "fixed top-1/2 left-1/2 z-50 flex w-[26rem] max-w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col gap-4 rounded-xl border border-border bg-surface-raised p-6 shadow-lg outline-none",
            "transition-[transform,opacity] duration-150 data-ending-style:scale-[0.97] data-ending-style:opacity-0 data-starting-style:scale-[0.97] data-starting-style:opacity-0",
          )}
        >
          <div className="flex flex-col gap-1.5">
            <AlertDialog.Title className="text-title-3 text-fg">{title}</AlertDialog.Title>
            {description && (
              <AlertDialog.Description className="text-callout text-fg-muted">{description}</AlertDialog.Description>
            )}
          </div>
          {children}
          <div className="flex justify-end gap-2">
            <AlertDialog.Close render={<Button variant="secondary" disabled={busy} />}>
              {cancelLabel ?? t("common.cancel")}
            </AlertDialog.Close>
            <Button variant={danger ? "danger" : "primary"} loading={busy} onClick={run}>
              {confirmLabel ?? t("common.confirm")}
            </Button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}

export type SheetProps = Omit<DialogProps, "size"> & { width?: "md" | "lg" };

/** A panel sliding in from the end of the screen: details and secondary forms. */
export function Sheet({ open, onOpenChange, trigger, title, description, footer, width = "md", children }: SheetProps) {
  const t = useT();
  return (
    <BaseDialog.Root open={open} onOpenChange={(o) => onOpenChange?.(o)}>
      {trigger && <BaseDialog.Trigger render={trigger as React.ReactElement} />}
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={backdropClass} />
        <BaseDialog.Popup
          className={cx(
            "fixed inset-y-0 right-0 z-50 flex max-w-full flex-col border-l border-border bg-surface-raised shadow-lg outline-none",
            "transition-transform duration-200 ease-enter data-ending-style:translate-x-full data-starting-style:translate-x-full",
            width === "lg" ? "w-[44rem]" : "w-drawer",
          )}
        >
          <div className="flex items-start justify-between gap-4 border-b border-divider px-6 py-4">
            <div className="flex flex-col gap-1">
              <BaseDialog.Title className="text-title-3 text-fg">{title}</BaseDialog.Title>
              {description && (
                <BaseDialog.Description className="text-callout text-fg-muted">{description}</BaseDialog.Description>
              )}
            </div>
            <BaseDialog.Close
              render={<Button variant="ghost" size="sm" icon="close" aria-label={t("common.close")} />}
            />
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">{children}</div>
          {footer && <div className="flex justify-end gap-2 border-t border-divider px-6 py-3.5">{footer}</div>}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}
