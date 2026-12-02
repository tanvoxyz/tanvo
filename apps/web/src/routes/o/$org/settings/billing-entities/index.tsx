import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type BillingEntity,
  BillingEntityService,
  type ListBillingEntitiesResponse,
} from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { countryName } from "~/lib/options.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";

type Search = { archived?: boolean };

export const Route = createFileRoute("/o/$org/settings/billing-entities/")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    archived: s.archived === true || s.archived === "true" || undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, BillingEntityService.method.listBillingEntities, {
      filter: `archived = ${!!deps.archived}`,
    }),
  component: BillingEntities,
});

const rows = (r: ListBillingEntitiesResponse) => r.billingEntities;

function BillingEntities() {
  const t = useT();
  const { locale } = useI18n();
  const org = useOrg();
  const navigate = useNavigate({ from: Route.fullPath });
  const { archived } = Route.useSearch();
  const list = useList(BillingEntityService.method.listBillingEntities, { filter: `archived = ${!!archived}` }, rows);
  const col = columnsOf<BillingEntity>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: e } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <Avatar name={e.name || e.code} src={e.logoUrl || undefined} size={28} square />
            <span className="flex min-w-0 flex-col">
              <span className="flex items-center gap-2 truncate font-medium text-fg">
                {e.name || e.code}
                {e.isDefault && <Badge tone="accent">{t("common.default")}</Badge>}
                {e.archivedAt && <Badge>{t("settings.archived")}</Badge>}
              </span>
              <span className="truncate font-mono text-caption text-fg-subtle">{e.code}</span>
            </span>
          </span>
        ),
      }),
      col.accessor((e) => e.legalName, {
        id: "legalName",
        header: t("settings.legalName"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((e) => countryName(locale, e.address?.country), {
        id: "country",
        header: t("settings.country"),
        meta: { width: "10rem" },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor("defaultCurrency", { header: t("common.currency"), meta: { width: "7rem" } }),
      col.accessor((e) => dateOf(e.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
    ],
    [col, t, locale],
  );
  const create = org.can("billing_entities:create") && (
    <ButtonLink to="/o/$org/settings/billing-entities/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("settings.newEntity")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader
        title={t("settings.billingEntities")}
        description={t("settings.billingEntitiesHint")}
        actions={create}
      />
      <Toolbar>
        <Segmented
          size="sm"
          aria-label={t("common.status")}
          value={archived ? "archived" : "active"}
          onValueChange={(v) => void navigate({ search: { archived: v === "archived" || undefined } })}
          options={[
            { value: "active", label: t("settings.active") },
            { value: "archived", label: t("settings.archived") },
          ]}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("settings.billingEntities")}
          columns={columns}
          getRowId={(e) => e.id}
          onRowClick={(e) =>
            navigate({ to: "/o/$org/settings/billing-entities/$entityId", params: { org: org.id, entityId: e.id } })
          }
          empty={
            archived ? (
              <EmptyState compact icon="billingEntities" title={t("settings.noArchivedEntities")} />
            ) : (
              <EmptyState
                icon="billingEntities"
                title={t("settings.noEntities")}
                description={t("settings.noEntitiesHint")}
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
