import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type IntegrationItem,
  IntegrationItemType,
  IntegrationService,
  type ListIntegrationItemsResponse,
} from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { CopyValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Toolbar } from "@tanvo/ui/page";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { filterOf } from "../../-lib.ts";
import { infoOf, itemTypeLabels } from "../-providers.ts";
import { useIntegration } from "./-integration.ts";

const types = ["standard", "tax", "account"] as const;
type ItemType = (typeof types)[number];

type Search = { q?: string; type?: ItemType };

export const Route = createFileRoute("/o/$org/settings/integrations/$integrationId/items")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    q: typeof s.q === "string" && s.q ? s.q : undefined,
    type: types.find((x) => x === s.type),
  }),
  component: Items,
});

const typeOf: Record<ItemType, IntegrationItemType> = {
  standard: IntegrationItemType.STANDARD,
  tax: IntegrationItemType.TAX,
  account: IntegrationItemType.ACCOUNT,
};

const rows = (r: ListIntegrationItemsResponse) => r.items;

function Items() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const navigate = Route.useNavigate();
  const i = useIntegration();
  const p = infoOf(i);
  const q = useListSearch();
  const { type } = Route.useSearch();
  const list = useList(
    IntegrationService.method.listIntegrationItems,
    { integrationId: i.id, search: q || undefined, filter: filterOf([type && `item_type = "${type}"`]) },
    rows,
  );
  const sync = useMutation(IntegrationService.method.syncIntegrationItems);
  const canUpdate = org.can("organization:integrations:update");
  const col = columnsOf<IntegrationItem>();
  const columns = useMemo(
    () => [
      col.accessor("externalName", {
        header: t("common.name"),
        meta: { truncate: true },
        cell: (c) => <span className="font-medium text-fg">{c.getValue() || "—"}</span>,
      }),
      col.accessor("externalId", {
        header: t("integrations.externalId"),
        meta: { width: "14rem" },
        cell: (c) => <CopyValue value={c.getValue()} />,
      }),
      col.accessor("externalAccountCode", {
        header: t("integrations.accountCode"),
        meta: { width: "10rem" },
        cell: (c) => <span className="font-mono text-caption">{c.getValue() || "—"}</span>,
      }),
      col.accessor("itemType", {
        header: t("integrations.itemType"),
        meta: { width: "8rem" },
        cell: (c) => <Badge>{t(itemTypeLabels[c.getValue()] ?? "integrations.itemStandard")}</Badge>,
      }),
    ],
    [col, t],
  );
  return (
    <div className="flex flex-col gap-8 pb-10">
      <div>
        <Toolbar
          actions={
            <>
              <Segmented
                size="sm"
                aria-label={t("integrations.itemType")}
                value={type ?? "all"}
                onValueChange={(v) =>
                  void navigate({ search: (s) => ({ ...s, type: v === "all" ? undefined : (v as ItemType) }) })
                }
                options={[
                  { value: "all", label: t("common.all") },
                  ...types.map((x) => ({ value: x, label: t(itemTypeLabels[typeOf[x]]!) })),
                ]}
              />
              {canUpdate && (
                <Button
                  size="sm"
                  icon="refresh"
                  loading={sync.isPending}
                  onClick={async () => {
                    await sync.mutateAsync({ integrationId: i.id, itemType: type ? typeOf[type] : undefined });
                    toast(t("integrations.syncQueued"), { type: "success" });
                    await queryClient.invalidateQueries();
                  }}
                >
                  {t("integrations.syncItems")}
                </Button>
              )}
            </>
          }
        >
          <SearchField placeholder={t("integrations.itemSearch")} />
        </Toolbar>
        {list.isError ? (
          <QueryError error={list.error} retry={() => list.refetch()} />
        ) : (
          <DataTable
            aria-label={t("integrations.tabItems")}
            columns={columns}
            getRowId={(x) => x.id}
            empty={
              q || type ? (
                <EmptyState
                  compact
                  icon="search"
                  title={t("common.noResults")}
                  description={t("common.noResultsHint")}
                />
              ) : (
                <EmptyState
                  icon="list"
                  title={t("integrations.noItems")}
                  description={t("integrations.noItemsHint", { provider: p?.label ?? "" })}
                />
              )
            }
            {...list.table}
          />
        )}
      </div>
      {p?.subsidiaries && <Subsidiaries integrationId={i.id} />}
    </div>
  );
}

/** The NetSuite subsidiaries customers are created in. */
function Subsidiaries({ integrationId }: { integrationId: string }) {
  const t = useT();
  const q = useQuery(IntegrationService.method.listIntegrationSubsidiaries, { integrationId });
  const subsidiaries = q.data?.subsidiaries ?? [];
  return (
    <Section className="px-6" title={t("integrations.subsidiaries")} description={t("integrations.subsidiariesHint")}>
      {q.isError ? (
        <QueryError error={q.error} retry={() => q.refetch()} />
      ) : (
        <Card padded={false}>
          {subsidiaries.length === 0 ? (
            <EmptyState
              compact
              icon="organization"
              title={q.isPending ? t("common.loading") : t("integrations.noSubsidiaries")}
            />
          ) : (
            <ul className="divide-y divide-divider">
              {subsidiaries.map((s) => (
                <li key={s.externalId} className="flex items-center justify-between gap-3 px-4 py-2.5">
                  <span className="truncate text-fg">{s.externalName || "—"}</span>
                  <CopyValue value={s.externalId} />
                </li>
              ))}
            </ul>
          )}
        </Card>
      )}
    </Section>
  );
}
