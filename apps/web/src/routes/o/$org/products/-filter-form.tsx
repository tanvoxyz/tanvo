// The product filter form, in a sheet: a priced subset of a metered
// product's events, by the values of its metric's filters.
import { create } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import type { MetricFilter } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { type ProductFilter, ProductFilterSchema, ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { changedPaths, codeOf, FormSheet, MultiPicker, str } from "../plans/-kit.tsx";
import { ALL_VALUES } from "../plans/-lib.ts";
import { filterValuesList, filterValuesOf } from "./-lib.ts";

type FilterValues = {
  name: string;
  code: string;
  description: string;
  invoiceDisplayName: string;
  values: Record<string, string[]>;
};

const fieldsOf: Partial<Record<keyof FilterValues, string[]>> = {
  name: ["name"],
  code: ["code"],
  description: ["description"],
  invoiceDisplayName: ["invoice_display_name"],
  values: ["values"],
};

/** Creates a filter of the product (filter unset) or edits one. */
export function FilterSheet({
  productId,
  metricFilters,
  filter,
  onClose,
}: {
  productId: string;
  metricFilters: readonly MetricFilter[];
  filter?: ProductFilter;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const editing = !!filter;
  const [codeTouched, setCodeTouched] = useState(editing);
  const server = useServerErrors((path) => path.replace(/^filter\./, ""));
  const createFilter = useMutation(ProductService.method.createProductFilter, { meta: { silent: true } });
  const updateFilter = useMutation(ProductService.method.updateProductFilter, { meta: { silent: true } });
  const [initial] = useState<FilterValues>(() => ({
    name: filter?.name ?? "",
    code: filter?.code ?? "",
    description: filter?.description ?? "",
    invoiceDisplayName: filter?.invoiceDisplayName ?? "",
    values: filterValuesOf(filter?.values ?? []),
  }));
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value: v }) => {
      const pf = create(ProductFilterSchema, {
        id: filter?.id,
        name: v.name.trim(),
        code: v.code.trim(),
        description: str(v.description),
        invoiceDisplayName: str(v.invoiceDisplayName),
        values: filterValuesList(v.values),
      });
      try {
        if (filter) {
          const paths = changedPaths(fieldsOf, initial, v);
          if (paths.length === 0) return onClose();
          await updateFilter.mutateAsync({ productId, filter: pf, updateMask: { paths } });
        } else {
          await createFilter.mutateAsync({ productId, filter: pf });
        }
        await queryClient.invalidateQueries();
        toast(t("common.saved"), { type: "success" });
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
        id="product-filter-form"
        title={editing ? t("products.filters.edit") : t("products.filters.new")}
        description={t("products.filters.hint")}
        onClose={onClose}
        onSubmit={() => form.handleSubmit()}
        submit={
          <form.AppForm>
            <form.SubmitButton form="product-filter-form">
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
        <form.Field
          name="values"
          validators={{
            onSubmit: ({ value }) =>
              Object.values(value).some((vs) => vs.length) ? undefined : t("products.filters.valuesRequired"),
          }}
        >
          {(f) => (
            <Field
              label={t("products.filters.values")}
              description={t("products.filters.valuesHint")}
              error={f.state.meta.errors[0] as string | undefined}
            >
              <div className="flex flex-col gap-3">
                {metricFilters.map((mf) => {
                  const picked = f.state.value[mf.key] ?? [];
                  return (
                    <div key={mf.key} className="flex flex-col gap-1.5">
                      <span className="font-mono text-caption text-fg-muted">{mf.key}</span>
                      <MultiPicker
                        aria-label={mf.key}
                        items={[
                          { value: ALL_VALUES, label: t("plans.charges.anyValue") },
                          ...mf.values.map((v) => ({ value: v, label: v })),
                        ]}
                        value={picked}
                        onChange={(next) => {
                          // Any value stands alone: picking it drops the others, and the reverse.
                          const added = next.find((x) => !picked.includes(x));
                          const vs =
                            added === ALL_VALUES ? [ALL_VALUES] : added ? next.filter((x) => x !== ALL_VALUES) : next;
                          f.handleChange({ ...f.state.value, [mf.key]: vs });
                        }}
                        placeholder={t("plans.charges.pickValues")}
                      />
                    </div>
                  );
                })}
              </div>
            </Field>
          )}
        </form.Field>
        <form.AppField name="invoiceDisplayName">
          {(f) => <f.TextField label={t("products.invoiceDisplayName")} optional />}
        </form.AppField>
        <form.AppField name="description">
          {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
        </form.AppField>
      </FormSheet>
    </ServerErrors>
  );
}
