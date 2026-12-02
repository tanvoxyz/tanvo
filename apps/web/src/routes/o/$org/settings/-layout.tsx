// The small building blocks the settings pages share.
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import type { ReactNode } from "react";

/** A filled list of rows in a card: the settings' lists of a few items. */
export function RowList({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <ul
      className={cx(
        "divide-y divide-divider overflow-hidden rounded-lg border border-border bg-surface-raised shadow-sm",
        className,
      )}
    >
      {children}
    </ul>
  );
}

/** A row of a RowList: a leading visual, a title and subtitle, and trailing content. */
export function Row({
  leading,
  title,
  subtitle,
  trailing,
  onClick,
}: {
  leading?: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  trailing?: ReactNode;
  onClick?: () => void;
}) {
  const body = (
    <>
      {leading}
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="flex min-w-0 items-center gap-2 truncate font-medium text-fg">{title}</span>
        {subtitle && <span className="truncate text-caption text-fg-muted">{subtitle}</span>}
      </span>
    </>
  );
  return (
    <li className="flex items-center gap-3 px-4 py-3">
      {onClick ? (
        <button
          type="button"
          onClick={onClick}
          className="flex min-w-0 flex-1 items-center gap-3 text-left outline-none hover:opacity-80 focus-visible:underline"
        >
          {body}
        </button>
      ) : (
        <span className="flex min-w-0 flex-1 items-center gap-3">{body}</span>
      )}
      {trailing && <span className="flex shrink-0 items-center gap-2">{trailing}</span>}
    </li>
  );
}

/** A form inside a page's tab: its sections, and a bar with a save button at the bottom. */
export function TabForm({
  onSubmit,
  actions,
  disabled,
  children,
}: {
  onSubmit: () => void;
  actions: ReactNode;
  /** Read-only: the member may not change it. */
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        onSubmit();
      }}
      className="flex flex-col"
    >
      <fieldset disabled={disabled} className="flex w-full max-w-4xl min-w-0 flex-col gap-8 px-6 py-6">
        {children}
      </fieldset>
      {actions && (
        <div className="sticky bottom-0 z-10 flex justify-end gap-2 border-t border-divider bg-background/90 px-6 py-3 backdrop-blur">
          {actions}
        </div>
      )}
    </form>
  );
}

/** A row's menu of actions, in a table cell or a row: clicks in it do not reach the row. */
export function RowMenu({ items }: { items: readonly (MenuEntry | false | null | undefined)[] }) {
  const t = useT();
  if (!items.some((i) => i && i !== "separator")) return null;
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: stops the row's click.
    <span onClick={(e) => e.stopPropagation()} className="inline-flex">
      <Menu trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />} items={items} />
    </span>
  );
}

/** A dialog holding a form: the fields, and a footer with cancel and the form's submit button. */
export function FormDialog({
  id,
  title,
  description,
  onClose,
  onSubmit,
  submit,
  size,
  children,
}: {
  id: string;
  title: ReactNode;
  description?: ReactNode;
  onClose: () => void;
  onSubmit: () => void;
  /** The submit button, given form={id}. */
  submit: ReactNode;
  size?: "sm" | "md" | "lg";
  children: ReactNode;
}) {
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      description={description}
      size={size}
      footer={
        <>
          <DialogClose />
          {submit}
        </>
      }
    >
      <form
        id={id}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          onSubmit();
        }}
      >
        {children}
      </form>
    </Dialog>
  );
}
