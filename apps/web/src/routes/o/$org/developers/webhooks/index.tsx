import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import {
  type ListWebhookEndpointsResponse,
  type WebhookEndpoint,
  WebhookService,
} from "@tanvo/proto/tanvo/webhook/v1/webhook_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { SecretValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { RowMenu } from "../../settings/-layout.tsx";
import { EndpointSheet } from "./-endpoint.tsx";

export const Route = createFileRoute("/o/$org/developers/webhooks/")({
  component: Webhooks,
});

const rows = (r: ListWebhookEndpointsResponse) => r.webhookEndpoints;

function Webhooks() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const list = useList(WebhookService.method.listWebhookEndpoints, {}, rows);
  const [editing, setEditing] = useState<WebhookEndpoint | "new" | null>(null);
  const [deleting, setDeleting] = useState<WebhookEndpoint | null>(null);
  const [created, setCreated] = useState<WebhookEndpoint | null>(null);
  const remove = useMutation(WebhookService.method.deleteWebhookEndpoint);
  const col = columnsOf<WebhookEndpoint>();
  const columns = useMemo(
    () => [
      col.display({
        id: "url",
        header: t("developers.endpoint"),
        cell: ({ row: { original: e } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-mono text-callout text-fg">{e.url}</span>
            {e.name && <span className="truncate text-caption text-fg-muted">{e.name}</span>}
          </span>
        ),
      }),
      col.accessor("eventTypes", {
        header: t("developers.eventTypes"),
        meta: { width: "10rem" },
        cell: (c) =>
          c.getValue().length ? (
            <Badge>{t("developers.eventTypesCount", { count: c.getValue().length })}</Badge>
          ) : (
            <Badge tone="accent">{t("developers.allEvents")}</Badge>
          ),
      }),
      col.accessor((e) => dateOf(e.createdAt), {
        id: "created",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: e } }) => (
          <RowMenu
            items={[
              { label: t("common.edit"), icon: "edit", onClick: () => setEditing(e) },
              "separator",
              { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(e) },
            ]}
          />
        ),
      }),
    ],
    [col, t],
  );
  const create = (
    <Button variant="primary" icon="add" onClick={() => setEditing("new")}>
      {t("developers.newEndpoint")}
    </Button>
  );
  return (
    <Main>
      <PageHeader title={t("developers.webhooks")} description={t("developers.webhooksHint")} actions={create} />
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.webhooks")}
          columns={columns}
          getRowId={(e) => e.id}
          onRowClick={(e) =>
            void navigate({
              to: "/o/$org/developers/webhooks/$endpointId",
              params: { org: org.id, endpointId: e.id },
            })
          }
          empty={
            <EmptyState
              icon="webhooks"
              title={t("developers.noEndpoints")}
              description={t("developers.noEndpointsHint")}
              actions={create}
            />
          }
          {...list.table}
        />
      )}
      {editing && (
        <EndpointSheet
          key={editing === "new" ? "new" : editing.id}
          endpoint={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onCreated={setCreated}
        />
      )}
      {created && <SecretDialog endpoint={created} onClose={() => setCreated(null)} />}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name || deleting?.url || "" })}
        description={t("developers.deleteEndpointHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ webhookEndpointId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}

/** The signing secret of a new endpoint, shown once. */
function SecretDialog({ endpoint, onClose }: { endpoint: WebhookEndpoint; onClose: () => void }) {
  const t = useT();
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("developers.endpointCreated")}
      description={endpoint.url}
      footer={<DialogClose>{t("developers.secretSaved")}</DialogClose>}
    >
      <div className="flex flex-col gap-4">
        <Callout tone="warning">{t("developers.signingSecretOnce")}</Callout>
        <SecretValue value={endpoint.secret} />
      </div>
    </Dialog>
  );
}
