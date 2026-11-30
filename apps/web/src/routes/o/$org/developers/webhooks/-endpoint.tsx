// The sheet creating a webhook endpoint or editing one: its URL, name and
// the event types it receives; the rotation of its signing secret, and the
// dialog showing a new secret once.
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { type WebhookEndpoint, WebhookService } from "@tanvo/proto/tanvo/webhook/v1/webhook_pb";
import { Button } from "@tanvo/ui/button";
import { Checkbox, RadioGroup } from "@tanvo/ui/checkbox";
import { SecretValue } from "@tanvo/ui/copy";
import { Dialog, DialogClose, Sheet } from "@tanvo/ui/dialog";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { Skeleton } from "@tanvo/ui/skeleton";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { z } from "zod";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { durationOf, overlaps } from "../-keys.ts";

/** The sheet of an endpoint; onCreated receives the new endpoint with its secret. */
export function EndpointSheet({
  endpoint,
  onClose,
  onCreated,
}: {
  endpoint?: WebhookEndpoint;
  onClose: () => void;
  onCreated?: (e: WebhookEndpoint) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const create = useMutation(WebhookService.method.createWebhookEndpoint, { meta: { silent: true } });
  const update = useMutation(WebhookService.method.updateWebhookEndpoint, { meta: { silent: true } });
  const [all, setAll] = useState(!endpoint?.eventTypes.length);
  const [types, setTypes] = useState<Set<string>>(() => new Set(endpoint?.eventTypes ?? []));
  const invalid = !all && types.size === 0;
  const form = useAppForm({
    defaultValues: { url: endpoint?.url ?? "", name: endpoint?.name ?? "" },
    onSubmit: async ({ value: v }) => {
      if (invalid) return;
      const values = { url: v.url.trim(), name: v.name.trim() || undefined, eventTypes: all ? [] : [...types].sort() };
      try {
        if (endpoint) {
          await update.mutateAsync({
            webhookEndpoint: { ...values, id: endpoint.id },
            updateMask: { paths: ["url", "name", "event_types"] },
          });
          toast(t("common.saved"), { type: "success" });
        } else {
          const r = await create.mutateAsync({ webhookEndpoint: values });
          onCreated?.(r.webhookEndpoint!);
        }
        await queryClient.invalidateQueries();
        onClose();
      } catch (err) {
        errors.capture(err);
      }
    },
  });
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      width="lg"
      title={endpoint ? t("developers.editEndpoint") : t("developers.newEndpoint")}
      description={t("developers.endpointSheetHint")}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <form.AppForm>
            <form.SubmitButton form="endpoint-form" disabled={invalid}>
              {endpoint ? t("common.save") : t("common.create")}
            </form.SubmitButton>
          </form.AppForm>
        </>
      }
    >
      <ServerErrors value={errors.value}>
        <form
          id="endpoint-form"
          noValidate
          className="flex flex-col gap-6"
          onSubmit={(e) => {
            e.preventDefault();
            void form.handleSubmit();
          }}
        >
          <form.AppField
            name="url"
            validators={{ onBlur: z.url({ protocol: /^https?$/, error: t("developers.urlInvalid") }) }}
          >
            {(f) => (
              <f.TextField
                label={t("developers.endpointUrl")}
                description={t("developers.endpointUrlHint")}
                type="url"
                placeholder="https://example.com/webhooks"
                mono
                autoFocus
              />
            )}
          </form.AppField>
          <form.AppField name="name">{(f) => <f.TextField label={t("common.name")} optional />}</form.AppField>
          <Field label={t("developers.eventTypes")} name="eventTypes">
            <RadioGroup
              cards
              aria-label={t("developers.eventTypes")}
              value={all ? "all" : "some"}
              onValueChange={(v) => setAll(v === "all")}
              options={[
                { value: "all", label: t("developers.allEvents"), description: t("developers.allEventsHint") },
                { value: "some", label: t("developers.someEvents"), description: t("developers.someEventsHint") },
              ]}
            />
          </Field>
          {!all && <EventTypePicker value={types} onChange={setTypes} invalid={invalid} />}
        </form>
      </ServerErrors>
    </Sheet>
  );
}

