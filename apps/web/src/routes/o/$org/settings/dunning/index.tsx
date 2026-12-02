import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type DunningCampaign,
  DunningCampaignService,
  type ListDunningCampaignsResponse,
} from "@tanvo/proto/tanvo/dunning/v1/dunning_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Money } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { RowMenu } from "../-layout.tsx";

export const Route = createFileRoute("/o/$org/settings/dunning/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => ({ q: search.q ?? "" }),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, DunningCampaignService.method.listDunningCampaigns, {
      search: deps.q,
    }),
  component: DunningCampaigns,
});

const rows = (r: ListDunningCampaignsResponse) => r.dunningCampaigns;

function DunningCampaigns() {
  const t = useT();
  const format = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const q = useListSearch();
  const list = useList(DunningCampaignService.method.listDunningCampaigns, { search: q }, rows);
  const update = useMutation(DunningCampaignService.method.updateDunningCampaign);
  const remove = useMutation(DunningCampaignService.method.deleteDunningCampaign);
  const [deleting, setDeleting] = useState<DunningCampaign | null>(null);
  const canUpdate = org.can("dunning_campaigns:update");
  const canDelete = org.can("dunning_campaigns:delete");
  const { mutateAsync: updateCampaign } = update;
  const col = columnsOf<DunningCampaign>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="flex items-center gap-2 truncate font-medium text-fg">
              {c.name}
              {c.appliedToOrganization && <Badge tone="accent">{t("common.default")}</Badge>}
            </span>
            <span className="truncate font-mono text-caption text-fg-subtle">{c.code}</span>
          </span>
        ),
      }),
      col.display({
        id: "thresholds",
        header: t("dunning.thresholds"),
        cell: ({ row: { original: c } }) => (
          <span className="flex flex-wrap gap-x-3 gap-y-1">
            {c.thresholds.map((th) =>
              th.amount ? <Money key={th.id} amount={th.amount.amount} currency={th.amount.currency} /> : null,
            )}
          </span>
        ),
      }),
      col.display({
        id: "schedule",
        header: t("dunning.schedule"),
        cell: ({ row: { original: c } }) => (
          <span className="text-fg-muted">
            {t("dunning.attempts", { count: c.maxAttempts })} · {t("dunning.every", { count: c.daysBetweenAttempts })}
          </span>
        ),
      }),
      col.accessor("customersCount", {
        header: t("settings.customers"),
        meta: { width: "7rem", align: "end" },
        cell: (c) => <span className="tabular-nums">{format.number(c.getValue())}</span>,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: c } }) => (
          <RowMenu
            items={[
              canUpdate &&
                !c.appliedToOrganization && {
                  label: t("settings.setDefault"),
                  icon: "check",
                  onClick: async () => {
                    await updateCampaign({
                      dunningCampaign: { id: c.id, appliedToOrganization: true },
                      updateMask: { paths: ["applied_to_organization"] },
                    });
                    await queryClient.invalidateQueries();
                    toast(t("common.saved"), { type: "success" });
                  },
                },
              canUpdate &&
                c.appliedToOrganization && {
                  label: t("settings.unsetDefault"),
                  icon: "close",
                  onClick: async () => {
                    await updateCampaign({
                      dunningCampaign: { id: c.id, appliedToOrganization: false },
                      updateMask: { paths: ["applied_to_organization"] },
                    });
                    await queryClient.invalidateQueries();
                    toast(t("common.saved"), { type: "success" });
                  },
                },
              canDelete && "separator",
              canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(c) },
            ]}
          />
        ),
      }),
    ],
    [col, t, format, canUpdate, canDelete, updateCampaign, queryClient],
  );
  const create = org.can("dunning_campaigns:create") && (
    <ButtonLink to="/o/$org/settings/dunning/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("dunning.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <PageHeader title={t("dunning.title")} description={t("dunning.description")} actions={create} />
      <Toolbar>
        <SearchField />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("dunning.title")}
          columns={columns}
          getRowId={(c) => c.id}
          onRowClick={(c) =>
            navigate({ to: "/o/$org/settings/dunning/$campaignId", params: { org: org.id, campaignId: c.id } })
          }
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="dunning"
                title={t("dunning.empty")}
                description={t("dunning.emptyHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("dunning.deleteHint")}
        confirmLabel={t("common.delete")}
        danger
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ dunningCampaignId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}
