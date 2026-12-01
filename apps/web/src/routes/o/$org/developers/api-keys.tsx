import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { type ApiKey, ApiKeyService, type ListApiKeysResponse } from "@tanvo/proto/tanvo/access/v1/api_key_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { CopyValue, SecretValue } from "@tanvo/ui/copy";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm, Dialog, DialogClose, Sheet } from "@tanvo/ui/dialog";
import { Callout, EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { DateTime } from "@tanvo/ui/money";
import { PageHeader } from "@tanvo/ui/page";
import { Select } from "@tanvo/ui/select";
import { Main } from "@tanvo/ui/shell";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { RowMenu } from "../settings/-layout.tsx";
import { durationOf, grantsOf, type Level, levelsOf, overlaps, resourceLabel, resources } from "./-keys.ts";

export const Route = createFileRoute("/o/$org/developers/api-keys")({
  component: ApiKeys,
});

const rows = (r: ListApiKeysResponse) => r.apiKeys;

/** The secret shown once: a new key or a rotated one. */
type Revealed = { name: string; secret: string; rotated: boolean };

function ApiKeys() {
  const t = useT();
  // In Tanvo Cloud the API is the organization's region's endpoint.
  const endpoint = useOrg().cloud?.region?.endpoint;
  const queryClient = useQueryClient();
  const list = useList(ApiKeyService.method.listApiKeys, {}, rows);
  const [editing, setEditing] = useState<ApiKey | "new" | null>(null);
  const [rotating, setRotating] = useState<ApiKey | null>(null);
  const [deleting, setDeleting] = useState<ApiKey | null>(null);
  const [revealed, setRevealed] = useState<Revealed | null>(null);
  const remove = useMutation(ApiKeyService.method.deleteApiKey);
  const col = columnsOf<ApiKey>();
  const columns = useMemo(
    () => [
      col.display({
        id: "name",
        header: t("common.name"),
        cell: ({ row: { original: k } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{k.name || t("developers.unnamedKey")}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{k.prefix}…</span>
          </span>
        ),
      }),
      col.accessor("grants", {
        header: t("developers.permissions"),
        meta: { width: "12rem" },
        cell: (c) =>
          c.getValue().length === 0 ? (
            <Badge tone="accent">{t("developers.fullAccess")}</Badge>
          ) : (
            <Badge>{t("developers.resourcesCount", { count: c.getValue().length })}</Badge>
          ),
      }),
      col.accessor((k) => dateOf(k.lastUsedAt), {
        id: "lastUsed",
        header: t("developers.lastUsed"),
        meta: { width: "10rem" },
        cell: (c) =>
          c.getValue() ? (
            <DateTime value={c.getValue()} relative />
          ) : (
            <span className="text-fg-subtle">{t("developers.never")}</span>
          ),
      }),
      col.accessor((k) => dateOf(k.expiresAt), {
        id: "expires",
        header: t("developers.expires"),
        meta: { width: "10rem" },
        cell: (c) =>
          c.getValue() ? (
            <Badge tone={c.getValue()! < new Date() ? "danger" : "warning"} dot>
              <DateTime value={c.getValue()} relative />
            </Badge>
          ) : (
            <span className="text-fg-subtle">{t("developers.neverExpires")}</span>
          ),
      }),
      col.accessor((k) => dateOf(k.createdAt), {
        id: "created",
        header: t("common.createdAt"),
        meta: { width: "9rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} />,
      }),
      col.display({
        id: "actions",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: k } }) => (
          <RowMenu
            items={[
              { label: t("common.edit"), icon: "edit", onClick: () => setEditing(k) },
              { label: t("developers.rotate"), icon: "refresh", onClick: () => setRotating(k) },
              "separator",
              { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(k) },
            ]}
          />
        ),
      }),
    ],
    [col, t],
  );
  const create = (
    <Button variant="primary" icon="add" onClick={() => setEditing("new")}>
      {t("developers.newKey")}
    </Button>
  );
  return (
    <Main>
      <PageHeader title={t("developers.apiKeys")} description={t("developers.apiKeysHint")} actions={create} />
      {endpoint && (
        <Callout tone="neutral" title={t("cloud.apiEndpoint")} className="mx-6 mb-4">
          <span className="flex flex-col gap-2">
            {t("cloud.apiEndpointHint", { endpoint })}
            <CopyValue value={endpoint} />
          </span>
        </Callout>
      )}
      {list.isError ? (
        <QueryError error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("developers.apiKeys")}
          columns={columns}
          getRowId={(k) => k.id}
          onRowClick={(k) => setEditing(k)}
          empty={
            <EmptyState
              icon="apiKeys"
              title={t("developers.noKeys")}
              description={t("developers.noKeysHint")}
              actions={create}
            />
          }
          {...list.table}
        />
      )}
      {editing && (
        <KeySheet
          key={editing === "new" ? "new" : editing.id}
          apiKey={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onCreated={(k) => setRevealed({ name: k.name, secret: k.secret, rotated: false })}
        />
      )}
      {rotating && (
        <RotateDialog
          apiKey={rotating}
          onClose={() => setRotating(null)}
          onRotated={(k) => setRevealed({ name: k.name, secret: k.secret, rotated: true })}
        />
      )}
      {revealed && (
        <Dialog
          open
          onOpenChange={(o) => !o && setRevealed(null)}
          title={revealed.rotated ? t("developers.keyRotated") : t("developers.keyCreated")}
          description={revealed.name}
          footer={<DialogClose>{t("developers.secretSaved")}</DialogClose>}
        >
          <div className="flex flex-col gap-4">
            <Callout tone="warning">{t("developers.secretOnce")}</Callout>
            <SecretValue value={revealed.secret} />
          </div>
        </Dialog>
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        danger
        title={t("common.deleteTitle", { name: deleting?.name || deleting?.prefix || "" })}
        description={t("developers.deleteKeyHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ apiKeyId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("common.deleted"), { type: "success" });
          setDeleting(null);
        }}
      />
    </Main>
  );
}

/** The sheet creating an API key, or editing its name and permissions. */
function KeySheet({
  apiKey,
  onClose,
  onCreated,
}: {
  apiKey?: ApiKey;
  onClose: () => void;
  onCreated: (k: ApiKey) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const create = useMutation(ApiKeyService.method.createApiKey, { meta: { silent: true } });
  const update = useMutation(ApiKeyService.method.updateApiKey, { meta: { silent: true } });
  const [name, setName] = useState(apiKey?.name ?? "");
  const [restricted, setRestricted] = useState(!!apiKey?.grants.length);
  const [levels, setLevels] = useState(() => levelsOf(apiKey?.grants ?? []));
  const [filter, setFilter] = useState("");
  const pending = create.isPending || update.isPending;
  const grants = restricted ? grantsOf(levels) : [];
  const invalid = restricted && grants.length === 0;
  const shown = resources.filter((r) => t(resourceLabel(r)).toLowerCase().includes(filter.trim().toLowerCase()));
  const setAll = (l: Level) => setLevels(Object.fromEntries(resources.map((r) => [r, l])));
  const submit = async () => {
    if (invalid) return;
    try {
      const values = { name: name.trim() || undefined, grants };
      if (apiKey) {
        await update.mutateAsync({ apiKey: { ...values, id: apiKey.id }, updateMask: { paths: ["name", "grants"] } });
        toast(t("common.saved"), { type: "success" });
      } else {
        const r = await create.mutateAsync({ apiKey: values });
        onCreated(r.apiKey!);
      }
      await queryClient.invalidateQueries();
      onClose();
    } catch (err) {
      errors.capture(err);
    }
  };
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      width="lg"
      title={apiKey ? t("developers.editKey") : t("developers.newKey")}
      description={t("developers.keySheetHint")}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" type="submit" form="key-form" loading={pending} disabled={invalid}>
            {apiKey ? t("common.save") : t("common.create")}
          </Button>
        </>
      }
    >
      <ServerErrors value={errors.value}>
        <form
          id="key-form"
          noValidate
          className="flex flex-col gap-6"
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <Field label={t("common.name")} description={t("developers.keyNameHint")} optional name="name">
            <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} autoFocus />
          </Field>
          <Field label={t("developers.permissions")} name="grants">
            <RadioGroup
              cards
              aria-label={t("developers.permissions")}
              value={restricted ? "restricted" : "full"}
              onValueChange={(v) => setRestricted(v === "restricted")}
              options={[
                { value: "full", label: t("developers.fullAccess"), description: t("developers.fullAccessHint") },
                {
                  value: "restricted",
                  label: t("developers.restricted"),
                  description: t("developers.restrictedHint"),
                },
              ]}
            />
          </Field>
          {restricted && (
            <div className="flex flex-col gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <div className="min-w-0 flex-1">
                  <Input
                    size="sm"
                    icon="search"
                    value={filter}
                    onChange={(e) => setFilter(e.target.value)}
                    placeholder={t("developers.resourceSearch")}
                    aria-label={t("developers.resourceSearch")}
                  />
                </div>
                <Button size="sm" variant="ghost" onClick={() => setAll("read")}>
                  {t("developers.allRead")}
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setAll("none")}>
                  {t("developers.clearAll")}
                </Button>
              </div>
              {invalid && <Callout tone="warning">{t("developers.noGrants")}</Callout>}
              <ul className="divide-y divide-divider rounded-lg border border-border">
                {shown.map((r) => (
                  <li key={r} className="flex items-center justify-between gap-3 px-3 py-2">
                    <span className="truncate text-callout text-fg">{t(resourceLabel(r))}</span>
                    <Segmented
                      size="sm"
                      aria-label={t(resourceLabel(r))}
                      value={levels[r] ?? "none"}
                      onValueChange={(v) => setLevels((l) => ({ ...l, [r]: v as Level }))}
                      options={[
                        { value: "none", label: t("developers.levelNone") },
                        { value: "read", label: t("developers.levelRead") },
                        { value: "write", label: t("developers.levelWrite") },
                      ]}
                    />
                  </li>
                ))}
              </ul>
            </div>
          )}
        </form>
      </ServerErrors>
    </Sheet>
  );
}

