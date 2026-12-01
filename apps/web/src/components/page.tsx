// Layouts of console pages: tabs of a detail page, form pages and the
// error state of a failed query.
import { Link, type LinkProps } from "@tanstack/react-router";
import { Button } from "@tanvo/ui/button";
import { cx } from "@tanvo/ui/cx";
import { Callout } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import type { ReactNode } from "react";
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

/** A page holding one form: the header, the sections, and a bar with its buttons at the bottom. */
export function FormPage({
  title,
  description,
  breadcrumbs,
  onSubmit,
  actions,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  breadcrumbs?: ReactNode;
  onSubmit: () => void;
  /** The buttons of the bar: cancel and submit. */
  actions: ReactNode;
  children: ReactNode;
}) {
  return (
    <Main>
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          onSubmit();
        }}
        className="flex min-h-full flex-col"
      >
        <PageHeader title={title} description={description} breadcrumbs={breadcrumbs} />
        <div className="flex w-full max-w-4xl flex-1 flex-col gap-8 px-6 pb-10">{children}</div>
        <div className="sticky bottom-0 z-10 flex justify-end gap-2 border-t border-divider bg-background/90 px-6 py-3 backdrop-blur">
          {actions}
        </div>
      </form>
    </Main>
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
