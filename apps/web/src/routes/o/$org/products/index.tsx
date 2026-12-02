import { useQuery } from "@connectrpc/connect-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type ListProductsResponse, type Product, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime } from "@tanvo/ui/money";
import { Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FilterSelect, filterSearch, orDash, useFilter } from "../plans/-kit.tsx";
import { ProductRowMenu } from "./-actions.tsx";
import { CatalogHeader } from "./-catalog.tsx";
import { productTypeKey, productTypeKeys } from "./-lib.ts";
import { ProductSheet } from "./-product-form.tsx";

/** The search of the page: its filters. */
const search = filterSearch(["type", "category"]);

export const Route = createFileRoute("/o/$org/products/")({
  validateSearch: search,
  loaderDeps: ({ search: s }) => search(s),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, ProductService.method.listProducts, {
      search: deps.q,
      filter: productFilter(deps),
    }),
  component: Products,
});

const rows = (r: ListProductsResponse) => r.products;

/** The category filter value of the products without a category. */
const UNCATEGORIZED = "none";

/** The filter of the products list for the page's filters. */
function productFilter({ type = "", category = "" }: { type?: string; category?: string }): string {
  return [
    (productTypeKeys as readonly string[]).includes(type) && `product_type = "${type.toUpperCase()}"`,
    category === UNCATEGORIZED
      ? "without_product_category = true"
      : category && `product_category_id = "${category.replace(/"/g, "")}"`,
  ]
    .filter(Boolean)
    .join(" AND ");
}

function Products() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const type = useFilter("type");
  const category = useFilter("category");
  const [creating, setCreating] = useState(false);
  const categories = useQuery(
    ProductService.method.listProductCategories,
    { pageSize: 1000 },
    { enabled: org.can("product_categories:read") },
  );
  const categoryName = useMemo(
    () => new Map((categories.data?.productCategories ?? []).map((c) => [c.id, c.name])),
    [categories.data],
  );
  const filter = productFilter({ type, category });
  const list = useList(ProductService.method.listProducts, { search: q, filter }, rows);
  const col = columnsOf<Product>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: p } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="productCatalog" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-fg">{p.name}</span>
              <span className="truncate font-mono text-caption text-fg-subtle">{p.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "type",
        header: t("products.type"),
        meta: { width: "8rem" },
        cell: ({ row: { original: p } }) => {
          const k = productTypeKey(p.productType);
          return <Badge tone={k === "fixed" ? "violet" : "info"}>{t(`products.types.${k}`)}</Badge>;
        },
      }),
      col.display({
        id: "category",
        header: t("products.category"),
        meta: { width: "12rem", truncate: true },
        cell: ({ row: { original: p } }) =>
          orDash(p.productCategoryId && (categoryName.get(p.productCategoryId) ?? p.productCategoryId)),
      }),
      col.accessor("filtersCount", {
        header: t("products.filtersCount"),
        meta: { width: "7rem", align: "end" },
      }),
      col.accessor((p) => dateOf(p.createdAt), {
        id: "createdAt",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: p } }) => <ProductRowMenu product={p} />,
      }),
    ],
    [col, t, categoryName],
  );

  const createButton = org.can("products:create") && (
    <Button variant="primary" icon="add" onClick={() => setCreating(true)}>
      {t("products.new")}
    </Button>
  );
  const filtered = !!(q || type || category);
  const open = (p: Product) =>
    navigate({ to: "/o/$org/products/$productId", params: { org: org.id, productId: p.id } });

  return (
    <Main>
      <CatalogHeader actions={createButton} />
      <Toolbar>
        <SearchField placeholder={t("products.searchPlaceholder")} />
        <FilterSelect
          name="type"
          label={t("products.type")}
          allLabel={t("products.allTypes")}
          options={productTypeKeys.map((k) => ({ value: k, label: t(`products.types.${k}`) }))}
        />
        {org.can("product_categories:read") && (
          <FilterSelect
            name="category"
            label={t("products.category")}
            allLabel={t("products.allCategories")}
            options={[
              { value: UNCATEGORIZED, label: t("products.noCategory") },
              ...(categories.data?.productCategories ?? []).map((c) => ({ value: c.id, label: c.name })),
            ]}
          />
        )}
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("products.title")}
          columns={columns}
          getRowId={(p) => p.id}
          onRowClick={open}
          empty={
            filtered ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="productCatalog"
                title={t("products.emptyTitle")}
                description={t("products.emptyHint")}
                actions={createButton}
              />
            )
          }
          {...list.table}
        />
      )}
      {creating && <ProductSheet onClose={() => setCreating(false)} onSaved={open} />}
    </Main>
  );
}
