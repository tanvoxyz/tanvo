// Comboboxes choosing a customer or an add-on by a search on the server,
// shared by the billing forms.
import { useQuery } from "@connectrpc/connect-query";
import { type AddOn, AddOnService } from "@tanvo/proto/tanvo/catalog/v1/add_on_pb";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { useT } from "@tanvo/ui/i18n";
import { useDeferredValue, useState } from "react";
import { customerName } from "../customers/-lib.ts";

/** Chooses a customer; calls onChange with the chosen customer. */
export function CustomerPicker({
  value,
  onChange,
  id,
}: {
  value: Customer | undefined;
  onChange: (c: Customer | undefined) => void;
  id?: string;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(CustomerService.method.listCustomers, { search: search || undefined, pageSize: 20 });
  const customers = q.data?.customers ?? [];
  const items: ComboboxItem[] = customers.map((c) => ({ value: c.id, label: customerName(c), hint: c.externalId }));
  if (value && !items.some((i) => i.value === value.id))
    items.unshift({ value: value.id, label: customerName(value), hint: value.externalId });
  return (
    <Combobox
      id={id}
      aria-label={t("invoices.customer")}
      placeholder={t("invoices.searchCustomer")}
      items={items}
      value={value ? { value: value.id, label: customerName(value) } : null}
      onValueChange={(i) => onChange(i ? (customers.find((c) => c.id === i.value) ?? value) : undefined)}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

/** Chooses an add-on, shown by its ID. */
export function AddOnPicker({
  value,
  onChange,
  "aria-label": label,
}: {
  value: string;
  onChange: (addOn: AddOn | undefined) => void;
  "aria-label"?: string;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(AddOnService.method.listAddOns, { search: search || undefined, pageSize: 20 });
  const current = useQuery(AddOnService.method.getAddOn, { addOnId: value }, { enabled: !!value }).data?.addOn;
  const addOns = q.data?.addOns ?? [];
  const items: ComboboxItem[] = addOns.map((a) => ({ value: a.id, label: a.name, hint: a.code }));
  if (current && !items.some((i) => i.value === current.id))
    items.unshift({ value: current.id, label: current.name, hint: current.code });
  return (
    <Combobox
      aria-label={label ?? t("invoices.addOn")}
      placeholder={t("invoices.searchAddOn")}
      items={items}
      value={current ? { value: current.id, label: current.name } : null}
      onValueChange={(i) => onChange(i ? (addOns.find((a) => a.id === i.value) ?? current) : undefined)}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}
