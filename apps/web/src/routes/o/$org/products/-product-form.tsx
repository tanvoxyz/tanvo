// The product form, in a sheet: creates a product or edits one.
import { create } from "@bufbuild/protobuf";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type Product, ProductSchema, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { changedPaths, codeOf, FormSheet, str } from "../plans/-kit.tsx";
import { type ProductTypeKey, productTypeEnum, productTypeKey } from "./-lib.ts";

type ProductValues = {
  name: string;
  code: string;
  description: string;
  invoiceDisplayName: string;
  type: ProductTypeKey;
  categoryId: string;
  metricId: string;
};

const NONE = "__none__";

const fieldsOf: Partial<Record<keyof ProductValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  invoiceDisplayName: ["invoice_display_name"],
  categoryId: ["product_category_id"],
};

/** Creates a product (product unset) or edits one; onSaved gets the saved product. */
export function ProductSheet({
  product,
  onClose,
  onSaved,
}: {
  product?: Product;
  onClose: () => void;
  onSaved?: (p: Product) => void;
}) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const editing = !!product;
  const [codeTouched, setCodeTouched] = useState(editing);
  const metrics = useQuery(
    BillableMetricService.method.listBillableMetrics,
    { pageSize: 1000 },
    { enabled: !editing && org.can("billable_metrics:read") },
  );
  const categories = useQuery(
    ProductService.method.listProductCategories,
    { pageSize: 1000 },
    { enabled: org.can("product_categories:read") },
  );
  const server = useServerErrors((path) => path.replace(/^product\./, "").replace(/^productCategoryId$/, "categoryId"));
  const createProduct = useMutation(ProductService.method.createProduct, { meta: { silent: true } });
  const updateProduct = useMutation(ProductService.method.updateProduct, { meta: { silent: true } });
  const [initial] = useState<ProductValues>(() => ({
    name: product?.name ?? "",
    code: product?.code ?? "",
    description: product?.description ?? "",
    invoiceDisplayName: product?.invoiceDisplayName ?? "",
    type: product ? productTypeKey(product.productType) : "metered",
    categoryId: product?.productCategoryId || NONE,
    metricId: product?.billableMetricId ?? "",
  }));
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const p = create(ProductSchema, {
        id: product?.id,
        name: v.name.trim(),
        code: v.code.trim(),
        description: str(v.description),
        invoiceDisplayName: str(v.invoiceDisplayName),
        productType: productTypeEnum(v.type),
        productCategoryId: v.categoryId === NONE ? undefined : v.categoryId,
        billableMetricId: !editing && v.type === "metered" ? str(v.metricId) : undefined,
      });
      try {
        let saved: Product | undefined;
        if (editing) {
          const paths = changedPaths(fieldsOf, initial, v);
          if (paths.length === 0) return onClose();
          saved = (await updateProduct.mutateAsync({ product: p, updateMask: { paths } })).product;
        } else {
          saved = (await createProduct.mutateAsync({ product: p })).product;
        }
        await queryClient.invalidateQueries();
        toast(editing ? t("products.updated") : t("products.created"), { type: "success" });
        onClose();
        if (saved) onSaved?.(saved);
      } catch (err) {
        server.capture(err);
      }
    },
  });
  const type = useStore(form.store, (s) => s.values.type);
  const required = z.string().trim().min(1, t("common.required"));
  return (
    <ServerErrors value={server.value}>
      <FormSheet
        id="product-form"
        title={editing ? t("products.edit") : t("products.new")}
        description={editing ? undefined : t("products.formHint")}
        onClose={onClose}
        onSubmit={() => form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="product-form">{editing ? t("common.save") : t("common.create")}</form.SubmitButton>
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
        {editing ? (
          <Field label={t("products.type")} description={t("products.typeLocked")}>
            <span className="text-body text-fg">{t(`products.types.${type}`)}</span>
          </Field>
        ) : (
          <form.AppField name="type">
            {(f) => (
              <f.RadioField
                label={t("products.type")}
                cards
                options={[
                  {
                    value: "metered",
                    label: t("products.types.metered"),
                    description: t("products.types.meteredHint"),
                  },
                  { value: "fixed", label: t("products.types.fixed"), description: t("products.types.fixedHint") },
                ]}
              />
            )}
          </form.AppField>
        )}
        {!editing && type === "metered" && (
          <form.AppField
            name="metricId"
            validators={{
              onSubmit: ({ value, fieldApi }) =>
                fieldApi.form.getFieldValue("type") === "metered" && !value ? t("common.required") : undefined,
            }}
          >
            {(f) => (
              <f.ComboboxField
                label={t("products.metric")}
                description={t("products.metricHint")}
                items={(metrics.data?.billableMetrics ?? []).map((m) => ({ value: m.id, label: m.name, hint: m.code }))}
                placeholder={t("common.select")}
              />
            )}
          </form.AppField>
        )}
        {org.can("product_categories:read") && (
          <form.AppField name="categoryId">
            {(f) => (
              <f.SelectField
                label={t("products.category")}
                optional
                options={[
                  { value: NONE, label: t("products.noCategory") },
                  ...(categories.data?.productCategories ?? []).map((c) => ({
                    value: c.id,
                    label: c.name,
                    hint: c.code,
                  })),
                ]}
              />
            )}
          </form.AppField>
        )}
        <form.AppField name="invoiceDisplayName">
          {(f) => (
            <f.TextField
              label={t("products.invoiceDisplayName")}
              description={t("products.invoiceDisplayNameHint")}
              optional
            />
          )}
        </form.AppField>
        <form.AppField name="description">
          {(f) => <f.TextareaField label={t("common.description")} rows={3} optional />}
        </form.AppField>
      </FormSheet>
    </ServerErrors>
  );
}
