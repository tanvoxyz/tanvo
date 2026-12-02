import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type AddOn, AddOnService, type ListAddOnsResponse } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime, Money } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { AddOnRowMenu } from "./-actions.tsx";

export const Route = createFileRoute("/o/$org/add-ons/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => ({ q: search.q ?? "" }),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, AddOnService.method.listAddOns, { search: deps.q }),
  component: AddOns,
});

const rows = (r: ListAddOnsResponse) => r.addOns;

function AddOns() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const list = useList(AddOnService.method.listAddOns, { search: q }, rows);
  const col = columnsOf<AddOn>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: a } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="addOns" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-fg">{a.name}</span>
              <span className="truncate font-mono text-caption text-fg-subtle">{a.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "amount",
        header: t("addOns.amount"),
        meta: { width: "10rem", align: "end" },
        cell: ({ row: { original: a } }) => <Money amount={a.amount?.amount} currency={a.amount?.currency ?? ""} />,
      }),
      col.accessor((a) => dateOf(a.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: a } }) => <AddOnRowMenu addOn={a} />,
      }),
    ],
    [col, t],
  );
  const create = org.can("addons:create") && (
    <ButtonLink to="/o/$org/add-ons/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("addOns.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader title={t("addOns.title")} description={t("addOns.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("addOns.searchPlaceholder")} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("addOns.title")}
          columns={columns}
          getRowId={(a) => a.id}
          onRowClick={(a) => navigate({ to: "/o/$org/add-ons/$addOnId", params: { org: org.id, addOnId: a.id } })}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="addOns"
                title={t("addOns.emptyTitle")}
                description={t("addOns.emptyHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
    </Main>
  );
}
