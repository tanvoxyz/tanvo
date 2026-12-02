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
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { listSearch, SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { CustomerRowMenu } from "./-actions.tsx";
import { customerName } from "./-lib.ts";

export const Route = createFileRoute("/o/$org/customers/")({
  validateSearch: listSearch,
  loaderDeps: ({ search }) => ({ q: search.q ?? "" }),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, CustomerService.method.listCustomers, { search: deps.q }),
  component: Customers,
});

const rows = (r: ListCustomersResponse) => r.customers;

function Customers() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const list = useList(CustomerService.method.listCustomers, { search: q }, rows);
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
            q ? (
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