/** The dialog rotating an API key: the overlap the old key keeps working for. */
function RotateDialog({
  apiKey,
  onClose,
  onRotated,
}: {
  apiKey: ApiKey;
  onClose: () => void;
  onRotated: (k: ApiKey) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const rotate = useMutation(ApiKeyService.method.rotateApiKey, { meta: { silent: true } });
  const [overlap, setOverlap] = useState<string>("86400");
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("developers.rotateTitle", { name: apiKey.name || apiKey.prefix })}
      description={t("developers.rotateHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={rotate.isPending}
            onClick={async () => {
              try {
                const seconds = overlaps.find((o) => o.value === overlap)?.seconds ?? 0;
                const r = await rotate.mutateAsync({ apiKeyId: apiKey.id, overlap: durationOf(seconds) });
                await queryClient.invalidateQueries();
                onRotated(r.apiKey!);
                onClose();
              } catch (err) {
                errors.capture(err);
              }
            }}
          >
            {t("developers.rotate")}
          </Button>
        </>
      }
    >
      <ServerErrors value={errors.value}>
        <Field label={t("developers.overlap")} description={t("developers.overlapHint")} name="overlap">
          <Select
            aria-label={t("developers.overlap")}
            value={overlap}
            onValueChange={setOverlap}
            options={overlaps.map((o) => ({ value: o.value, label: t(o.label) }))}
          />
        </Field>
      </ServerErrors>
    </Dialog>
  );
}
