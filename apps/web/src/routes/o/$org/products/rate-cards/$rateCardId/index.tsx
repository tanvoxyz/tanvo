import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { RegroupPaidFees } from "@tanvo/proto/tanvo/catalog/v1/charge_pb";
import { PricingUnitService } from "@tanvo/proto/tanvo/catalog/v1/pricing_unit_pb";
import { ProductService } from "@tanvo/proto/tanvo/catalog/v1/product_pb";
import { type Rate, RateCardService } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Loader } from "@tanvo/ui/loader";
import { RowMenu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { orDash, useTaxItems, YesNo } from "../../../plans/-kit.tsx";
import { chargeModelKey } from "../../../plans/-lib.ts";
import { usePriceSummary } from "../../../plans/-summary.tsx";
import { inAdvance, intervalUnitKey, productTypeKey, rateStatusKey } from "../../-lib.ts";
import { RateSheet } from "../../-rates.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/$rateCardId/")({
  component: RateCardOverview,
});

const statusTone: Record<ReturnType<typeof rateStatusKey>, Tone> = {
  pending: "info",
  active: "success",
  terminated: "neutral",
};

function RateCardOverview() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const queryClient = useQueryClient();
  const summary = usePriceSummary();
  const taxes = useTaxItems();
  const { rateCardId } = Route.useParams();
  const { data } = useSuspenseQuery(RateCardService.method.getRateCard, { rateCardId });
  const c = data.rateCard!;
  const product = useQuery(ProductService.method.getProduct, { productId: c.productId }).data?.product;
  const filter = useQuery(
    ProductService.method.getProductFilter,
    { productId: c.productId, filterId: c.productFilterId },
    { enabled: !!c.productFilterId && org.can("product_filters:read") },
  ).data?.filter;
  const unit = useQuery(
    PricingUnitService.method.getPricingUnit,
    { pricingUnitId: c.pricingUnitId },
    { enabled: !!c.pricingUnitId && org.can("pricing_units:read") },
  ).data?.pricingUnit;
  const rates = useQuery(RateCardService.method.listRates, { rateCardId, pageSize: 1000 });
  const [editing, setEditing] = useState<Rate | "new" | null>(null);
  const [deleting, setDeleting] = useState<Rate | null>(null);
  const del = useMutation(RateCardService.method.deleteRate);
  const canEdit = org.can("rate_cards:update");
  const fixed = product ? productTypeKey(product.productType) === "fixed" : false;
  const priceUnit = unit?.shortName ?? c.currency;
  const sorted = [...(rates.data?.rates ?? [])].sort(
    (a, b) => (dateOf(a.effectiveFrom)?.getTime() ?? 0) - (dateOf(b.effectiveFrom)?.getTime() ?? 0),
  );
  const interval = (r: Rate) =>
    r.billingInterval
      ? t(`products.rates.every.${intervalUnitKey(r.billingInterval.unit)}`, { count: r.billingInterval.count })
      : "";

  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section
          title={t("products.rates.title")}
          description={t("products.rates.sectionHint")}
          actions={
            canEdit && (
              <Button size="sm" icon="add" onClick={() => setEditing("new")}>
                {t("products.rates.new")}
              </Button>
            )
          }
        >
          {rates.isError ? (
            <QueryError error={rates.error} retry={() => rates.refetch()} />
          ) : rates.isPending ? (
            <Loader compact className="min-h-24" />
          ) : sorted.length === 0 ? (
            <Card>
              <EmptyState compact icon="rateCards" title={t("products.rates.emptyTitle")} />
            </Card>
          ) : (
            <Card padded={false}>
              <ol className="divide-y divide-divider">
                {sorted.map((r) => {
                  const status = rateStatusKey(r.status);
                  return (
                    <li key={r.id} className="flex items-start gap-4 px-4 py-3">
                      <div className="flex w-32 shrink-0 flex-col gap-1">
                        <span className="text-callout text-fg tabular">
                          {r.effectiveFrom ? f.date(dateOf(r.effectiveFrom)!) : "—"}
                        </span>
                        <Badge tone={statusTone[status]} dot>
                          {t(`products.rates.status.${status}`)}
                        </Badge>
                      </div>
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <span className="font-medium text-fg">{summary(r.properties, priceUnit)}</span>
                        <span className="text-caption text-fg-muted">
                          {t(`plans.model.${chargeModelKey(r.rateModel)}`)} · {interval(r)}
                          {r.minAmount && ` · ${t("plans.charges.minAmountSummary", { amount: r.minAmount })}`}
                          {c.pricingUnitId &&
                            r.pricingUnitConversionRate &&
                            ` · ${t("products.rates.conversionRateSummary", { unit: unit?.shortName || unit?.code || "", rate: r.pricingUnitConversionRate, currency: c.currency })}`}
                        </span>
                        {r.code && <span className="font-mono text-caption text-fg-subtle">{r.code}</span>}
                      </div>
                      {canEdit && status !== "terminated" && (
                        <RowMenu
                          items={[
                            { label: t("common.edit"), icon: "edit", onClick: () => setEditing(r) },
                            status === "pending" && {
                              label: t("common.delete"),
                              icon: "delete",
                              danger: true,
                              onClick: () => setDeleting(r),
                            },
                          ]}
                        />
                      )}
                    </li>
                  );
                })}
              </ol>
            </Card>
          )}
        </Section>
        <Section title={t("products.rateCards.sectionBilling")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("products.rateCards.product"), value: orDash(product?.name) },
                !!c.productFilterId && {
                  label: t("products.rateCards.filter"),
                  value: filter?.name ?? c.productFilterId,
                },
                { label: t("common.currency"), value: c.currency },
                !!c.pricingUnitId && { label: t("plans.charges.pricingUnit"), value: unit?.name ?? c.pricingUnitId },
                {
                  label: t("plans.charges.timing"),
                  value: inAdvance(c.billingTiming) ? t("plans.charges.inAdvance") : t("plans.charges.inArrears"),
                },
                inAdvance(c.billingTiming) && {
                  label: t("plans.charges.invoicing.regroup"),
                  value: <YesNo value={c.regroupPaidFees === RegroupPaidFees.INVOICE} />,
                },
                { label: t("plans.charges.prorated"), value: <YesNo value={c.proration} /> },
                { label: t("products.rateCards.displayOnInvoice"), value: <YesNo value={c.displayOnInvoice} /> },
                {
                  label: t("plans.taxes"),
                  value: c.taxIds.length ? (
                    <span className="flex flex-wrap gap-1">
                      {c.taxIds.map((id) => (
                        <Badge key={id}>{taxes.byId.get(id)?.label ?? id}</Badge>
                      ))}
                    </span>
                  ) : undefined,
                },
                c.description ? { label: t("common.description"), value: c.description } : null,
              ]}
            />
          </Card>
        </Section>
      </div>
      <Card>
        <DescriptionList
          items={[
            { label: t("common.code"), value: <Code>{c.code}</Code> },
            { label: t("common.id"), value: <span className="font-mono text-caption">{c.id}</span> },
            { label: t("common.createdAt"), value: <DateTime value={dateOf(c.createdAt)} time /> },
            { label: t("common.updatedAt"), value: <DateTime value={dateOf(c.updatedAt)} time /> },
          ]}
        />
      </Card>
      {editing && (
        <RateSheet
          card={c}
          fixed={fixed}
          rate={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("products.rates.deleteTitle")}
        description={t("products.rates.deleteHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await del.mutateAsync({ rateCardId, rateId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("products.rates.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </div>
  );
}
