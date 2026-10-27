import { createFileRoute } from "@tanstack/react-router";
import {
  type ActivityLog,
  ActivitySource,
  type ListActivityLogsResponse,
  LogService,
} from "@tanvo/proto/tanvo/log/v1/log_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { CopyValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList, PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { dateOf } from "~/lib/proto.ts";
import { filterOf, quote } from "../settings/-lib.ts";
import { FilterSelect, type Period, PeriodFilter, periodFilter, periodOf, TextFilter, useNow } from "./-filters.tsx";
import { JsonView } from "./-json.tsx";

const sources = ["api", "dashboard", "system"] as const;
type Source = (typeof sources)[number];

type Search = {
  source?: Source;
  type?: string;
  resource?: string;
  user?: string;
  customer?: string;
  period?: Period;
};

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

export const Route = createFileRoute("/o/$org/developers/activity-logs")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    source: sources.find((x) => x === s.source),
    type: str(s.type),
    resource: str(s.resource),
    user: str(s.user),
    customer: str(s.customer),
    period: periodOf(s.period),
  }),
  component: ActivityLogs,
});

const sourceOf: Record<number, { label: MessageKey; tone: Tone }> = {
  [ActivitySource.API]: { label: "developers.sourceApi", tone: "info" },
  [ActivitySource.DASHBOARD]: { label: "developers.sourceDashboard", tone: "violet" },
  [ActivitySource.SYSTEM]: { label: "developers.sourceSystem", tone: "neutral" },
};

const sourceKey: Record<Source, MessageKey> = {
  api: "developers.sourceApi",
  dashboard: "developers.sourceDashboard",
  system: "developers.sourceSystem",
};

function SourceBadge({ source }: { source: ActivitySource }) {
  const t = useT();
  const s = sourceOf[source];
  return s ? <Badge tone={s.tone}>{t(s.label)}</Badge> : null;
}

const rows = (r: ListActivityLogsResponse) => r.activityLogs;

function ActivityLogs() {
  const t = useT();
  const navigate = Route.useNavigate();
  const search = Route.useSearch();
  const [now, refresh] = useNow();
  const list = useList(
    LogService.method.listActivityLogs,
    {
      filter: filterOf([
        search.source && `activity_source = ${quote(search.source)}`,
        search.type && `activity_type = ${quote(search.type)}`,
        search.resource && `resource_type = ${quote(search.resource)}`,
        search.user && `user_email = ${quote(search.user)}`,
        search.customer && `external_customer_id = ${quote(search.customer)}`,
        periodFilter("logged_at", search.period, now),
      ]),
    },
    rows,
  );
  const [shown, setShown] = useState<ActivityLog | null>(null);
  const set = (patch: Partial<Search>) => void navigate({ search: (s) => ({ ...s, ...patch }) });
  const col = columnsOf<ActivityLog>();
  const columns = useMemo(
    () => [
      col.accessor("activityType", {
        header: t("developers.activity"),
        cell: (c) => <span className="font-mono text-callout text-fg">{c.getValue()}</span>,
      }),
      col.display({
        id: "resource",
        header: t("developers.resource"),
        meta: { truncate: true },
        cell: ({ row: { original: l } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-callout">{l.resourceType || "—"}</span>
            {(l.externalCustomerId || l.externalSubscriptionId) && (
              <span className="truncate font-mono text-caption text-fg-subtle">
                {l.externalSubscriptionId || l.externalCustomerId}
              </span>
            )}
          </span>
        ),
      }),
      col.accessor("activitySource", {
        header: t("developers.source"),
        meta: { width: "8rem" },
        cell: (c) => <SourceBadge source={c.getValue()} />,
      }),
      col.display({
        id: "actor",
        header: t("developers.actor"),
        meta: { truncate: true, width: "14rem" },
        cell: ({ row: { original: l } }) =>
          l.userEmail ||
          (l.apiKeyId ? (
            <span className="font-mono text-caption">{t("developers.apiKeyActor")}</span>
          ) : (
            <span className="text-fg-subtle">—</span>
          )),
      }),
      col.accessor((l) => dateOf(l.loggedAt), {
        id: "loggedAt",
        header: t("developers.loggedAt"),
        meta: { width: "11rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} time />,
      }),
    ],
    [col, t],
  );
  const filtered = !!(search.source || search.type || search.resource || search.user || search.customer);
  return (
    <Main>
      <PageHeader title={t("developers.activityLogs")} description={t("developers.activityLogsHint")} />
      <Toolbar
        actions={<PeriodFilter value={search.period} onChange={(period) => set({ period })} onRefresh={refresh} />}
      >
        <div className="flex flex-wrap items-center gap-2">
          <FilterSelect
            label={t("developers.source")}
            value={search.source}
            options={sources.map((s) => ({ value: s, label: t(sourceKey[s]) }))}
            onChange={(v) => set({ source: v as Source | undefined })}
          />
          <TextFilter label={t("developers.activity")} value={search.type} onChange={(type) => set({ type })} mono />
          <TextFilter
            label={t("developers.resource")}
            value={search.resource}
            onChange={(resource) => set({ resource })}
            mono
            width="w-40"
          />
          <TextFilter label={t("developers.userEmail")} value={search.user} onChange={(user) => set({ user })} />
          <TextFilter
            label={t("developers.customerId")}
            value={search.customer}
            onChange={(customer) => set({ customer })}
            mono
          />
        </div>
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.activityLogs")}
          columns={columns}
          getRowId={(l) => l.activityId}
          onRowClick={setShown}
          empty={
            <EmptyState
              compact
              icon={filtered ? "search" : "logs"}
              title={filtered ? t("common.noResults") : t("developers.noActivity")}
              description={t("developers.noLogsHint")}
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
          title={<span className="font-mono">{shown.activityType}</span>}
          description={<DateTime value={dateOf(shown.loggedAt)} time />}
        >
          <div className="flex flex-col gap-6">
            <DescriptionList
              columns={2}
              items={[
                { label: t("developers.source"), value: <SourceBadge source={shown.activitySource} /> },
                { label: t("developers.userEmail"), value: shown.userEmail || "—" },
                !!shown.apiKeyId && { label: t("developers.apiKeyId"), value: <CopyValue value={shown.apiKeyId} /> },
                { label: t("developers.resource"), value: shown.resourceType || "—" },
                !!shown.resourceId && {
                  label: t("developers.resourceId"),
                  value: <CopyValue value={shown.resourceId} />,
                },
                !!shown.externalCustomerId && {
                  label: t("developers.customerId"),
                  value: <CopyValue value={shown.externalCustomerId} />,
                },
                !!shown.externalSubscriptionId && {
                  label: t("developers.subscriptionId"),
                  value: <CopyValue value={shown.externalSubscriptionId} />,
                },
                { label: t("common.id"), value: <CopyValue value={shown.activityId} /> },
              ]}
            />
            <JsonView title={t("developers.changes")} value={shown.activityObjectChanges} />
            <JsonView title={t("developers.object")} value={shown.activityObject} />
          </div>
        </Sheet>
      )}
    </Main>
  );
}