/** The event types by category, each checkable. */
function EventTypePicker({
  value,
  onChange,
  invalid,
}: {
  value: Set<string>;
  onChange: (v: Set<string>) => void;
  invalid: boolean;
}) {
  const t = useT();
  const q = useQuery(WebhookService.method.listWebhookEventTypes, {});
  const [filter, setFilter] = useState("");
  const groups = useMemo(() => {
    const f = filter.trim().toLowerCase();
    const map = new Map<string, { name: string; description: string }[]>();
    for (const e of q.data?.eventTypes ?? []) {
      if (f && !e.name.includes(f) && !e.description.toLowerCase().includes(f)) continue;
      const list = map.get(e.category) ?? [];
      list.push(e);
      map.set(e.category, list);
    }
    return [...map.entries()];
  }, [q.data, filter]);
  const toggle = (names: string[], on: boolean) => {
    const next = new Set(value);
    for (const n of names) {
      if (on) next.add(n);
      else next.delete(n);
    }
    onChange(next);
  };
  if (q.isPending) return <Skeleton className="h-48" />;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <Input
            size="sm"
            icon="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={t("developers.eventTypeSearch")}
            aria-label={t("developers.eventTypeSearch")}
          />
        </div>
        <span className={invalid ? "text-caption text-danger-fg" : "text-caption text-fg-muted"}>
          {invalid ? t("developers.noEventTypes") : t("developers.selectedCount", { count: value.size })}
        </span>
      </div>
      <div className="flex flex-col gap-4">
        {groups.map(([category, events]) => {
          const names = events.map((e) => e.name);
          const n = names.filter((x) => value.has(x)).length;
          return (
            <fieldset key={category} className="rounded-lg border border-border">
              <legend className="sr-only">{category}</legend>
              <div className="border-b border-divider bg-fill-subtle px-3 py-2">
                <Checkbox
                  label={<span className="font-medium capitalize">{category.replaceAll("_", " ")}</span>}
                  checked={n === names.length}
                  indeterminate={n > 0 && n < names.length}
                  onCheckedChange={(c) => toggle(names, c)}
                />
              </div>
              <ul className="grid gap-x-4 gap-y-2 px-3 py-3 sm:grid-cols-2">
                {events.map((e) => (
                  <li key={e.name}>
                    <Checkbox
                      label={<span className="font-mono text-caption">{e.name}</span>}
                      description={e.description}
                      checked={value.has(e.name)}
                      onCheckedChange={(c) => toggle([e.name], c)}
                    />
                  </li>
                ))}
              </ul>
            </fieldset>
          );
        })}
      </div>
    </div>
  );
}

/** The signing secret of a new or rotated endpoint, shown once. */
export function SecretDialog({
  endpoint,
  rotated,
  onClose,
}: {
  endpoint: WebhookEndpoint;
  rotated?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={rotated ? t("developers.secretRotated") : t("developers.endpointCreated")}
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

/** A webhook's rotation overlap is at most 7 days. */
const secretOverlaps = overlaps.filter((o) => o.seconds <= 604_800);

/** The dialog rotating an endpoint's signing secret: how long the old one keeps signing. */
export function RotateSecretDialog({
  endpoint,
  onClose,
  onRotated,
}: {
  endpoint: WebhookEndpoint;
  onClose: () => void;
  onRotated: (e: WebhookEndpoint) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const errors = useServerErrors();
  const rotate = useMutation(WebhookService.method.rotateWebhookEndpointSecret, { meta: { silent: true } });
  const [overlap, setOverlap] = useState<string>("86400");
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("developers.rotateSecretTitle")}
      description={t("developers.rotateSecretHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={rotate.isPending}
            onClick={async () => {
              try {
                const seconds = secretOverlaps.find((o) => o.value === overlap)?.seconds ?? 0;
                const r = await rotate.mutateAsync({ webhookEndpointId: endpoint.id, overlap: durationOf(seconds) });
                await queryClient.invalidateQueries();
                onRotated(r.webhookEndpoint!);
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
        <Field label={t("developers.secretOverlap")} description={t("developers.secretOverlapHint")} name="overlap">
          <Select
            aria-label={t("developers.secretOverlap")}
            value={overlap}
            onValueChange={setOverlap}
            options={secretOverlaps.map((o) => ({ value: o.value, label: t(o.label) }))}
          />
        </Field>
      </ServerErrors>
    </Dialog>
  );
}
