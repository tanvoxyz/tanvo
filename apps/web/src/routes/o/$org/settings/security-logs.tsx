import { createFileRoute } from "@tanstack/react-router";
import { type ListSecurityLogsResponse, LogService, type SecurityLog } from "@tanvo/proto/tanvo/log/v1/log_pb";
import { Badge } from "@tanvo/ui/badge";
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
import { type Period, PeriodFilter, periodFilter, periodOf, useNow } from "../developers/-filters.tsx";
import { JsonView } from "../developers/-json.tsx";

type Search = { period?: Period };

export const Route = createFileRoute("/o/$org/settings/security-logs")({
  validateSearch: (s: Record<string, unknown>): Search => ({ period: periodOf(s.period) }),
  component: SecurityLogs,
});

const rows = (r: ListSecurityLogsResponse) => r.securityLogs;

const str = (o: unknown, k: string) => {
  const v = (o as Record<string, unknown> | undefined)?.[k];
  return typeof v === "string" ? v : "";
};

function SecurityLogs() {
  const t = useT();
  const navigate = Route.useNavigate();
  const { period } = Route.useSearch();
  const [now, refresh] = useNow();
  const list = useList(LogService.method.listSecurityLogs, { filter: periodFilter("logged_at", period, now) }, rows);
  const [shown, setShown] = useState<SecurityLog | null>(null);
  const col = columnsOf<SecurityLog>();
  const columns = useMemo(
    () => [
      col.accessor("logEvent", {
        header: t("team.logEvent"),
        cell: (c) => <span className="font-mono text-callout text-fg">{c.getValue()}</span>,
      }),
      col.accessor("logType", {
        header: t("team.logType"),
        meta: { width: "10rem" },
        cell: (c) => <Badge>{c.getValue()}</Badge>,
      }),
      col.accessor("userEmail", {
        header: t("team.member"),
        meta: { truncate: true },
        cell: (c) => c.getValue() || <span className="text-fg-subtle">—</span>,
      }),
      col.accessor((l) => str(l.deviceInfo, "ip_address"), {
        id: "ip",
        header: t("team.ipAddress"),
        meta: { width: "9rem" },
        cell: (c) => <span className="font-mono text-caption">{c.getValue() || "—"}</span>,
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
  return (
    <Main>
      <PageHeader title={t("team.securityLogs")} description={t("team.securityLogsHint")} />
      <Toolbar>
        <PeriodFilter value={period} onChange={(p) => void navigate({ search: { period: p } })} onRefresh={refresh} />
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("team.securityLogs")}
          columns={columns}
          getRowId={(l) => l.logId}
          onRowClick={setShown}
          empty={
            <EmptyState
              compact
              icon="security"
              title={t("team.noSecurityLogs")}
              description={t("developers.noLogsHint")}
            />
          }
          {...list.table}
        />
      )}
      {shown && (
        <Sheet open onOpenChange={(o) => !o && setShown(null)} title={shown.logEvent} width="lg">
          <div className="flex flex-col gap-6">
            <DescriptionList
              columns={2}
              items={[
                { label: t("team.logType"), value: shown.logType },
                { label: t("team.member"), value: shown.userEmail || "—" },
                { label: t("developers.loggedAt"), value: <DateTime value={dateOf(shown.loggedAt)} time /> },
                { label: t("common.id"), value: <span className="font-mono text-caption">{shown.logId}</span> },
              ]}
            />
            <JsonView title={t("team.device")} value={shown.deviceInfo} />
            <JsonView title={t("team.resources")} value={shown.resources} />
          </div>
        </Sheet>
      )}
    </Main>
  );
}
