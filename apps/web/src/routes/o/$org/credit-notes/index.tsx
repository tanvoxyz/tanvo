import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CreditNoteService } from "@tanvo/proto/tanvo/creditnote/v1/credit_note_pb";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { ExportButton } from "~/components/export.tsx";
import { SearchField } from "~/components/search.tsx";
import { prefetchList } from "~/lib/loader.ts";
import { FilteredEmpty } from "../invoices/-lib.tsx";
import { CreditNoteTable } from "./-lib.tsx";

/** The quick views of the credit note list, each an AIP-160 filter. */
const views = {
  all: "",
  credit: 'type = "credit"',
  refund: 'type = "refund"',
  offset: 'type = "offset"',
  available: 'credit_status = "available"',
  voided: 'credit_status = "voided"',
} as const;

type View = keyof typeof views;

type CreditNotesSearch = { q?: string; view?: View };

export const Route = createFileRoute("/o/$org/credit-notes/")({
  validateSearch: (s: Record<string, unknown>): CreditNotesSearch => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    view: typeof s.view === "string" && s.view in views && s.view !== "all" ? (s.view as View) : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, CreditNoteService.method.listCreditNotes, {
      search: deps.q,
      filter: views[deps.view ?? "all"],
    }),
  component: CreditNotes,
});

function CreditNotes() {
  const t = useT();
  const navigate = useNavigate({ from: Route.fullPath });
  const { q, view = "all" } = Route.useSearch();
  const filter = views[view];
  return (
    <Main>
      <PageHeader
        title={t("creditNotes.title")}
        description={t("creditNotes.description")}
        actions={<ExportButton kind="creditNotes" filter={filter} search={q} />}
      />
      <Toolbar>
        <SearchField placeholder={t("creditNotes.searchPlaceholder")} />
        <div className="overflow-x-auto">
          <Segmented
            size="sm"
            aria-label={t("creditNotes.view")}
            value={view}
            onValueChange={(v) =>
              navigate({
                search: (s: CreditNotesSearch) => ({ ...s, view: v === "all" ? undefined : v }),
                replace: true,
              })
            }
            options={(Object.keys(views) as View[]).map((v) => ({ value: v, label: t(`creditNotes.view.${v}`) }))}
          />
        </div>
      </Toolbar>
      <CreditNoteTable
        label={t("creditNotes.title")}
        filter={filter}
        search={q}
        empty={
          q || filter ? (
            <FilteredEmpty />
          ) : (
            <EmptyState
              icon="creditNotes"
              title={t("creditNotes.emptyTitle")}
              description={t("creditNotes.emptyHint")}
            />
          )
        }
      />
    </Main>
  );
}
