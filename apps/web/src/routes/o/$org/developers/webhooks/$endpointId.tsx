import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import {
  DeliveryStatus,
  type ListWebhookDeliveriesResponse,
  type WebhookDelivery,
  type WebhookEndpoint,
  WebhookService,
} from "@tanvo/proto/tanvo/webhook/v1/webhook_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm, Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { Menu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Breadcrumbs, DescriptionList, PageHeader, Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useList } from "~/lib/list.ts";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { filterOf, quote } from "../../settings/-lib.ts";
import { FilterSelect, type Period, PeriodFilter, periodFilter, periodOf, useNow } from "../-filters.tsx";
import { JsonView } from "../-json.tsx";
import { EndpointSheet, RotateSecretDialog, SecretDialog } from "./-endpoint.tsx";

const statuses = ["pending", "retrying", "succeeded", "failed"] as const;
type Status = (typeof statuses)[number];
const httpClasses = ["2xx", "4xx", "5xx", "timeout"] as const;
type HttpClass = (typeof httpClasses)[number];

type Search = { q?: string; status?: Status; type?: string; http?: HttpClass; period?: Period };

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

export const Route = createFileRoute("/o/$org/developers/webhooks/$endpointId")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    q: str(s.q),
    status: statuses.find((x) => x === s.status),
    type: str(s.type),
    http: httpClasses.find((x) => x === s.http),
    period: periodOf(s.period),
  }),
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, WebhookService.method.getWebhookEndpoint, {
      webhookEndpointId: params.endpointId,
    }),
  component: Endpoint,
});

const statusOf: Record<number, { label: MessageKey; tone: Tone }> = {
  [DeliveryStatus.PENDING]: { label: "developers.statusPending", tone: "neutral" },
  [DeliveryStatus.RETRYING]: { label: "developers.statusRetrying", tone: "warning" },
  [DeliveryStatus.SUCCEEDED]: { label: "developers.statusSucceeded", tone: "success" },
  [DeliveryStatus.FAILED]: { label: "developers.statusFailed", tone: "danger" },
};

const statusKey: Record<Status, MessageKey> = {
  pending: "developers.statusPending",
  retrying: "developers.statusRetrying",
  succeeded: "developers.statusSucceeded",
  failed: "developers.statusFailed",
};

function StatusBadge({ status }: { status: DeliveryStatus }) {
  const t = useT();
  const s = statusOf[status];
  return s ? (
    <Badge tone={s.tone} dot>
      {t(s.label)}
    </Badge>
  ) : null;
}

const rows = (r: ListWebhookDeliveriesResponse) => r.deliveries;

