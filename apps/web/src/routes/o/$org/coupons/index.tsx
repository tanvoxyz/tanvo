import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type Coupon,
  CouponExpiration,
  CouponService,
  type ListCouponsResponse,
} from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { Icon } from "@tanvo/ui/icon";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { prefetchList } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { FilterSelect, filterSearch, useFilter } from "../plans/-kit.tsx";
import { CouponRowMenu } from "./-actions.tsx";
import { Discount, StatusBadge, useFrequency } from "./-lib.tsx";

/** The search of the page: its filters. */
const search = filterSearch(["status"]);

export const Route = createFileRoute("/o/$org/coupons/")({
  validateSearch: search,
  loaderDeps: ({ search: s }) => search(s),
  loader: ({ context, params, deps }) =>
    prefetchList(context.queryClient, params.org, CouponService.method.listCoupons, {
      search: deps.q,
      filter: couponFilter(deps.status),
    }),
  component: Coupons,
});

const rows = (r: ListCouponsResponse) => r.coupons;
const statuses = ["active", "terminated"] as const;

/** The filter of the coupons list for a status filter. */
const couponFilter = (status = "") =>
  (statuses as readonly string[]).includes(status) ? `status = "${status.toUpperCase()}"` : "";

function Coupons() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const q = useListSearch();
  const status = useFilter("status");
  const frequency = useFrequency();
  const filter = couponFilter(status);
  const list = useList(CouponService.method.listCoupons, { search: q, filter }, rows);
  const col = columnsOf<Coupon>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-fill text-fg-muted">
              <Icon name="coupons" size={16} />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="truncate font-medium text-fg">{c.name}</span>
              <span className="truncate font-mono text-caption text-fg-subtle">{c.code}</span>
            </span>
          </span>
        ),
      }),
      col.display({
        id: "discount",
        header: t("coupons.discount"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: c } }) => <Discount coupon={c} />,
      }),
      col.display({
        id: "frequency",
        header: t("coupons.frequency"),
        meta: { width: "10rem" },
        cell: ({ row: { original: c } }) => frequency(c),
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: c } }) => <StatusBadge status={c.status} />,
      }),
      col.display({
        id: "expiration",
        header: t("coupons.expirationDate"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: c } }) =>
          c.expiration === CouponExpiration.TIME_LIMIT ? (
            <DateTime value={dateOf(c.expirationAt)} />
          ) : (
            <span className="text-fg-muted">{t("coupons.noExpiration")}</span>
          ),
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: c } }) => <CouponRowMenu coupon={c} />,
      }),
    ],
    [col, t, frequency],
  );
  const create = org.can("coupons:create") && (
    <ButtonLink to="/o/$org/coupons/new" params={{ org: org.id }} variant="primary" icon="add">
      {t("coupons.new")}
    </ButtonLink>
  );
  const filtered = !!(q || status);
  return (
    <Main>
      <PageHeader title={t("coupons.title")} description={t("coupons.description")} actions={create} />
      <Toolbar>
        <SearchField placeholder={t("coupons.searchPlaceholder")} />
        <FilterSelect
          name="status"
          label={t("common.status")}
          allLabel={t("coupons.allStatuses")}
          options={statuses.map((s) => ({ value: s, label: t(`coupons.status.${s}`) }))}
        />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("coupons.title")}
          columns={columns}
          getRowId={(c) => c.id}
          onRowClick={(c) => navigate({ to: "/o/$org/coupons/$couponId", params: { org: org.id, couponId: c.id } })}
          empty={
            filtered ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                icon="coupons"
                title={t("coupons.emptyTitle")}
                description={t("coupons.emptyHint")}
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
