// The usage of a subscription grouped by the values of an attribution type:
// a hierarchical type drills down into its child type, flat types filter,
// over the current period or a range of up to 31 days.
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type AttributedUsageRow,
  AttributionBasis,
  type GetAttributedUsageResponse,
  UsageAttributionRole,
  UsageAttributionService,
  type UsageAttributionType,
} from "@tanvo/proto/tanvo/attribution/v1/attribution_pb";
import { SubscriptionService } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Stat } from "@tanvo/ui/card";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Segmented } from "@tanvo/ui/tabs";
import { useDeferredValue, useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { dateOf } from "~/lib/proto.ts";
import { MoneyOf } from "../../invoices/-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/attribution")({
  component: SubscriptionAttribution,
});

/** A value drilled into: the usage of its child type is read under it. */
type Step = { code: string; value: string };

/** A filter on the values of a flat type. */
type Filter = { key: number; code: string; values: string };

const rowsOf = (r: GetAttributedUsageResponse) => r.rows;

/** The day after the date day (YYYY-MM-DD), at 00:00 UTC: an exclusive end. */
const dayAfter = (day: string) => new Date(Date.parse(`${day}T00:00:00Z`) + 86_400_000);

function SubscriptionAttribution() {
  const t = useT();
  const f = useFormat();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const typesQ = useQuery(UsageAttributionService.method.listUsageAttributionTypes, { pageSize: 1000 });
  const types = typesQ.data?.usageAttributionTypes ?? [];
  // The types usage groups by first: the roots of the trees and flat types.
  const roots = types.filter(
    (x) => x.role !== UsageAttributionRole.HIERARCHICAL || !types.some((p) => p.code === x.parentCode),
  );
  const [root, setRoot] = useState("");
  const [path, setPath] = useState<Step[]>([]);
  const [basis, setBasis] = useState<AttributionBasis>(AttributionBasis.UNITS);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [search, setSearch] = useState("");
  const [filters, setFilters] = useState<Filter[]>([]);
  const [nextKey, setNextKey] = useState(0);
  const deferredSearch = useDeferredValue(search);
  const deferredFilters = useDeferredValue(filters);

  const rootCode = root || roots[0]?.code || "";
  // The type grouped by: the child of the last value drilled into.
  const groupBy = path.length ? (childOf(types, path[path.length - 1]!.code)?.code ?? "") : rootCode;
  const child = childOf(types, groupBy);
  const flat = types.filter((x) => x.role === UsageAttributionRole.FLAT && x.code !== groupBy);
  const ranged = !!from && !!to;
  const input = useMemo(() => {
    const byType: Record<string, { values: string[] }> = {};
    for (const step of path) byType[step.code] = { values: [step.value] };
    for (const flt of deferredFilters) {
      const values = flt.values
        .split(",")
        .map((v) => v.trim())
        .filter(Boolean);
      if (flt.code && values.length) byType[flt.code] = { values };
    }
    return {
      customerId: s.customerId,
      subscriptionId: s.id,
      groupBy,
      basis,
      search: deferredSearch.trim() || undefined,
      filters: byType,
      fromTime: ranged ? timestampFromDate(new Date(`${from}T00:00:00Z`)) : undefined,
      toTime: ranged ? timestampFromDate(dayAfter(to)) : undefined,
    };
  }, [s.customerId, s.id, groupBy, basis, deferredSearch, deferredFilters, path, ranged, from, to]);
  const list = useList(UsageAttributionService.method.getAttributedUsage, input, rowsOf, {
    enabled: !!groupBy,
  });
  const first = list.data?.pages[0] as GetAttributedUsageResponse | undefined;
  const currency = first?.currency ?? "";
  const amounts = basis === AttributionBasis.AMOUNT;

  if (typesQ.isError) return <QueryError error={typesQ.error} retry={() => typesQ.refetch()} className="my-6" />;
  if (typesQ.isSuccess && types.length === 0) {
    return (
      <EmptyState
        className="my-6"
        icon="analytics"
        title={t("subscriptions.attribution.noTypes")}
        description={t("subscriptions.attribution.noTypesHint")}
      />
    );
  }

  const nameOf = (code: string) => types.find((x) => x.code === code)?.name || code;
  const col = columnsOf<AttributedUsageRow>();
  const columns = [
    col.display({
      id: "value",
      header: nameOf(groupBy),
      cell: ({ row: { original: r } }) => (
        <span className="flex min-w-0 items-center gap-2">
          <span className="text-caption text-fg-subtle tabular">#{r.rank}</span>
          <span className="truncate font-mono text-fg">{r.value}</span>
        </span>
      ),
    }),
    col.display({
      id: "charges",
      header: t("subscriptions.attribution.units"),
      cell: ({ row: { original: r } }) => (
        <span className="flex flex-wrap gap-1">
          {r.usage?.chargesUsage.map((c) => (
            <Badge key={`${c.chargeId}-${c.chargeFilterId}`}>
              {c.chargeFilterInvoiceDisplayName || c.metricCode}: {f.number(c.units)}
            </Badge>
          ))}
        </span>
      ),
    }),
    col.display({
      id: "events",
      header: t("subscriptions.attribution.events"),
      meta: { align: "end" },
      cell: ({ row: { original: r } }) => (
        <span className="tabular">{f.number(String(r.usage?.eventsCount ?? 0))}</span>
      ),
    }),
    ...(amounts
      ? [
          col.display({
            id: "amount",
            header: t("subscriptions.attribution.amount"),
            meta: { align: "end" },
            cell: ({ row: { original: r } }) => <MoneyOf m={r.usage?.amount} currency={currency} />,
          }),
        ]
      : []),
  ];

  return (
    <div className="flex flex-col gap-4 px-6 py-6">
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t("subscriptions.attribution.groupBy")} className="w-56">
          <Select
            aria-label={t("subscriptions.attribution.groupBy")}
            value={rootCode}
            options={roots.map((x) => ({ value: x.code, label: x.name || x.code }))}
            onValueChange={(v) => {
              setRoot(v);
              setPath([]);
            }}
          />
        </Field>
        <Field label={t("subscriptions.attribution.basis")}>
          <Segmented
            aria-label={t("subscriptions.attribution.basis")}
            value={String(basis)}
            onValueChange={(v) => setBasis(Number(v) as AttributionBasis)}
            options={[
              { value: String(AttributionBasis.UNITS), label: t("subscriptions.attribution.basisUnits") },
              { value: String(AttributionBasis.AMOUNT), label: t("subscriptions.attribution.basisAmount") },
            ]}
          />
        </Field>
        <Field label={t("subscriptions.attribution.from")} optional>
          <Input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        </Field>
        <Field label={t("subscriptions.attribution.to")} optional>
          <Input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </Field>
        <Field label={t("common.search")} optional className="min-w-40 flex-1">
          <Input value={search} maxLength={100} onChange={(e) => setSearch(e.target.value)} />
        </Field>
      </div>

      {flat.length > 0 && (
        <div className="flex flex-col gap-2">
          {filters.map((flt, i) => (
            <div key={flt.key} className="flex flex-wrap items-end gap-3">
              <Field label={t("subscriptions.attribution.filterType")} className="w-56">
                <Select
                  aria-label={t("subscriptions.attribution.filterType")}
                  value={flt.code}
                  placeholder={t("common.select")}
                  options={flat
                    .filter((x) => x.code === flt.code || !filters.some((o) => o.code === x.code))
                    .map((x) => ({ value: x.code, label: x.name || x.code }))}
                  onValueChange={(v) => setFilters(filters.map((o, j) => (j === i ? { ...o, code: v } : o)))}
                />
              </Field>
              <Field
                label={t("subscriptions.attribution.filterValues")}
                description={t("subscriptions.attribution.filterValuesHint")}
                className="min-w-48 flex-1"
              >
                <Input
                  mono
                  value={flt.values}
                  onChange={(e) => setFilters(filters.map((o, j) => (j === i ? { ...o, values: e.target.value } : o)))}
                />
              </Field>
              <Button
                icon="delete"
                variant="ghost"
                aria-label={t("common.remove")}
                onClick={() => setFilters(filters.filter((_, j) => j !== i))}
              />
            </div>
          ))}
          {filters.length < Math.min(3, flat.length) && (
            <div>
              <Button
                size="sm"
                icon="add"
                onClick={() => {
                  setFilters([...filters, { key: nextKey, code: "", values: "" }]);
                  setNextKey(nextKey + 1);
                }}
              >
                {t("subscriptions.attribution.addFilter")}
              </Button>
            </div>
          )}
        </div>
      )}

      {path.length > 0 && (
        <Breadcrumbs
          items={[
            <button key="root" type="button" className="hover:text-fg" onClick={() => setPath([])}>
              {nameOf(rootCode)}
            </button>,
            ...path.map((step, i) => (
              <button
                key={`${step.code}-${step.value}`}
                type="button"
                className="font-mono hover:text-fg"
                onClick={() => setPath(path.slice(0, i + 1))}
              >
                {step.value}
              </button>
            )),
          ]}
        />
      )}

      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <Stat
              label={t("subscriptions.attribution.total")}
              loading={list.isPending}
              value={
                amounts ? (
                  <MoneyOf m={first?.totals?.amount} currency={currency} />
                ) : (
                  t("subscriptions.attribution.eventsCount", { count: Number(first?.totals?.eventsCount ?? 0) })
                )
              }
              hint={
                first?.period?.from && first.period.to
                  ? t("subscriptions.attribution.period", {
                      from: f.date(dateOf(first.period.from)!),
                      to: f.date(new Date(dateOf(first.period.to)!.getTime() - 1)),
                    })
                  : undefined
              }
            />
            <Stat
              label={t("subscriptions.attribution.unattributed")}
              loading={list.isPending}
              value={
                amounts ? (
                  <MoneyOf m={first?.unattributed?.amount} currency={currency} />
                ) : (
                  t("subscriptions.attribution.eventsCount", {
                    count: Number(first?.unattributed?.eventsCount ?? 0),
                  })
                )
              }
            />
          </div>
          <DataTable
            aria-label={t("subscriptions.attribution.title")}
            columns={columns}
            getRowId={(r) => r.value}
            onRowClick={child ? (r) => setPath([...path, { code: groupBy, value: r.value }]) : undefined}
            empty={<EmptyState compact icon="analytics" title={t("subscriptions.attribution.empty")} />}
            {...list.table}
          />
          {child && (
            <p className="text-caption text-fg-subtle">
              {t("subscriptions.attribution.drillHint", { type: nameOf(child.code) })}
            </p>
          )}
        </>
      )}
    </div>
  );
}

/** The hierarchical type whose parent is the type of code, if any. */
function childOf(types: readonly UsageAttributionType[], code: string): UsageAttributionType | undefined {
  return types.find((x) => x.role === UsageAttributionRole.HIERARCHICAL && x.parentCode === code);
}
