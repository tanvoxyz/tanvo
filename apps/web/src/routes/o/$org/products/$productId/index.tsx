import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type ProductFilter, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Loader } from "@tanvo/ui/loader";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { orDash } from "../../plans/-kit.tsx";
import { FilterSheet } from "../-filter-form.tsx";
import { productTypeKey } from "../-lib.ts";

export const Route = createFileRoute("/o/$org/products/$productId/")({
  component: ProductOverview,
});

function ProductOverview() {
  const t = useT();
  const org = useOrg();
  const { productId } = Route.useParams();
  const { data } = useSuspenseQuery(ProductService.method.getProduct, { productId });
  const p = data.product!;
  const metered = productTypeKey(p.productType) === "metered";
  const metric = useQuery(
    BillableMetricService.method.getBillableMetric,
    { billableMetricId: p.billableMetricId },
    { enabled: metered && !!p.billableMetricId && org.can("billable_metrics:read") },
  ).data?.billableMetric;
  const category = useQuery(
    ProductService.method.getProductCategory,
    { productCategoryId: p.productCategoryId },
    { enabled: !!p.productCategoryId && org.can("product_categories:read") },
  ).data?.productCategory;
  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("products.details")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("products.type"), value: t(`products.types.${productTypeKey(p.productType)}`) },
                metered && {
                  label: t("products.metric"),
                  value: metric ? (
                    <Link
                      to="/o/$org/billable-metrics/$metricId"
                      params={{ org: org.id, metricId: metric.id }}
                      className="text-accent-fg hover:underline"
                    >
                      {metric.name}
                    </Link>
                  ) : (
                    <Code>{p.billableMetricId}</Code>
                  ),
                },
                { label: t("products.category"), value: orDash(category?.name ?? p.productCategoryId) },
                { label: t("products.invoiceDisplayName"), value: orDash(p.invoiceDisplayName) },
                p.description ? { label: t("common.description"), value: p.description } : null,
              ]}
            />
          </Card>
        </Section>
        {metered && (
          <Filters productId={p.id} metricFilters={metric?.filters ?? []} canRead={org.can("product_filters:read")} />
        )}
      </div>
      <Card>
        <DescriptionList
          items={[
            { label: t("common.code"), value: <Code>{p.code}</Code> },
            { label: t("common.id"), value: <span className="font-mono text-caption">{p.id}</span> },
            { label: t("common.createdAt"), value: <DateTime value={dateOf(p.createdAt)} time /> },
            { label: t("common.updatedAt"), value: <DateTime value={dateOf(p.updatedAt)} time /> },
          ]}
        />
      </Card>
    </div>
  );
}

function Filters({
  productId,
  metricFilters,
  canRead,
}: {
  productId: string;
  metricFilters: Parameters<typeof FilterSheet>[0]["metricFilters"];
  canRead: boolean;
}) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const list = useQuery(ProductService.method.listProductFilters, { productId, pageSize: 1000 }, { enabled: canRead });
  const [editing, setEditing] = useState<ProductFilter | "new" | null>(null);
  const [deleting, setDeleting] = useState<ProductFilter | null>(null);
  const del = useMutation(ProductService.method.deleteProductFilter);
  if (!canRead) return null;
  const canCreate = org.can("product_filters:create") && metricFilters.length > 0;
  const filters = list.data?.filters ?? [];
  return (
    <Section
      title={t("products.filters.title")}
      description={t("products.filters.sectionHint")}
      actions={
        canCreate && (
          <Button size="sm" icon="add" onClick={() => setEditing("new")}>
            {t("products.filters.new")}
          </Button>
        )
      }
    >
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : list.isPending ? (
        <Loader compact className="min-h-20" />
      ) : filters.length === 0 ? (
        <Card>
          <EmptyState
            compact
            icon="filter"
            title={t("products.filters.emptyTitle")}
            description={metricFilters.length ? t("products.filters.emptyHint") : t("products.filters.noMetricFilters")}
          />
        </Card>
      ) : (
        <Card padded={false}>
          <ul className="divide-y divide-divider">
            {filters.map((f) => (
              <li key={f.id} className="flex items-start gap-4 px-4 py-3">
                <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                  <span className="flex items-baseline gap-2">
                    <span className="truncate font-medium text-fg">{f.name}</span>
                    <span className="truncate font-mono text-caption text-fg-muted">{f.code}</span>
                  </span>
                  <span className="flex flex-wrap gap-1">
                    {f.values.map((v) => (
                      <Badge key={`${v.key}=${v.value}`}>
                        <span className="font-mono">
                          {v.key}: {v.value || t("plans.charges.anyValue")}
                        </span>
                      </Badge>
                    ))}
                  </span>
                </div>
                <RowMenu
                  items={[
                    org.can("product_filters:update") && {
                      label: t("common.edit"),
                      icon: "edit",
                      onClick: () => setEditing(f),
                    },
                    org.can("product_filters:delete") && {
                      label: t("common.delete"),
                      icon: "delete",
                      danger: true,
                      onClick: () => setDeleting(f),
                    },
                  ]}
                />
              </li>
            ))}
          </ul>
        </Card>
      )}
      {editing && (
        <FilterSheet
          productId={productId}
          metricFilters={metricFilters}
          filter={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("products.filters.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await del.mutateAsync({ productId, filterId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("products.filters.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Section>
  );
}
