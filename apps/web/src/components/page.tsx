// Layouts of console pages: tabs of a detail page, form pages and the
// error state of a failed query.
import { useSelector } from "@tanstack/react-form";
import { Link, type LinkProps, useBlocker } from "@tanstack/react-router";
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { Confirm } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader } from "@tanvo/ui/page";
import { DisabledReason } from "@tanvo/ui/tooltip";
import { type ReactNode, type RefObject, useRef, useState } from "react";
import { errorMessage } from "~/lib/query.ts";

/** A tab of LinkTabs: a link to a child route. */
export type LinkTab = { label: ReactNode; count?: ReactNode; exact?: boolean; hidden?: boolean } & Pick<
  LinkProps,
  "to" | "params" | "search"
>;

/** An underlined tab bar whose tabs are links to the routes under the page. */
export function LinkTabs({ tabs, className }: { tabs: readonly LinkTab[]; className?: string }) {
  return (
    <nav className={cx("flex gap-5 overflow-x-auto border-b border-divider px-6", className)}>
      {tabs
        .filter((tab) => !tab.hidden)
        .map((tab) => (
          <Link
            key={String(tab.to)}
            to={tab.to}
            params={tab.params}
            search={tab.search}
            activeOptions={{ exact: tab.exact, includeSearch: false }}
            className="-mb-px flex h-10 shrink-0 items-center gap-1.5 border-b-2 border-transparent text-body font-medium text-fg-muted outline-none hover:text-fg focus-visible:text-accent-fg data-[status=active]:border-fg data-[status=active]:text-fg"
          >
            {tab.label}
            {tab.count != null && (
              <span className="rounded-full bg-fill px-1.5 text-caption text-fg-muted tabular">{tab.count}</span>
            )}
          </Link>
        ))}
    </nav>
  );
}

/** The snapshot of a form's values compared for changes: JSON with the values JSON leaves out. */
function snapshot(value: unknown): string {
  return JSON.stringify(value, (_key, v: unknown) => {
    if (typeof v === "bigint") return `${v}n`;
    if (v instanceof Set) return { $set: [...v] };
    if (v instanceof Map) return { $map: [...v] };
    if (v instanceof Uint8Array) return { $bytes: v.length };
    if (typeof File !== "undefined" && v instanceof File) return { $file: [v.name, v.size, v.lastModified] };
    return v;
  });
}

/**
 * Whether values changed since the user first touched the form. Before
 * that the values may still settle (defaults filled in once data loads),
 * so the snapshot follows them.
 */
function useChanged(values: unknown, touched: boolean): boolean {
  const current = values === undefined ? "" : snapshot(values);
  const base = useRef(current);
  if (!touched) base.current = current;
  return values !== undefined && current !== base.current;
}

type Source<T> = { get: () => T; subscribe: (listener: (value: T) => void) => { unsubscribe: () => void } };

/** A form whose store tells whether its fields changed: TanStack Form's. */
type DirtyForm = { store: Source<{ isDirty: boolean }> };

const clean = { isDirty: false };
const idle: DirtyForm["store"] = { get: () => clean, subscribe: () => ({ unsubscribe: () => {} }) };

/**
 * A page holding one form, in focus mode: a bar with a close button and
 * the breadcrumbs, the header, the sections, and a bar with its buttons at
 * the bottom. Leaving the page with changes asks first; the changes are
 * those of form (TanStack Form) or of values (any other state).
 */
