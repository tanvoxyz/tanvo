// The dialog mapping an object or a collection to a provider item: the item
// picked from those fetched, or its ID, name and account code typed in; the
// NetSuite tax fields; the NetSuite currency IDs.
import { useQuery } from "@connectrpc/connect-query";
import { IntegrationCategory } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import {
  CollectionMappingType,
  IntegrationItemType,
  IntegrationService,
} from "@tanvo/proto/tanvo/integration/v1/integration_pb";
import { Button } from "@tanvo/ui/button";
import { Combobox } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { useI18n, useT } from "@tanvo/ui/i18n";
import type { ReactNode } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { FieldRow } from "~/components/page.tsx";
import { currencyItems } from "~/lib/options.ts";
import { FormDialog } from "../../-layout.tsx";
import { changedPaths } from "../../-lib.ts";
import type { ProviderInfo } from "../-providers.ts";

/** The values of the mapping dialog. */
export type ExternalValues = {
  externalId: string;
  externalName: string;
  externalAccountCode: string;
  taxNexus: string;
  taxType: string;
  taxCode: string;
  currencies: { currency: string; value: string }[];
};

/** The values of a mapping, or of a new one. */
export function externalValues(
  m?: Partial<Omit<ExternalValues, "currencies">> & { currencies?: Record<string, string> },
): ExternalValues {
  return {
    externalId: m?.externalId ?? "",
    externalName: m?.externalName ?? "",
    externalAccountCode: m?.externalAccountCode ?? "",
    taxNexus: m?.taxNexus ?? "",
    taxType: m?.taxType ?? "",
    taxCode: m?.taxCode ?? "",
    currencies: Object.entries(m?.currencies ?? {}).map(([currency, value]) => ({ currency, value })),
  };
}

const paths: Partial<Record<keyof ExternalValues, string>> = {
  externalId: "external_id",
  externalName: "external_name",
  externalAccountCode: "external_account_code",
  taxNexus: "tax_nexus",
  taxType: "tax_type",
  taxCode: "tax_code",
  currencies: "currencies",
};

/** The mask paths of the values that changed. */
export function externalChanges(initial: ExternalValues, v: ExternalValues): string[] {
  return changedPaths(initial, v, paths);
}

/** The currencies of the values, as a map. */
export function currenciesOf(v: ExternalValues): Record<string, string> {
  return Object.fromEntries(
    v.currencies.filter((c) => c.currency && c.value.trim()).map((c) => [c.currency, c.value.trim()]),
  );
}

/** The item type picked for a collection: accounts, tax items or items. */
function itemTypeOf(t?: CollectionMappingType): IntegrationItemType {
  if (t === CollectionMappingType.ACCOUNT) return IntegrationItemType.ACCOUNT;
  if (t === CollectionMappingType.TAX) return IntegrationItemType.TAX;
  return IntegrationItemType.STANDARD;
}

