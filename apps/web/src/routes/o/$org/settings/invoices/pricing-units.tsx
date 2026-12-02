import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type ListPricingUnitsResponse,
  type PricingUnit,
  PricingUnitService,
} from "@tanvo/proto/tanvo/catalog/v1/pricing_unit_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FormDialog } from "../-layout.tsx";
import { changedPaths, str } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/settings/invoices/pricing-units")({
  validateSearch: listSearch,
  component: PricingUnits,
});

const rows = (r: ListPricingUnitsResponse) => r.pricingUnits;

function PricingUnits() {
  const t = useT();
  const org = useOrg();
  const q = useListSearch();
  const list = useList(PricingUnitService.method.listPricingUnits, { search: q }, rows);
  const [editing, setEditing] = useState<PricingUnit | "new" | null>(null);
  const [deleting, setDeleting] = useState<PricingUnit | null>(null);
  const canUpdate = org.can("pricing_units:update");
  const canDelete = org.can("pricing_units:delete");
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const remove = useMutation(PricingUnitService.method.deletePricingUnit, { meta: { silent: true } });
  const col = columnsOf<PricingUnit>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: u } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{u.name}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{u.code}</span>
          </span>
        ),
      }),
      col.accessor("shortName", {
        header: t("settings.unitShortName"),
        meta: { width: "8rem" },
        cell: (c) => <Badge>{c.getValue()}</Badge>,
      }),
      col.accessor("description", {
        header: t("common.description"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((u) => dateOf(u.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: u } }) => (
          <RowMenu
            items={[
              canUpdate && { label: t("common.edit"), icon: "edit", onClick: () => setEditing(u) },
              canUpdate && canDelete && "separator",
              canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(u) },
            ]}
          />
        ),
      }),
    ],
    [col, t, canUpdate, canDelete],
  );
  const create = org.can("pricing_units:create") && (
    <Button variant="primary" size="sm" icon="add" onClick={() => setEditing("new")}>
      {t("settings.newUnit")}
    </Button>
  );
  return (
    <>
      <Toolbar className="pt-4" actions={create}>
        <SearchField />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("settings.pricingUnits")}
          columns={columns}
          getRowId={(u) => u.id}
          onRowClick={canUpdate ? (u) => setEditing(u) : undefined}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="tag"
                title={t("settings.noUnits")}
                description={t("settings.noUnitsHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
      {editing && (
        <UnitDialog
          key={editing === "new" ? "new" : editing.id}
          unit={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("settings.unitDeleteHint")}
        confirmLabel={t("common.delete")}
        danger
        onConfirm={async () => {
          if (!deleting) return;
          try {
            await remove.mutateAsync({ pricingUnitId: deleting.id });
            await queryClient.invalidateQueries();
            toast(t("common.deleted"), { type: "success" });
          } catch (err) {
            errors.capture(err);
          }
          setDeleting(null);
        }}
      />
    </>
  );
}

const fields = { name: "name", shortName: "short_name", description: "description" } as const;

function UnitDialog({ unit, onClose }: { unit?: PricingUnit; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const create = useMutation(PricingUnitService.method.createPricingUnit, { meta: { silent: true } });
  const update = useMutation(PricingUnitService.method.updatePricingUnit, { meta: { silent: true } });
  const initial = {
    code: unit?.code ?? "",
    name: unit?.name ?? "",
    shortName: unit?.shortName ?? "",
    description: unit?.description ?? "",
  };
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const values = { name: str(v.name), shortName: str(v.shortName), description: str(v.description) };
      try {
        if (unit) {
          const paths = changedPaths(initial, v, fields);
          if (paths.length)
            await update.mutateAsync({ pricingUnit: { ...values, id: unit.id }, updateMask: { paths } });
        } else {
          await create.mutateAsync({ pricingUnit: { ...values, code: str(v.code) } });
        }
        await queryClient.invalidateQueries();
        toast(t(unit ? "common.saved" : "settings.unitCreated"), { type: "success" });
        onClose();
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const required = { onBlur: z.string().trim().min(1, t("common.required")) };
  return (
    <ServerErrors value={errors.value}>
      <FormDialog
        id="unit-form"
        title={unit ? t("settings.editUnit") : t("settings.newUnit")}
        description={t("settings.unitDialogHint")}
        onClose={onClose}
        onSubmit={() => void form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="unit-form">{unit ? t("common.save") : t("common.create")}</form.SubmitButton>
          </form.AppForm>
        }
      >
        <FieldRow>
          <form.AppField name="name" validators={required}>
            {(f) => <f.TextField label={t("common.name")} autoFocus />}
          </form.AppField>
          <form.AppField name="code" validators={unit ? undefined : required}>
            {(f) => <f.TextField label={t("common.code")} mono disabled={!!unit} />}
          </form.AppField>
        </FieldRow>
        <form.AppField
          name="shortName"
          validators={{
            onBlur: z.string().trim().min(1, t("common.required")).max(3, t("settings.unitShortNameInvalid")),
          }}
        >
          {(f) => (
            <f.TextField
              label={t("settings.unitShortName")}
              description={t("settings.unitShortNameHint")}
              maxLength={3}
            />
          )}
        </form.AppField>
        <form.AppField name="description">
          {(f) => <f.TextareaField label={t("common.description")} rows={3} optional />}
        </form.AppField>
      </FormDialog>
    </ServerErrors>
  );
}
