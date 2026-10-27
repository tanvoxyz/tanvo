import { createFileRoute } from "@tanstack/react-router";
import { type ApiLog, type ListApiLogsResponse, LogService } from "@tanvo/proto/tanvo/log/v1/log_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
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
import { FilterSelect, type Period, PeriodFilter, periodFilter, periodOf, TextFilter, useNow } from "./-filters.tsx";
import { JsonView } from "./-json.tsx";

const methods = ["GET", "POST", "PUT", "PATCH", "DELETE"] as const;
type Method = (typeof methods)[number];
const outcomes = ["succeeded", "failed"] as const;
type Outcome = (typeof outcomes)[number];

type Search = { method?: Method; outcome?: Outcome; path?: string; period?: Period };

export const Route = createFileRoute("/o/$org/developers/api-logs")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    method: methods.find((x) => x === s.method),
    outcome: outcomes.find((x) => x === s.outcome),
    path: typeof s.path === "string" && s.path ? s.path : undefined,
    period: periodOf(s.period),
  }),
  component: ApiLogs,
});

const statusTone = (code: number): Tone => (code >= 500 ? "danger" : code >= 400 ? "warning" : "success");

function StatusBadge({ code }: { code: number }) {
  return (
    <Badge tone={statusTone(code)} dot>
      <span className="font-mono">{code || "—"}</span>
    </Badge>
  );
}

const rows = (r: ListApiLogsResponse) => r.apiLogs;

function ApiLogs() {
  const t = useT();
  const navigate = Route.useNavigate();
  const search = Route.useSearch();
  const [now, refresh] = useNow();
  const list = useList(
    LogService.method.listApiLogs,
    {
      filter: filterOf([
        search.method && `http_method = ${quote(search.method.toLowerCase())}`,
        search.outcome && `http_status = ${quote(search.outcome)}`,
        search.path && `request_path = ${quote(search.path)}`,
        periodFilter("logged_at", search.period, now),
      ]),
    },
    rows,
  );
  const [shown, setShown] = useState<ApiLog | null>(null);
  const set = (patch: Partial<Search>) => void navigate({ search: (s) => ({ ...s, ...patch }) });
  const col = columnsOf<ApiLog>();
  const columns = useMemo(
    () => [
      col.display({
        id: "request",
        header: t("developers.request"),
        meta: { truncate: true },
        cell: ({ row: { original: l } }) => (
          <span className="flex min-w-0 items-center gap-2">
            <Badge>
              <span className="font-mono">{l.httpMethod.toUpperCase()}</span>
            </Badge>
            <span className="truncate font-mono text-callout text-fg">{l.requestPath}</span>
          </span>
        ),
      }),
      col.accessor("httpStatus", {
        header: t("developers.httpStatus"),
        meta: { width: "7rem" },
        cell: (c) => <StatusBadge code={c.getValue()} />,
      }),
      col.accessor("client", {
        header: t("developers.client"),
        meta: { width: "10rem", truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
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
  const filtered = !!(search.method || search.outcome || search.path);
  return (
    <Main>
      <PageHeader title={t("developers.apiLogs")} description={t("developers.apiLogsHint")} />
      <Toolbar
        actions={<PeriodFilter value={search.period} onChange={(period) => set({ period })} onRefresh={refresh} />}
      >
        <div className="flex flex-wrap items-center gap-2">
          <FilterSelect
            label={t("developers.method")}
            value={search.method}
            width="w-36"
            options={methods.map((m) => ({ value: m, label: m }))}
            onChange={(v) => set({ method: v as Method | undefined })}
          />
          <FilterSelect
            label={t("common.status")}
            value={search.outcome}
            options={[
              { value: "succeeded", label: t("developers.outcomeSucceeded") },
              { value: "failed", label: t("developers.outcomeFailed") },
            ]}
            onChange={(v) => set({ outcome: v as Outcome | undefined })}
          />
          <TextFilter
            label={t("developers.pathFilter")}
            value={search.path}
            onChange={(path) => set({ path })}
            mono
            width="w-64"
          />
        </div>
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.apiLogs")}
          columns={columns}
          getRowId={(l) => l.requestId}
          onRowClick={setShown}
          empty={
            <EmptyState
              compact
              icon={filtered ? "search" : "terminal"}
              title={filtered ? t("common.noResults") : t("developers.noApiLogs")}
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
          title={
            <span className="font-mono break-all">
              {shown.httpMethod.toUpperCase()} {shown.requestPath}
            </span>
          }
          description={<DateTime value={dateOf(shown.loggedAt)} time />}
        >
          <div className="flex flex-col gap-6">
            <DescriptionList
              columns={2}
              items={[
                { label: t("developers.httpStatus"), value: <StatusBadge code={shown.httpStatus} /> },
                { label: t("developers.requestId"), value: <CopyValue value={shown.requestId} /> },
                { label: t("developers.client"), value: shown.client || "—" },
                { label: t("developers.apiVersion"), value: shown.apiVersion || "—" },
                { label: t("developers.origin"), value: shown.requestOrigin || "—" },
                !!shown.apiKeyId && { label: t("developers.apiKeyId"), value: <CopyValue value={shown.apiKeyId} /> },
              ]}
            />
            <JsonView title={t("developers.requestBody")} value={shown.requestBody} />
            <JsonView title={t("developers.response")} value={shown.requestResponse} />
          </div>
        </Sheet>
      )}
    </Main>
  );
}
