import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  AccountType,
  type Customer,
  CustomerService,
  type ListCustomersResponse,
} from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Avatar } from "@tanvo/ui/avatar";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo } from "react";
import {
  dateRange,
  equals,
  type FilterField,
  type FilterSpecs,
  type FilterValues,
  filterOf,
  filterValues,
  isTrue,
  ListFilters,
  quote,
} from "~/components/filters.tsx";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { useBillingEntityField, useCountryField, useCurrencyField } from "../-filters.tsx";
import { CustomerRowMenu } from "./-actions.tsx";
import { customerName } from "./-lib.ts";

/** The filters of the customer list. */
const specs: FilterSpecs = {
  accountType: equals("account_type"),
  customerType: (v) => (v === "none" ? "has_customer_type = false" : `customer_type = ${quote(v)}`),
  subscriptions: (v) => (v === "yes" ? "active_subscriptions_count_from = 1" : "active_subscriptions_count_to = 0"),
  entity: equals("billing_entity_id"),
  currency: equals("currency"),
  country: equals("billing_address.country"),
  state: equals("billing_address.state"),
  zipcode: equals("billing_address.zipcode"),
  externalId: equals("external_id"),
  taxId: isTrue("has_tax_identification_number"),
  metadata: (v) => {
    const i = v.indexOf("=");
    return i > 0 ? `metadata.${v.slice(0, i).trim()} = ${quote(v.slice(i + 1).trim())}` : "";
  },
  created: dateRange("created_at"),
};

type CustomersSearch = { q?: string } & FilterValues;

export const Route = createFileRoute("/o/$org/customers/")({
  validateSearch: (s: Record<string, unknown>): CustomersSearch => ({ ...listSearch(s), ...filterValues(specs, s) }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, params, deps: { q, ...values } }) =>
    prefetchList(context.queryClient, params.org, CustomerService.method.listCustomers, {
      search: q,
      filter: filterOf(specs, values),
    }),
  component: Customers,
});

const rows = (r: ListCustomersResponse) => r.customers;

function Customers() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const { q: _, ...values } = Route.useSearch();
  const filter = filterOf(specs, values);
  const fields = useCustomerFilterFields();
  const list = useList(CustomerService.method.listCustomers, { search: q, filter: filter || undefined }, rows);
  const col = columnsOf<Customer>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("customers.name"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <Avatar name={customerName(c)} src={c.logoUrl || undefined} size={28} />
            <span className="flex min-w-0 flex-col">
              <span className="flex items-center gap-2 truncate font-medium text-fg">
                {customerName(c)}
                {c.accountType === AccountType.PARTNER && <Badge tone="violet">{t("customers.partner")}</Badge>}
              </span>
              <span className="truncate font-mono text-caption text-fg-subtle">{c.externalId}</span>
            </span>
          </span>
        ),
      }),
      col.accessor("email", {
        header: t("common.email"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor("currency", {
        header: t("common.currency"),
        meta: { width: "7rem" },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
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
        cell: ({ row: { original: c } }) => <CustomerRowMenu customer={c} />,
      }),
    ],
    [col, t],
  );

  const create = org.can("customers:create") && (
    <ButtonLink to="/o/$org/customers/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("customers.new")}
    </ButtonLink>
  );

  return (
    <Main>
      <PageHeader title={t("customers.title")} description={t("customers.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("customers.searchPlaceholder")} />
        <ListFilters fields={fields} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("customers.title")}
          columns={columns}
          getRowId={(c) => c.id}
          onRowClick={(c) =>
            navigate({ to: "/o/$org/customers/$customerId", params: { org: org.id, customerId: c.id } })
          }
          empty={
            q || filter ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="customers"
                title={t("customers.emptyTitle")}
                description={t("customers.emptyHint")}
                actions={create}
              />
            )
          }
          {...list.table}
        />
      )}
    </Main>
  );
}

/** The fields of the customer list's filter popover. */
function useCustomerFilterFields(): (FilterField | null)[] {
  const t = useT();
  return [
    {
      key: "accountType",
      label: t("filters.accountType"),
      kind: "select",
      options: [
        { value: "customer", label: t("filters.accountType.customer") },
        { value: "partner", label: t("filters.accountType.partner") },
      ],
    },
    {
      key: "customerType",
      label: t("filters.customerType"),
      kind: "select",
      options: [
        { value: "company", label: t("filters.customerType.company") },
        { value: "individual", label: t("filters.customerType.individual") },
        { value: "none", label: t("filters.customerType.none") },
      ],
    },
    {
      key: "subscriptions",
      label: t("filters.subscriptions"),
      kind: "select",
      options: [
        { value: "yes", label: t("filters.subscriptions.with") },
        { value: "no", label: t("filters.subscriptions.without") },
      ],
    },
    useBillingEntityField(t("filters.billingEntity")),
    useCurrencyField(t("filters.currency")),
    useCountryField(t("filters.country")),
    { key: "state", label: t("filters.state"), kind: "text" },
    { key: "zipcode", label: t("filters.zipcode"), kind: "text" },
    { key: "externalId", label: t("filters.externalId"), kind: "text", mono: true },
    {
      key: "taxId",
      label: t("filters.taxId"),
      kind: "select",
      options: [
        { value: "yes", label: t("filters.taxId.with") },
        { value: "no", label: t("filters.taxId.without") },
      ],
    },
    { key: "metadata", label: t("filters.metadata"), kind: "text", mono: true, hint: t("filters.metadataHint") },
    { key: "created", label: t("filters.createdAt"), kind: "dates" },
  ];
}
