import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type InvoiceCustomSection,
  InvoiceCustomSectionService,
  InvoiceCustomSectionType,
  type ListInvoiceCustomSectionsResponse,
} from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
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
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FormDialog } from "../-layout.tsx";
import { changedPaths, str } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/settings/invoices/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => ({ q: search.q ?? "" }),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, InvoiceCustomSectionService.method.listInvoiceCustomSections, {
      search: deps.q,
    }),
  component: CustomSections,
});

const rows = (r: ListInvoiceCustomSectionsResponse) => r.invoiceCustomSections;

function CustomSections() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const q = useListSearch();
  const list = useList(InvoiceCustomSectionService.method.listInvoiceCustomSections, { search: q }, rows);
  const [editing, setEditing] = useState<InvoiceCustomSection | "new" | null>(null);
  const [deleting, setDeleting] = useState<InvoiceCustomSection | null>(null);
  const remove = useMutation(InvoiceCustomSectionService.method.deleteInvoiceCustomSection);
  const canUpdate = org.can("invoice_custom_sections:update");
  const canDelete = org.can("invoice_custom_sections:delete");
  const col = columnsOf<InvoiceCustomSection>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: s } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="flex items-center gap-2 truncate font-medium text-fg">
              {s.name}
              {s.sectionType === InvoiceCustomSectionType.SYSTEM_GENERATED && (
                <Badge>{t("settings.systemGenerated")}</Badge>
              )}
            </span>
            <span className="truncate font-mono text-caption text-fg-subtle">{s.code}</span>
          </span>
        ),
      }),
      col.accessor("displayName", {
        header: t("settings.sectionDisplayName"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((s) => dateOf(s.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: s } }) => (
          <RowMenu
            items={[
              canUpdate && { label: t("common.edit"), icon: "edit", onClick: () => setEditing(s) },
              canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(s) },
            ]}
          />
        ),
      }),
    ],
    [col, t, canUpdate, canDelete],
  );
  const create = org.can("invoice_custom_sections:create") && (
    <Button variant="primary" size="sm" icon="add" onClick={() => setEditing("new")}>
      {t("settings.newSection")}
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
          aria-label={t("settings.customSections")}
          columns={columns}
          getRowId={(s) => s.id}
          onRowClick={canUpdate ? (s) => setEditing(s) : undefined}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="invoices"
                title={t("settings.noSections")}
                description={t("settings.noEntitySectionsHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
      {editing && (
        <SectionDialog
          key={editing === "new" ? "new" : editing.id}
          section={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("settings.sectionDeleteHint")}
        confirmLabel={t("common.delete")}
        danger
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ invoiceCustomSectionId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </>
  );
}

const fields = {
  name: "name",
  displayName: "display_name",
  details: "details",
  description: "description",
} as const;

function SectionDialog({ section, onClose }: { section?: InvoiceCustomSection; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const create = useMutation(InvoiceCustomSectionService.method.createInvoiceCustomSection, { meta: { silent: true } });
  const update = useMutation(InvoiceCustomSectionService.method.updateInvoiceCustomSection, { meta: { silent: true } });
  const initial = {
    code: section?.code ?? "",
    name: section?.name ?? "",
    displayName: section?.displayName ?? "",
    details: section?.details ?? "",
    description: section?.description ?? "",
  };
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const values = {
        name: str(v.name),
        displayName: str(v.displayName),
        details: str(v.details),
        description: str(v.description),
      };
      try {
        if (section) {
          const paths = changedPaths(initial, v, fields);
          if (paths.length)
            await update.mutateAsync({ invoiceCustomSection: { ...values, id: section.id }, updateMask: { paths } });
        } else {
          await create.mutateAsync({ invoiceCustomSection: { ...values, code: str(v.code) } });
        }
        await queryClient.invalidateQueries();
        toast(t(section ? "common.saved" : "settings.sectionCreated"), { type: "success" });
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
        id="section-form"
        size="lg"
        title={section ? t("settings.editSection") : t("settings.newSection")}
        description={t("settings.sectionDialogHint")}
        onClose={onClose}
        onSubmit={() => void form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="section-form">{section ? t("common.save") : t("common.create")}</form.SubmitButton>
          </form.AppForm>
        }
      >
        <FieldRow>
          <form.AppField name="name" validators={required}>
            {(f) => <f.TextField label={t("common.name")} autoFocus />}
          </form.AppField>
          <form.AppField name="code" validators={section ? undefined : required}>
            {(f) => <f.TextField label={t("common.code")} mono disabled={!!section} />}
          </form.AppField>
        </FieldRow>
        <form.AppField name="description">
          {(f) => <f.TextField label={t("common.description")} optional />}
        </form.AppField>
        <form.AppField name="displayName" validators={{ onChange: z.string().max(255) }}>
          {(f) => (
            <f.TextField
              label={t("settings.sectionDisplayName")}
              description={t("settings.sectionDisplayNameHint")}
              optional
            />
          )}
        </form.AppField>
        <form.AppField name="details" validators={{ onChange: z.string().max(4096) }}>
          {(f) => <f.TextareaField label={t("settings.sectionDetails")} rows={6} optional />}
        </form.AppField>
        <form.Subscribe selector={(s) => [s.values.displayName, s.values.details] as const}>
          {([title, details]) =>
            (title || details) && (
              <div className="flex flex-col gap-1 rounded-md border border-dashed border-border bg-fill-subtle p-4">
                <span className="text-overline text-fg-subtle uppercase">{t("settings.preview")}</span>
                {title && <span className="font-medium text-fg">{title}</span>}
                {details && <span className="whitespace-pre-wrap text-callout text-fg-muted">{details}</span>}
              </div>
            )
          }
        </form.Subscribe>
      </FormDialog>
    </ServerErrors>
  );
}
