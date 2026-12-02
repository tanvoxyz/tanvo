// The filter fields the lists share: customers, plans, billing entities
// and currencies, picked by their ID or code.
import { useQuery } from "@connectrpc/connect-query";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { BillingEntityService } from "@tanvo/proto/tanvo/organization/v1/billing_entity_pb";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { useI18n, useT } from "@tanvo/ui/i18n";
import { LoadingValue } from "@tanvo/ui/loader";
import { useState } from "react";
import type { FilterField } from "~/components/filters.tsx";
import { countryItems, currencyItems } from "~/lib/options.ts";
import { customerName } from "./customers/-lib.ts";

/** A server-searched combobox keeping the selected item among the found ones. */
function Picker({
  items,
  value,
  selectedLabel,
  onChange,
  onSearch,
  loading,
  label,
}: {
  items: ComboboxItem[];
  value: string | undefined;
  selectedLabel?: string;
  onChange: (v: string | undefined) => void;
  onSearch: (text: string) => void;
  loading: boolean;
  label: string;
}) {
  const t = useT();
  const selected = value ? (items.find((i) => i.value === value) ?? { value, label: selectedLabel ?? value }) : null;
  return (
    <Combobox
      items={selected && !items.some((i) => i.value === selected.value) ? [selected, ...items] : items}
      value={selected}
      onValueChange={(i) => onChange(i?.value)}
      onInputValueChange={onSearch}
      loading={loading}
      aria-label={label}
      placeholder={t("common.any")}
    />
  );
}

function CustomerPicker({
  value,
  onChange,
  label,
}: {
  value?: string;
  onChange: (v: string | undefined) => void;
  label: string;
}) {
  const [search, setSearch] = useState("");
  const q = useQuery(CustomerService.method.listCustomers, { pageSize: 20, search: search || undefined });
  const current = useQuery(CustomerService.method.getCustomer, { customerId: value ?? "" }, { enabled: !!value });
  const items = q.data?.customers.map((c) => ({ value: c.id, label: customerName(c), hint: c.externalId })) ?? [];
  const c = current.data?.customer;
  return (
    <Picker
      items={items}
      value={value}
      selectedLabel={c && customerName(c)}
      onChange={onChange}
      onSearch={setSearch}
      loading={q.isFetching}
      label={label}
    />
  );
}

function CustomerLabel({ id }: { id: string }) {
  const q = useQuery(CustomerService.method.getCustomer, { customerId: id });
  if (q.isPending) return <LoadingValue />;
  return <>{q.data?.customer ? customerName(q.data.customer) : id}</>;
}

/** A filter on a customer, by ID. */
export function customerField(label: string, key = "customer"): FilterField {
  return {
    key,
    label,
    kind: "custom",
    render: (v, set) => <CustomerPicker value={v} onChange={set} label={label} />,
    show: (v) => <CustomerLabel id={v} />,
  };
}

function PlanPicker({
  value,
  onChange,
  label,
}: {
  value?: string;
  onChange: (v: string | undefined) => void;
  label: string;
}) {
  const [search, setSearch] = useState("");
  const q = useQuery(PlanService.method.listPlans, { pageSize: 20, search: search || undefined });
  const current = useQuery(PlanService.method.getPlan, { planId: value ?? "" }, { enabled: !!value });
  const items = q.data?.plans.map((p) => ({ value: p.id, label: p.name || p.code, hint: p.code })) ?? [];
  const p = current.data?.plan;
  return (
    <Picker
      items={items}
      value={value}
      selectedLabel={p && (p.name || p.code)}
      onChange={onChange}
      onSearch={setSearch}
      loading={q.isFetching}
      label={label}
    />
  );
}

function PlanLabel({ id }: { id: string }) {
  const q = useQuery(PlanService.method.getPlan, { planId: id });
  if (q.isPending) return <LoadingValue />;
  return <>{q.data?.plan ? q.data.plan.name || q.data.plan.code : id}</>;
}

/** A filter on a plan, by ID. */
export function planField(label: string, key = "plan"): FilterField {
  return {
    key,
    label,
    kind: "custom",
    render: (v, set) => <PlanPicker value={v} onChange={set} label={label} />,
    show: (v) => <PlanLabel id={v} />,
  };
}

/** A filter on a billing entity, by ID; none when the organization has only one. */
export function useBillingEntityField(label: string, key = "entity"): FilterField | null {
  const q = useQuery(BillingEntityService.method.listBillingEntities, { pageSize: 100 });
  const entities = q.data?.billingEntities ?? [];
  if (entities.length < 2) return null;
  return {
    key,
    label,
    kind: "select",
    options: entities.map((e) => ({ value: e.id, label: e.name || e.code })),
  };
}

/** A filter on a currency, by its code. */
export function useCurrencyField(label: string, key = "currency"): FilterField {
  const t = useT();
  const { locale } = useI18n();
  const items = currencyItems(locale);
  return {
    key,
    label,
    kind: "custom",
    render: (v, set) => (
      <Combobox
        items={items}
        value={items.find((i) => i.value === v) ?? null}
        onValueChange={(i) => set(i?.value)}
        aria-label={label}
        placeholder={t("common.any")}
      />
    ),
    show: (v) => v,
  };
}

/** A filter on a country, by its code. */
export function useCountryField(label: string, key = "country"): FilterField {
  const t = useT();
  const { locale } = useI18n();
  const items = countryItems(locale);
  return {
    key,
    label,
    kind: "custom",
    render: (v, set) => (
      <Combobox
        items={items}
        value={items.find((i) => i.value === v) ?? null}
        onValueChange={(i) => set(i?.value)}
        aria-label={label}
        placeholder={t("common.any")}
      />
    ),
    show: (v) => items.find((i) => i.value === v)?.label ?? v,
  };
}