export function FormPage({
  title,
  description,
  breadcrumbs,
  onSubmit,
  onCancel,
  form,
  values,
  edit,
  actions,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  breadcrumbs?: ReactNode;
  onSubmit: () => unknown;
  /** Leaves the form: its close and cancel buttons. */
  onCancel: () => unknown;
  form?: DirtyForm;
  values?: unknown;
  /** Editing an object: the buttons of the bar stay disabled until something changed. */
  edit?: boolean;
  /** The buttons of the bar after cancel: the submit button. */
  actions: ReactNode;
  children: ReactNode;
}) {
  const t = useT();
  const [touched, setTouched] = useState(false);
  const formDirty = useSelector((form ?? { store: idle }).store, (s) => s.isDirty);
  const changed = useChanged(values, touched);
  const dirty = formDirty || changed;
  const submitting = useRef(false);
  const touch = () => !touched && setTouched(true);
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-header shrink-0 items-center gap-3 border-b border-border bg-background px-4">
        <Button variant="ghost" icon="close" aria-label={t("common.close")} onClick={() => void onCancel()} />
        <div className="h-5 w-px bg-divider" />
        <div className="min-w-0 flex-1 truncate">{breadcrumbs}</div>
      </div>
      <form
        noValidate
        onSubmit={async (e) => {
          e.preventDefault();
          e.stopPropagation();
          submitting.current = true;
          try {
            await onSubmit();
          } finally {
            submitting.current = false;
          }
        }}
        onPointerDownCapture={touch}
        onKeyDownCapture={touch}
        className="flex min-h-0 flex-1 flex-col"
      >
        <main id="main" className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto flex w-full max-w-4xl flex-col pb-10">
            <PageHeader title={title} description={description} />
            <div className="flex flex-col gap-8 px-6">{children}</div>
          </div>
        </main>
        <div className="shrink-0 border-t border-divider bg-background">
          <div className="mx-auto flex w-full max-w-4xl justify-end gap-2 px-6 py-3">
            <Button variant="ghost" onClick={() => void onCancel()}>
              {t("common.cancel")}
            </Button>
            {edit && !dirty ? (
              <DisabledReason reason={t("common.noChanges")}>
                <fieldset disabled className="contents">
                  {actions}
                </fieldset>
              </DisabledReason>
            ) : (
              actions
            )}
          </div>
        </div>
      </form>
      <LeaveGuard dirty={dirty} submitting={submitting} />
    </div>
  );
}

/**
 * Asks before leaving the page, or closing the window, while dirty: the
 * changes of a form not saved. A navigation while submitting is the
 * form's own and goes through.
 */
export function LeaveGuard({ dirty, submitting }: { dirty: boolean; submitting?: RefObject<boolean> }) {
  const t = useT();
  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) => dirty && !submitting?.current && next.pathname !== current.pathname,
    enableBeforeUnload: () => dirty && !submitting?.current,
    withResolver: true,
  });
  return (
    <Confirm
      open={blocker.status === "blocked"}
      onOpenChange={(open) => !open && blocker.status === "blocked" && blocker.reset()}
      title={t("common.unsavedTitle")}
      description={t("common.unsavedHint")}
      confirmLabel={t("common.discard")}
      cancelLabel={t("common.keepEditing")}
      danger
      onConfirm={() => blocker.status === "blocked" && blocker.proceed()}
    />
  );
}

/** A section of a form page: its title and description beside its fields. */
export function FormSection({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="grid gap-x-10 gap-y-4 border-t border-divider pt-6 first:border-t-0 first:pt-0 md:grid-cols-[14rem_1fr]">
      <div className="flex flex-col gap-1">
        <h2 className="text-headline text-fg">{title}</h2>
        {description && <p className="text-callout text-fg-muted">{description}</p>}
      </div>
      <div className="flex min-w-0 flex-col gap-4">{children}</div>
    </section>
  );
}

/** Two fields side by side on wide screens. */
export function FieldRow({ children }: { children: ReactNode }) {
  return <div className="grid gap-4 sm:grid-cols-2">{children}</div>;
}

/** The error of a failed query, with a retry. */
export function QueryError({ error, retry, className }: { error: unknown; retry?: () => void; className?: string }) {
  const t = useT();
  return (
    <Callout
      tone="danger"
      title={t("common.loadFailed")}
      className={cx("mx-6", className)}
      actions={
        retry && (
          <Button size="sm" variant="secondary" onClick={retry}>
            {t("common.retry")}
          </Button>
        )
      }
    >
      {errorMessage(error)}
    </Callout>
  );
}