/** The dialog mapping to a provider item. */
export function MappingDialog({
  integrationId,
  provider,
  collection,
  title,
  description,
  initial,
  editing,
  onClose,
  onSave,
}: {
  integrationId: string;
  provider: ProviderInfo;
  /** The collection mapped; undefined for an add-on or billable metric. */
  collection?: CollectionMappingType;
  title: ReactNode;
  description?: ReactNode;
  initial: ExternalValues;
  editing: boolean;
  onClose: () => void;
  onSave: (v: ExternalValues) => Promise<void>;
}) {
  const t = useT();
  const { locale } = useI18n();
  const errors = useServerErrors();
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async ({ value }) => {
      try {
        await onSave(value);
        onClose();
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  const currencies = collection === CollectionMappingType.CURRENCIES;
  const netsuiteTax = provider.name === "netsuite" && collection === CollectionMappingType.TAX;
  const tax = provider.category === IntegrationCategory.TAX;
  const itemType = itemTypeOf(collection);
  const items = useQuery(
    IntegrationService.method.listIntegrationItems,
    { integrationId, pageSize: 1000, filter: `item_type = "${IntegrationItemType[itemType].toLowerCase()}"` },
    { enabled: !!provider.items && !currencies && !netsuiteTax },
  );
  const options = (items.data?.items ?? []).map((i) => ({
    value: i.externalId,
    label: i.externalName ? `${i.externalName} (${i.externalId})` : i.externalId,
    item: i,
  }));
  const required = { onBlur: z.string().trim().min(1, t("common.required")) };
  return (
    <FormDialog
      id="mapping-form"
      title={title}
      description={description}
      onClose={onClose}
      onSubmit={() => void form.handleSubmit()}
      submit={
        <form.AppForm>
          <form.SubmitButton form="mapping-form">
            {editing ? t("common.save") : t("integrations.map")}
          </form.SubmitButton>
        </form.AppForm>
      }
    >
      <ServerErrors value={errors.value}>
        {currencies ? (
          <form.Field name="currencies" mode="array">
            {(list) => (
              <Field label={t("integrations.currencyIds")} description={t("integrations.currencyIdsHint")}>
                <div className="flex flex-col gap-2">
                  {list.state.value.map((_, k) => (
                    // biome-ignore lint/suspicious/noArrayIndexKey: rows are edited in place
                    <div key={k} className="flex items-start gap-2">
                      <div className="w-40 shrink-0">
                        <form.AppField name={`currencies[${k}].currency`}>
                          {(f) => <f.ComboboxField items={currencyItems(locale)} placeholder={t("common.currency")} />}
                        </form.AppField>
                      </div>
                      <div className="min-w-0 flex-1">
                        <form.AppField name={`currencies[${k}].value`}>
                          {(f) => (
                            <f.TextField
                              mono
                              placeholder={t("integrations.providerCurrencyId")}
                              aria-label={t("integrations.providerCurrencyId")}
                            />
                          )}
                        </form.AppField>
                      </div>
                      <Button
                        variant="ghost"
                        icon="delete"
                        aria-label={t("common.remove")}
                        onClick={() => list.removeValue(k)}
                      />
                    </div>
                  ))}
                  <div>
                    <Button size="sm" icon="add" onClick={() => list.pushValue({ currency: "", value: "" })}>
                      {t("integrations.addCurrency")}
                    </Button>
                  </div>
                </div>
              </Field>
            )}
          </form.Field>
        ) : (
          <>
            {provider.items && !netsuiteTax && (
              <Field
                label={t("integrations.pickItem")}
                description={options.length ? t("integrations.pickItemHint") : t("integrations.pickItemEmpty")}
              >
                <Combobox
                  items={options}
                  value={null}
                  placeholder={t("integrations.pickItemPlaceholder")}
                  onValueChange={(o) => {
                    const item = options.find((x) => x.value === o?.value)?.item;
                    if (!item) return;
                    form.setFieldValue("externalId", item.externalId);
                    form.setFieldValue("externalName", item.externalName);
                    form.setFieldValue("externalAccountCode", item.externalAccountCode);
                  }}
                />
              </Field>
            )}
            {netsuiteTax ? (
              <>
                <form.AppField name="taxNexus" validators={required}>
                  {(f) => <f.TextField label={t("integrations.taxNexus")} mono />}
                </form.AppField>
                <FieldRow>
                  <form.AppField name="taxType" validators={required}>
                    {(f) => <f.TextField label={t("integrations.taxType")} mono />}
                  </form.AppField>
                  <form.AppField name="taxCode" validators={required}>
                    {(f) => <f.TextField label={t("integrations.taxCode")} mono />}
                  </form.AppField>
                </FieldRow>
              </>
            ) : (
              <>
                <form.AppField name="externalId" validators={required}>
                  {(f) => (
                    <f.TextField
                      label={tax ? t("integrations.taxProductCode") : t("integrations.externalId")}
                      description={tax ? t("integrations.taxProductCodeHint", { provider: provider.label }) : undefined}
                      mono
                      autoFocus={!provider.items}
                    />
                  )}
                </form.AppField>
                {!tax && (
                  <FieldRow>
                    <form.AppField name="externalName">
                      {(f) => <f.TextField label={t("integrations.externalName")} optional />}
                    </form.AppField>
                    <form.AppField name="externalAccountCode">
                      {(f) => <f.TextField label={t("integrations.accountCode")} mono optional />}
                    </form.AppField>
                  </FieldRow>
                )}
              </>
            )}
          </>
        )}
      </ServerErrors>
    </FormDialog>
  );
}
