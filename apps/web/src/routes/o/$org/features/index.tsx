import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type Feature, FeatureService, type ListFeaturesResponse } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime } from "@tanvo/ui/money";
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
import { FeatureRowMenu } from "./-actions.tsx";

export const Route = createFileRoute("/o/$org/features/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => ({ q: search.q ?? "" }),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, FeatureService.method.listFeatures, { search: deps.q }),
  component: Features,
});

const rows = (r: ListFeaturesResponse) => r.features;

function Features() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const list = useList(FeatureService.method.listFeatures, { search: q }, rows);
  const col = columnsOf<Feature>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: f } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="features" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-fg">{f.name || f.code}</span>
              <span className="truncate font-mono text-caption text-fg-subtle">{f.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "privileges",
        header: t("features.privileges.title"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: f } }) => <span className="tabular">{f.privileges.length}</span>,
      }),
      col.accessor((f) => dateOf(f.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: f } }) => <FeatureRowMenu feature={f} />,
      }),
    ],
    [col, t],
  );
  const create = org.can("features:create") && (
    <ButtonLink to="/o/$org/features/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("features.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader title={t("features.title")} description={t("features.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("features.searchPlaceholder")} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("features.title")}
          columns={columns}
          getRowId={(f) => f.id}
          onRowClick={(f) => navigate({ to: "/o/$org/features/$featureId", params: { org: org.id, featureId: f.id } })}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="features"
                title={t("features.emptyTitle")}
                description={t("features.emptyHint")}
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