function Endpoint() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const nav = Route.useNavigate();
  const queryClient = useQueryClient();
  const { endpointId } = Route.useParams();
  const search = Route.useSearch();
  const q = useListSearch();
  const [now, refresh] = useNow();
  const { data } = useSuspenseQuery(WebhookService.method.getWebhookEndpoint, { webhookEndpointId: endpointId });
  const endpoint = data.webhookEndpoint!;
  const previousUntil = dateOf(endpoint.previousSecretExpiresAt);
  const types = useQuery(WebhookService.method.listWebhookEventTypes, {});
  const list = useList(
    WebhookService.method.listWebhookDeliveries,
    {
      webhookEndpointId: endpointId,
      search: q || undefined,
      filter: filterOf([
        search.status && `status = ${quote(search.status)}`,
        search.type && `event_type = ${quote(search.type)}`,
        search.http && `http_status = ${quote(search.http)}`,
        periodFilter("updated_at", search.period, now),
      ]),
    },
    rows,
  );
  const [shown, setShown] = useState<WebhookDelivery | null>(null);
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [rotated, setRotated] = useState<WebhookEndpoint | null>(null);
  const remove = useMutation(WebhookService.method.deleteWebhookEndpoint);
  const set = (patch: Partial<Search>) => void nav({ search: (s) => ({ ...s, ...patch }) });
  const col = columnsOf<WebhookDelivery>();
  const columns = useMemo(
    () => [
      col.accessor("eventType", {
        header: t("developers.eventType"),
        cell: (c) => <span className="font-mono text-callout text-fg">{c.getValue()}</span>,
      }),
      col.accessor("status", {
        header: t("common.status"),
        meta: { width: "9rem" },
        cell: (c) => <StatusBadge status={c.getValue()} />,
      }),
      col.accessor("httpStatus", {
        header: t("developers.httpStatus"),
        meta: { width: "7rem" },
        cell: (c) => <span className="font-mono text-caption">{c.getValue() || "—"}</span>,
      }),
      col.accessor("attempts", {
        header: t("developers.attempts"),
        meta: { width: "6rem", align: "end" },
        cell: (c) => <span className="tabular-nums">{c.getValue()}</span>,
      }),
      col.accessor((d) => dateOf(d.lastAttemptAt ?? d.createdAt), {
        id: "at",
        header: t("developers.lastAttempt"),
        meta: { width: "11rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} time />,
      }),
    ],
    [col, t],
  );
  const filtered = !!(q || search.status || search.type || search.http);
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/developers/webhooks" params={{ org: org.id }}>
                {t("developers.webhooks")}
              </Link>,
              endpoint.name || endpoint.url,
            ]}
          />
        }
        title={<span className="break-all font-mono">{endpoint.url}</span>}
        badges={
          endpoint.eventTypes.length ? (
            <Badge>{t("developers.eventTypesCount", { count: endpoint.eventTypes.length })}</Badge>
          ) : (
            <Badge tone="accent">{t("developers.allEvents")}</Badge>
          )
        }
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            {endpoint.name && <span>{endpoint.name}</span>}
            <CopyValue value={endpoint.id} />
            {previousUntil && previousUntil > now && (
              <span>
                {t("developers.previousSecretUntil")} <DateTime value={previousUntil} time />
              </span>
            )}
          </span>
        }
        actions={
          <>
            <Button icon="edit" onClick={() => setEditing(true)}>
              {t("common.edit")}
            </Button>
            <Menu
              trigger={<Button icon="more" aria-label={t("common.more")} />}
              items={[
                { label: t("developers.rotateSecret"), icon: "refresh", onClick: () => setRotating(true) },
                { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) },
              ]}
            />
          </>
        }
      />
      <Toolbar
        actions={<PeriodFilter value={search.period} onChange={(period) => set({ period })} onRefresh={refresh} />}
      >
        <div className="flex flex-wrap items-center gap-2">
          <SearchField placeholder={t("developers.deliverySearch")} className="w-full sm:w-64" />
          <FilterSelect
            label={t("common.status")}
            value={search.status}
            options={statuses.map((s) => ({ value: s, label: t(statusKey[s]) }))}
            onChange={(v) => set({ status: v as Status | undefined })}
          />
          <FilterSelect
            label={t("developers.eventType")}
            value={search.type}
            width="w-56"
            options={(types.data?.eventTypes ?? []).map((e) => ({ value: e.name, label: e.name }))}
            onChange={(type) => set({ type })}
          />
          <FilterSelect
            label={t("developers.httpStatus")}
            value={search.http}
            options={httpClasses.map((h) => ({
              value: h,
              label: h === "timeout" ? t("developers.httpTimeout") : h,
            }))}
            onChange={(v) => set({ http: v as HttpClass | undefined })}
          />
        </div>
      </Toolbar>
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.deliveries")}
          columns={columns}
          getRowId={(d) => d.id}
          onRowClick={setShown}
          empty={
            filtered ? (
              <EmptyState compact icon="search" title={t("common.noResults")} description={t("common.noResultsHint")} />
            ) : (
              <EmptyState
                compact
                icon="webhooks"
                title={t("developers.noDeliveries")}
                description={t("developers.noLogsHint")}
              />
            )
          }
          {...list.table}
        />
      )}
      {shown && (
        <DeliverySheet
          key={shown.id}
          endpointId={endpointId}
          delivery={shown}
          onClose={() => setShown(null)}
          onRetried={setShown}
        />
      )}
      {editing && <EndpointSheet endpoint={endpoint} onClose={() => setEditing(false)} />}
      {rotating && <RotateSecretDialog endpoint={endpoint} onClose={() => setRotating(false)} onRotated={setRotated} />}
      {rotated && <SecretDialog endpoint={rotated} rotated onClose={() => setRotated(null)} />}
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("common.deleteTitle", { name: endpoint.name || endpoint.url })}
        description={t("developers.deleteEndpointHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await remove.mutateAsync({ webhookEndpointId: endpointId });
          toast(t("common.deleted"), { type: "success" });
          await navigate({ to: "/o/$org/developers/webhooks", params: { org: org.id } });
          await queryClient.invalidateQueries();
        }}
      />
    </Main>
  );
}

/** A delivery: its attempts, the payload sent and the response received; failed ones can be sent again. */
function DeliverySheet({
  endpointId,
  delivery,
  onClose,
  onRetried,
}: {
  endpointId: string;
  delivery: WebhookDelivery;
  onClose: () => void;
  onRetried: (d: WebhookDelivery) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const full = useQuery(WebhookService.method.getWebhookDelivery, {
    webhookEndpointId: endpointId,
    deliveryId: delivery.id,
  });
  const d = full.data?.delivery ?? delivery;
  const retry = useMutation(WebhookService.method.retryWebhookDelivery);
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      width="lg"
      title={<span className="font-mono">{d.eventType}</span>}
      description={<StatusBadge status={d.status} />}
      footer={
        d.status === DeliveryStatus.FAILED && (
          <Button
            variant="primary"
            icon="refresh"
            loading={retry.isPending}
            onClick={async () => {
              const r = await retry.mutateAsync({ webhookEndpointId: endpointId, deliveryId: d.id });
              await queryClient.invalidateQueries();
              toast(t("developers.retryQueued"), { type: "success" });
              if (r.delivery) onRetried(r.delivery);
            }}
          >
            {t("developers.retry")}
          </Button>
        )
      }
    >
      <div className="flex flex-col gap-6">
        <DescriptionList
          columns={2}
          items={[
            { label: t("common.id"), value: <CopyValue value={d.id} /> },
            {
              label: t("developers.object"),
              value: d.objectId ? (
                <span className="flex flex-col">
                  <span>{d.objectType}</span>
                  <CopyValue value={d.objectId} />
                </span>
              ) : (
                "—"
              ),
            },
            { label: t("developers.httpStatus"), value: <span className="font-mono">{d.httpStatus || "—"}</span> },
            { label: t("developers.attempts"), value: d.attempts },
            { label: t("common.createdAt"), value: <DateTime value={dateOf(d.createdAt)} time /> },
            {
              label: t("developers.lastAttempt"),
              value: d.lastAttemptAt ? <DateTime value={dateOf(d.lastAttemptAt)} time /> : "—",
            },
            d.nextAttemptAt && {
              label: t("developers.nextAttempt"),
              value: <DateTime value={dateOf(d.nextAttemptAt)} time />,
            },
          ]}
        />
        <JsonView title={t("developers.payload")} value={d.payload} />
        <JsonView title={t("developers.response")} value={d.response} />
      </div>
    </Sheet>
  );
}
