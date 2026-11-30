import { toJson } from "@bufbuild/protobuf";
import { createFileRoute } from "@tanstack/react-router";
import { type Event, EventSchema, EventService, type ListEventsResponse } from "@tanvo/proto/tanvo/event/v1/event_pb";
import { CopyValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList, PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { dateOf } from "~/lib/proto.ts";
import { filterOf, quote } from "../settings/-lib.ts";
import { type Period, PeriodFilter, periodFilter, periodOf, TextFilter, useNow } from "./-filters.tsx";
import { JsonView } from "./-json.tsx";
import { EventTrace } from "./-trace.tsx";

type Search = { code?: string; subscription?: string; period?: Period };

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

export const Route = createFileRoute("/o/$org/developers/events")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    code: str(s.code),
    subscription: str(s.subscription),
    period: periodOf(s.period),
  }),
  component: Events,
});

const rows = (r: ListEventsResponse) => r.events;

function Events() {
  const t = useT();
  const navigate = Route.useNavigate();
  const search = Route.useSearch();
  const [now, refresh] = useNow();
  const list = useList(
    EventService.method.listEvents,
    {
      filter: filterOf([
        search.code && `code = ${quote(search.code)}`,
        search.subscription && `external_subscription_id = ${quote(search.subscription)}`,
        periodFilter("timestamp", search.period, now),
      ]),
    },
    rows,
  );
  const [shown, setShown] = useState<Event | null>(null);
  const set = (patch: Partial<Search>) => void navigate({ search: (s) => ({ ...s, ...patch }) });
  const col = columnsOf<Event>();
  const columns = useMemo(
    () => [
      col.accessor("code", {
        header: t("developers.eventCode"),
        cell: (c) => <span className="font-mono text-callout text-fg">{c.getValue()}</span>,
      }),
      col.accessor("transactionId", {
        header: t("developers.transactionId"),
        meta: { truncate: true },
        cell: (c) => <span className="font-mono text-caption">{c.getValue()}</span>,
      }),
      col.accessor("externalSubscriptionId", {
        header: t("developers.subscriptionId"),
        meta: { truncate: true },
        cell: (c) => <span className="font-mono text-caption">{c.getValue() || "—"}</span>,
      }),
      col.accessor((e) => dateOf(e.timestamp), {
        id: "timestamp",
        header: t("developers.timestamp"),
        meta: { width: "11rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} time />,
      }),
    ],
    [col, t],
  );
  return (
    <Main>
      <PageHeader title={t("developers.events")} description={t("developers.eventsHint")} />
      <Toolbar
        actions={<PeriodFilter value={search.period} onChange={(period) => set({ period })} onRefresh={refresh} />}
      >
        <div className="flex flex-wrap items-center gap-2">
          <TextFilter label={t("developers.eventCode")} value={search.code} onChange={(code) => set({ code })} mono />
          <TextFilter
            label={t("developers.subscriptionId")}
            value={search.subscription}
            onChange={(subscription) => set({ subscription })}
            mono
            width="w-56"
          />
        </div>
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.events")}
          columns={columns}
          getRowId={(e) => e.id || e.transactionId}
          onRowClick={setShown}
          empty={
            <EmptyState
              compact
              icon="events"
              title={t("developers.noEvents")}
              description={
                search.code || search.subscription ? t("common.noResultsHint") : t("developers.noEventsHint")
              }
            />
          }
          {...list.table}
        />
      )}
      {shown && (
        <Sheet
          open
          onOpenChange={(o) => !o && setShown(null)}
          width="lg"
          title={<span className="font-mono">{shown.code}</span>}
          description={<DateTime value={dateOf(shown.timestamp)} time />}
        >
          <div className="flex flex-col gap-6">
            <DescriptionList
              columns={2}
              items={[
                { label: t("developers.transactionId"), value: <CopyValue value={shown.transactionId} /> },
                {
                  label: t("developers.subscriptionId"),
                  value: shown.externalSubscriptionId ? <CopyValue value={shown.externalSubscriptionId} /> : "—",
                },
                !!shown.externalContractId && {
                  label: t("developers.contractId"),
                  value: <CopyValue value={shown.externalContractId} />,
                },
                { label: t("developers.timestamp"), value: <DateTime value={dateOf(shown.timestamp)} time /> },
                { label: t("developers.receivedAt"), value: <DateTime value={dateOf(shown.createdAt)} time /> },
                !!shown.preciseTotalAmount && {
                  label: t("developers.totalAmount"),
                  value: <span className="font-mono">{shown.preciseTotalAmount}</span>,
                },
                !!shown.targetWalletCode && {
                  label: t("developers.targetWallet"),
                  value: <span className="font-mono">{shown.targetWalletCode}</span>,
                },
                !!shown.ipAddress && {
                  label: t("developers.ipAddress"),
                  value: <span className="font-mono">{shown.ipAddress}</span>,
                },
                !!shown.userAgent && { label: t("developers.userAgent"), value: shown.userAgent },
              ]}
            />
            <EventTrace
              key={`${shown.externalSubscriptionId}/${shown.transactionId}`}
              event={shown}
              onDeleted={() => setShown(null)}
            />
            <JsonView title={t("developers.properties")} value={shown.properties} />
            <JsonView title={t("developers.payload")} value={toJson(EventSchema, shown, { useProtoFieldName: true })} />
          </div>
        </Sheet>
      )}
    </Main>
  );
}
