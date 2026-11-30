// The table of rate cards, shared by the catalog's rate cards and a
// product's.
import { useNavigate } from "@tanstack/react-router";
import type { Product } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { type ListRateCardsResponse, type RateCard, RateCardService } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Badge } from "@tanvo/ui/badge";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { type ReactNode, useMemo } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { errorReason, fieldViolations } from "~/lib/errors.ts";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { usePriceSummary } from "../plans/-summary.tsx";
import { inAdvance } from "./-lib.ts";

const rows = (r: ListRateCardsResponse) => r.rateCards;

/** The rate cards of the filter and search, linking to their pages. */
export function RateCardTable({
  filter,
  search,
  products,
  filtered,
  empty,
}: {
  filter: string;
  search?: string;
  /** The products, naming each card's; the column is left out when unset. */
  products?: readonly Product[];
  filtered: boolean;
  /** The actions of the empty state. */
  empty?: ReactNode;
}) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const summary = usePriceSummary();
  const list = useList(RateCardService.method.listRateCards, { filter, search }, rows);
  const productName = useMemo(() => new Map((products ?? []).map((p) => [p.id, p.name])), [products]);
  const col = columnsOf<RateCard>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: c } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{c.name}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{c.code}</span>
          </span>
        ),
      }),
      ...(products
        ? [
            col.display({
              id: "product",
              header: t("products.rateCards.product"),
              meta: { width: "12rem", truncate: true },
              cell: ({ row: { original: c } }) => productName.get(c.productId) ?? c.productId,
            }),
          ]
        : []),
      col.display({
        id: "price",
        header: t("products.rateCards.activeRate"),
        meta: { truncate: true },
        cell: ({ row: { original: c } }) =>
          c.activeRate ? (
            summary(c.activeRate.properties, c.currency)
          ) : (
            <span className="text-fg-muted">{t("products.rateCards.noActiveRate")}</span>
          ),
      }),
      col.display({
        id: "timing",
        header: t("plans.charges.timing"),
        meta: { width: "9rem" },
        cell: ({ row: { original: c } }) => (
          <span className="flex items-center gap-1.5">
            <Badge>{c.currency}</Badge>
            <span>{inAdvance(c.billingTiming) ? t("plans.charges.inAdvance") : t("plans.charges.inArrears")}</span>
          </span>
        ),
      }),
      col.accessor("ratesCount", {
        header: t("products.rateCards.ratesCount"),
        meta: { width: "6rem", align: "end" },
      }),
    ],
    [col, t, products, productName, summary],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={t("products.tabs.rateCards")}
      columns={columns}
      getRowId={(c) => c.id}
      onRowClick={(c) =>
        navigate({ to: "/o/$org/products/rate-cards/$rateCardId", params: { org: org.id, rateCardId: c.id } })
      }
      empty={
        filtered ? (
          <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
        ) : (
          <EmptyState
            icon="rateCards"
            title={t("products.rateCards.emptyTitle")}
            description={t("products.rateCards.emptyHint")}
            actions={empty}
          />
        )
      }
      {...list.table}
    />
  );
}

const pricedCodes = new Set(["product_already_priced", "product_filter_already_priced"]);

/** Whether err refuses a rate card whose product or filter is already priced. */
export function alreadyPriced(err: unknown): boolean {
  return pricedCodes.has(errorReason(err) ?? "") || fieldViolations(err).some((v) => pricedCodes.has(v.reason));
}

/** The note of an apply sheet with no rate card left, linking to a new one. */
export function NothingToApply({ org }: { org: string }) {
  const t = useT();
  return (
    <EmptyState
      compact
      icon="productCatalog"
      title={t("plans.rateCards.nonePriced")}
      actions={
        <ButtonLink to="/o/$org/products/rate-cards/new" params={{ org }} icon="add">
          {t("plans.rateCards.create")}
        </ButtonLink>
      }
    />
  );
}
