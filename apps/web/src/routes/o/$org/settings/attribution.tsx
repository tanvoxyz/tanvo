import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type ListUsageAttributionTypesResponse,
  UsageAttributionRole,
  UsageAttributionService,
  type UsageAttributionType,
} from "@tanvo/proto/tanvo/attribution/v1/attribution_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { FormDialog } from "./-layout.tsx";
import { changedPaths, str } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/settings/attribution")({
  validateSearch: listSearch,
  component: Attribution,
});

const rows = (r: ListUsageAttributionTypesResponse) => r.usageAttributionTypes;

function Attribution() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const q = useListSearch();
  const list = useList(UsageAttributionService.method.listUsageAttributionTypes, { search: q }, rows);
  const [editing, setEditing] = useState<UsageAttributionType | "new" | null>(null);
  const [deleting, setDeleting] = useState<UsageAttributionType | null>(null);
  const remove = useMutation(UsageAttributionService.method.deleteUsageAttributionType);
  const canUpdate = org.can("usage_attribution_types:update");
  const canDelete = org.can("usage_attribution_types:delete");
  const col = columnsOf<UsageAttributionType>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: a } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{a.name || a.code}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{a.code}</span>
          </span>
        ),
      }),
      col.accessor("role", {
        header: t("settings.attributionRole"),
        meta: { width: "9rem" },
        cell: (c) =>
          c.getValue() === UsageAttributionRole.HIERARCHICAL ? (
            <Badge tone="violet">{t("settings.roleHierarchical")}</Badge>
          ) : (
            <Badge>{t("settings.roleFlat")}</Badge>
          ),
      }),
      col.accessor("parentCode", {
        header: t("settings.attributionParent"),
        meta: { width: "10rem" },
        cell: (c) => <span className="font-mono text-caption">{c.getValue() || "—"}</span>,
      }),
      col.accessor("attributionKeys", {
        header: t("settings.attributionKeys"),
        meta: { truncate: true },
        cell: (c) => <span className="font-mono text-caption">{c.getValue().join(", ")}</span>,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: a } }) => (
          <RowMenu
            items={[
              canUpdate && { label: t("common.edit"), icon: "edit", onClick: () => setEditing(a) },
              canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(a) },
            ]}
          />
        ),
      }),
    ],
    [col, t, canUpdate, canDelete],
  );
  const create = org.can("usage_attribution_types:create") && (
    <Button variant="primary" icon="add" onClick={() => setEditing("new")}>
      {t("settings.newAttribution")}
    </Button>
  );
  return (
    <Main>
      <PageHeader title={t("settings.attribution")} description={t("settings.attributionHint")} actions={create} />
      <Toolbar>
        <SearchField />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("settings.attribution")}
          columns={columns}
          getRowId={(a) => a.id}
          onRowClick={canUpdate ? (a) => setEditing(a) : undefined}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="tag"
                title={t("settings.noAttribution")}
                description={t("settings.noAttributionHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
      {editing && (
        <AttributionDialog
          key={editing === "new" ? "new" : editing.id}
          type={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name || deleting?.code || "" })}
        description={t("settings.attributionDeleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ usageAttributionTypeId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}

const keys = (s: string) =>
  s
    .split(/[\s,]+/)
    .map((k) => k.trim())
    .filter(Boolean);

const fields = {
  code: "code",
  name: "name",
  description: "description",
  attributionKeys: "attribution_keys",
  role: "role",
  parentId: "parent_id",
} as const;

function AttributionDialog({ type, onClose }: { type?: UsageAttributionType; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const create = useMutation(UsageAttributionService.method.createUsageAttributionType, { meta: { silent: true } });
  const update = useMutation(UsageAttributionService.method.updateUsageAttributionType, { meta: { silent: true } });
  const parents = useQuery(UsageAttributionService.method.listUsageAttributionTypes, { pageSize: 1000 });
  const initial = {
    code: type?.code ?? "",
    name: type?.name ?? "",
    description: type?.description ?? "",
    attributionKeys: type?.attributionKeys.join(", ") ?? "",
    role: (type?.role === UsageAttributionRole.HIERARCHICAL ? "hierarchical" : "flat") as "hierarchical" | "flat",
    parentId: type?.parentId ?? "",
  };
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const hierarchical = v.role === "hierarchical";
      const values = {
        code: str(v.code),
        name: str(v.name),
        description: str(v.description),
        attributionKeys: keys(v.attributionKeys),
        role: hierarchical ? UsageAttributionRole.HIERARCHICAL : UsageAttributionRole.FLAT,
        parentId: hierarchical ? str(v.parentId) : undefined,
      };
      try {
        if (type) {
          const paths = changedPaths(initial, v, fields);
          if (paths.includes("role") && !hierarchical && initial.parentId) paths.push("parent_id");
          if (paths.length)
            await update.mutateAsync({
              usageAttributionType: { ...values, id: type.id },
              updateMask: { paths: [...new Set(paths)] },
            });
        } else {
          await create.mutateAsync({ usageAttributionType: values });
        }
        await queryClient.invalidateQueries();
        toast(t(type ? "common.saved" : "settings.attributionCreated"), { type: "success" });
        onClose();
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const others = (parents.data?.usageAttributionTypes ?? []).filter((p) => p.id !== type?.id);
  return (
    <ServerErrors value={errors.value}>
      <FormDialog
        id="attribution-form"
        title={type ? t("settings.editAttribution") : t("settings.newAttribution")}
        description={t("settings.attributionDialogHint")}
        onClose={onClose}
        onSubmit={() => void form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="attribution-form">
              {type ? t("common.save") : t("common.create")}
            </form.SubmitButton>
          </form.AppForm>
        }
      >
        <FieldRow>
          <form.AppField name="name">
            {(f) => <f.TextField label={t("common.name")} optional autoFocus />}
          </form.AppField>
          <form.AppField name="code" validators={{ onBlur: z.string().trim().min(1, t("common.required")) }}>
            {(f) => <f.TextField label={t("common.code")} description={t("settings.attributionCodeHint")} mono />}
          </form.AppField>
        </FieldRow>
        <form.AppField name="description">
          {(f) => <f.TextField label={t("common.description")} optional />}
        </form.AppField>
        <form.AppField
          name="attributionKeys"
          validators={{
            onBlur: z.string().refine((s) => {
              const k = keys(s);
              return k.length >= 1 && k.length <= 4 && new Set(k).size === k.length;
            }, t("settings.attributionKeysInvalid")),
          }}
        >
          {(f) => (
            <f.TextField
              label={t("settings.attributionKeys")}
              description={t("settings.attributionKeysHint")}
              placeholder="team_id, project_id"
              mono
            />
          )}
        </form.AppField>
        <form.AppField name="role">
          {(f) => (
            <f.RadioField
              label={t("settings.attributionRole")}
              cards
              options={[
                { value: "flat", label: t("settings.roleFlat"), description: t("settings.roleFlatHint") },
                {
                  value: "hierarchical",
                  label: t("settings.roleHierarchical"),
                  description: t("settings.roleHierarchicalHint"),
                },
              ]}
            />
          )}
        </form.AppField>
        <form.Subscribe selector={(s) => s.values.role}>
          {(role) =>
            role === "hierarchical" && (
              <form.AppField name="parentId">
                {(f) => (
                  <f.SelectField
                    label={t("settings.attributionParent")}
                    description={t("settings.attributionParentHint")}
                    optional
                    options={[
                      { value: "", label: t("common.none") },
                      ...others.map((p) => ({ value: p.id, label: p.name || p.code, hint: p.code })),
                    ]}
                  />
                )}
              </form.AppField>
            )
          }
        </form.Subscribe>
      </FormDialog>
    </ServerErrors>
  );
}
