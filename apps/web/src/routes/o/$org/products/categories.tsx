import { create } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type ListProductCategoriesResponse,
  type ProductCategory,
  ProductCategorySchema,
  ProductService,
} from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Button } from "@tanvo/ui/button";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow, QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { changedPaths, codeOf, FormSheet, str } from "../plans/-kit.tsx";
import { CatalogHeader } from "./-catalog.tsx";

export const Route = createFileRoute("/o/$org/products/categories")({
  validateSearch: listSearch,
  component: Categories,
});

const rows = (r: ListProductCategoriesResponse) => r.productCategories;

function Categories() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const q = useListSearch();
  const list = useList(ProductService.method.listProductCategories, { search: q }, rows);
  const [editing, setEditing] = useState<ProductCategory | "new" | null>(null);
  const [deleting, setDeleting] = useState<ProductCategory | null>(null);
  const del = useMutation(ProductService.method.deleteProductCategory);
  const canUpdate = org.can("product_categories:update");
  const canDelete = org.can("product_categories:delete");
  const col = columnsOf<ProductCategory>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{c.name}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{c.code}</span>
          </span>
        ),
      }),
      col.accessor("description", {
        header: t("common.description"),
        meta: { truncate: true },
        cell: (c) => <span className="text-fg-muted">{c.getValue()}</span>,
      }),
      col.accessor("productsCount", {
        header: t("products.productsCount"),
        meta: { width: "7rem", align: "end" },
      }),
      col.accessor((c) => dateOf(c.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: c } }) => (
          <RowMenu
            items={[
              canUpdate && { label: t("common.edit"), icon: "edit", onClick: () => setEditing(c) },
              canDelete && { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(c) },
            ]}
          />
        ),
      }),
    ],
    [col, t, canUpdate, canDelete],
  );
  const createButton = org.can("product_categories:create") && (
    <Button variant="primary" icon="add" onClick={() => setEditing("new")}>
      {t("products.categories.new")}
    </Button>
  );
  return (
    <Main>
      <CatalogHeader actions={createButton} />
      <Toolbar>
        <SearchField placeholder={t("products.searchPlaceholder")} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("products.tabs.categories")}
          columns={columns}
          getRowId={(c) => c.id}
          onRowClick={(c) => navigate({ to: "/o/$org/products", params: { org: org.id }, search: { category: c.id } })}
          empty={
            q ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="tag"
                title={t("products.categories.emptyTitle")}
                description={t("products.categories.emptyHint")}
                actions={createButton}
              />
            )
          }
          {...list.table}
        />
      )}
      {editing && <CategorySheet category={editing === "new" ? undefined : editing} onClose={() => setEditing(null)} />}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("products.categories.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await del.mutateAsync({ productCategoryId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("products.categories.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}

type CategoryValues = { name: string; code: string; description: string; invoiceDisplayName: string };

const fieldsOf: Partial<Record<keyof CategoryValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  invoiceDisplayName: ["invoice_display_name"],
};

function CategorySheet({ category, onClose }: { category?: ProductCategory; onClose: () => void }) {
  const t = useT();
  const queryClient = useQueryClient();
  const editing = !!category;
  const [codeTouched, setCodeTouched] = useState(editing);
  const server = useServerErrors((path) => path.replace(/^productCategory\./, ""));
  const createCategory = useMutation(ProductService.method.createProductCategory, { meta: { silent: true } });
  const updateCategory = useMutation(ProductService.method.updateProductCategory, { meta: { silent: true } });
  const [initial] = useState<CategoryValues>(() => ({
    name: category?.name ?? "",
    code: category?.code ?? "",
    description: category?.description ?? "",
    invoiceDisplayName: category?.invoiceDisplayName ?? "",
  }));
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const productCategory = create(ProductCategorySchema, {
        id: category?.id,
        name: v.name.trim(),
        code: v.code.trim(),
        description: str(v.description),
        invoiceDisplayName: str(v.invoiceDisplayName),
      });
      try {
        if (category) {
          const paths = changedPaths(fieldsOf, initial, v);
          if (paths.length === 0) return onClose();
          await updateCategory.mutateAsync({ productCategory, updateMask: { paths } });
        } else {
          await createCategory.mutateAsync({ productCategory });
        }
        await queryClient.invalidateQueries();
        toast(editing ? t("products.categories.updated") : t("products.categories.created"), { type: "success" });
        onClose();
      } catch (err) {
        server.capture(err);
      }
    },
  });
  const required = z.string().trim().min(1, t("common.required"));
  return (
    <ServerErrors value={server.value}>
      <FormSheet
        id="category-form"
        title={editing ? t("products.categories.edit") : t("products.categories.new")}
        description={t("products.categories.hint")}
        onClose={onClose}
        onSubmit={() => form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="category-form">
              {editing ? t("common.save") : t("common.create")}
            </form.SubmitButton>
          </form.AppForm>
        }
      >
        <FieldRow>
          <form.AppField
            name="name"
            validators={{ onBlur: required, onSubmit: required }}
            listeners={{
              onChange: ({ value }) => {
                if (!codeTouched) form.setFieldValue("code", codeOf(value));
              },
            }}
          >
            {(f) => <f.TextField label={t("common.name")} />}
          </form.AppField>
          <form.AppField
            name="code"
            validators={{ onBlur: required, onSubmit: required }}
            listeners={{ onChange: () => setCodeTouched(true) }}
          >
            {(f) => <f.TextField label={t("common.code")} mono />}
          </form.AppField>
        </FieldRow>
        <form.AppField name="invoiceDisplayName">
          {(f) => <f.TextField label={t("products.invoiceDisplayName")} optional />}
        </form.AppField>
        <form.AppField name="description">
          {(f) => <f.TextareaField label={t("common.description")} rows={3} optional />}
        </form.AppField>
      </FormSheet>
    </ServerErrors>
  );
}
