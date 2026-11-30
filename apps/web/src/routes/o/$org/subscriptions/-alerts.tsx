// The usage and balance alerts of a subscription or a wallet: the list, the
// triggered history and the alert form, shared by the subscription and
// wallet pages.
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import {
  type Alert,
  AlertDirection,
  AlertNotifyOn,
  AlertService,
  AlertType,
  type ListAlertsResponse,
} from "@tanvo/proto/tanvo/alert/v1/alert_pb";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Menu } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useDeferredValue, useMemo, useRef, useState } from "react";
import { FieldRow, QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { dateOf, enumKey } from "~/lib/proto.ts";
import { isDecimal } from "../invoices/-decimal.ts";

/** The owner of alerts: a subscription or a wallet. */
export type AlertOwner =
  | { subscriptionId: string; walletId?: undefined }
  | { walletId: string; subscriptionId?: undefined };

const subscriptionTypes = [
  AlertType.CURRENT_USAGE_AMOUNT,
  AlertType.BILLABLE_METRIC_CURRENT_USAGE_AMOUNT,
  AlertType.BILLABLE_METRIC_CURRENT_USAGE_UNITS,
  AlertType.LIFETIME_USAGE_AMOUNT,
  AlertType.BILLABLE_METRIC_LIFETIME_USAGE_UNITS,
];
const walletTypes = [
  AlertType.WALLET_BALANCE_AMOUNT,
  AlertType.WALLET_CREDITS_BALANCE,
  AlertType.WALLET_ONGOING_BALANCE_AMOUNT,
  AlertType.WALLET_CREDITS_ONGOING_BALANCE,
];
const metricTypes = new Set([
  AlertType.BILLABLE_METRIC_CURRENT_USAGE_AMOUNT,
  AlertType.BILLABLE_METRIC_CURRENT_USAGE_UNITS,
  AlertType.BILLABLE_METRIC_LIFETIME_USAGE_UNITS,
]);

/** The label of an alert type. */
export const alertTypeKey = (v: AlertType) => `subscriptions.alertType.${enumKey(AlertType, v)}` as MessageKey;

const owner = (o: AlertOwner) => ({ subscriptionId: o.subscriptionId || undefined, walletId: o.walletId || undefined });

/** Chooses a billable metric. */
export function MetricPicker({ value, onChange }: { value: string; onChange: (id: string) => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(BillableMetricService.method.listBillableMetrics, { search: search || undefined, pageSize: 30 });
  const current = useQuery(
    BillableMetricService.method.getBillableMetric,
    { billableMetricId: value },
    { enabled: !!value },
  ).data?.billableMetric;
  const items: ComboboxItem[] = (q.data?.billableMetrics ?? []).map((m) => ({
    value: m.id,
    label: m.name,
    hint: m.code,
  }));
  if (current && !items.some((i) => i.value === current.id)) items.unshift({ value: current.id, label: current.name });
  return (
    <Combobox
      aria-label={t("subscriptions.alertMetric")}
      placeholder={t("subscriptions.searchMetric")}
      items={items}
      value={current ? { value: current.id, label: current.name } : null}
      onValueChange={(i) => onChange(i?.value ?? "")}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

type ThresholdRow = { key: number; value: string; code: string; recurring: boolean; resolved: boolean };

function AlertDialog({
  o,
  alert,
  onOpenChange,
}: {
  o: AlertOwner;
  alert?: Alert;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const types = o.walletId ? walletTypes : subscriptionTypes;
  const [type, setType] = useState(alert?.alertType ?? types[0]!);
  const [name, setName] = useState(alert?.name ?? "");
  const [code, setCode] = useState(alert?.code ?? "");
  const [metric, setMetric] = useState(alert?.billableMetricId ?? "");
  const [direction, setDirection] = useState(alert?.direction ?? AlertDirection.UNSPECIFIED);
  const nextKey = useRef(0);
  const [rows, setRows] = useState<ThresholdRow[]>(() =>
    alert?.thresholds.length
      ? alert.thresholds.map((th) => ({
          key: nextKey.current++,
          value: th.value,
          code: th.code,
          recurring: th.recurring,
          resolved: th.notifyOn.includes(AlertNotifyOn.RESOLVED),
        }))
      : [{ key: nextKey.current++, value: "", code: "", recurring: false, resolved: false }],
  );
  const [tried, setTried] = useState(false);
  const create = useMutation(AlertService.method.createAlert);
  const update = useMutation(AlertService.method.updateAlert);
  const needsMetric = metricTypes.has(type);
  const valid =
    !!code.trim() &&
    (!needsMetric || !!metric) &&
    rows.length > 0 &&
    rows.every((r) => isDecimal(r.value)) &&
    rows.filter((r) => r.recurring).length <= 1;
  const set = (i: number, patch: Partial<ThresholdRow>) =>
    setRows(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  const submit = async () => {
    setTried(true);
    if (!valid) return;
    const body = {
      id: alert?.id,
      code: code.trim(),
      name: name.trim() || undefined,
      alertType: type,
      direction: direction || undefined,
      billableMetricId: needsMetric ? metric : undefined,
      thresholds: rows.map((r) => ({
        value: r.value.trim(),
        code: r.code.trim() || undefined,
        recurring: r.recurring,
        notifyOn:
          r.resolved && !r.recurring ? [AlertNotifyOn.TRIGGERED, AlertNotifyOn.RESOLVED] : [AlertNotifyOn.TRIGGERED],
      })),
    };
    if (alert) await update.mutateAsync({ ...owner(o), alert: body });
    else await create.mutateAsync({ ...owner(o), alert: body });
    await queryClient.invalidateQueries();
    toast(t(alert ? "subscriptions.alertSaved" : "subscriptions.alertCreated"), { type: "success" });
    onOpenChange(false);
  };

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="lg"
      title={t(alert ? "subscriptions.editAlert" : "subscriptions.newAlert")}
      description={t("subscriptions.alertHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={create.isPending || update.isPending}
            disabled={tried && !valid}
            onClick={submit}
          >
            {t(alert ? "common.save" : "subscriptions.createAlert")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label={t("subscriptions.alertType")}>
          <Select
            aria-label={t("subscriptions.alertType")}
            disabled={!!alert}
            options={types.map((v) => ({ value: enumKey(AlertType, v), label: t(alertTypeKey(v)) }))}
            value={enumKey(AlertType, type)}
            onValueChange={(v) => setType(types.find((x) => enumKey(AlertType, x) === v) ?? types[0]!)}
          />
        </Field>
        {needsMetric && (
          <Field label={t("subscriptions.alertMetric")} error={tried && !metric ? t("common.required") : undefined}>
            <MetricPicker value={metric} onChange={setMetric} />
          </Field>
        )}
        <FieldRow>
          <Field label={t("common.name")} optional>
            <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />
          </Field>
          <Field label={t("common.code")} error={tried && !code.trim() ? t("common.required") : undefined}>
            <Input value={code} onChange={(e) => setCode(e.target.value)} maxLength={255} mono disabled={!!alert} />
          </Field>
        </FieldRow>
        {o.walletId && (
          <Field label={t("subscriptions.alertDirection")}>
            <Select
              aria-label={t("subscriptions.alertDirection")}
              options={[
                { value: "unspecified", label: t("common.default") },
                { value: "increasing", label: t("subscriptions.alertDirection.increasing") },
                { value: "decreasing", label: t("subscriptions.alertDirection.decreasing") },
              ]}
              value={enumKey(AlertDirection, direction)}
              onValueChange={(v) =>
                setDirection(
                  v === "increasing"
                    ? AlertDirection.INCREASING
                    : v === "decreasing"
                      ? AlertDirection.DECREASING
                      : AlertDirection.UNSPECIFIED,
                )
              }
            />
          </Field>
        )}
        <div className="flex flex-col gap-3">
          <span className="text-callout font-medium text-fg">{t("subscriptions.alertThresholds")}</span>
          {rows.map((r, i) => (
            <div key={r.key} className="flex flex-wrap items-end gap-3">
              <Field
                label={t("subscriptions.thresholdValue")}
                className="w-36"
                error={tried && !isDecimal(r.value) ? t("subscriptions.invalid") : undefined}
              >
                <Input value={r.value} inputMode="decimal" mono onChange={(e) => set(i, { value: e.target.value })} />
              </Field>
              <Field label={t("common.code")} optional className="min-w-32 flex-1">
                <Input value={r.code} maxLength={255} mono onChange={(e) => set(i, { code: e.target.value })} />
              </Field>
              <Switch
                className="pb-2"
                label={t("subscriptions.recurring")}
                checked={r.recurring}
                onCheckedChange={(c) => set(i, { recurring: c, resolved: c ? false : r.resolved })}
              />
              {!r.recurring && (
                <Switch
                  className="pb-2"
                  label={t("subscriptions.notifyResolved")}
                  checked={r.resolved}
                  onCheckedChange={(c) => set(i, { resolved: c })}
                />
              )}
              <Button
                icon="delete"
                variant="ghost"
                aria-label={t("common.remove")}
                disabled={rows.length === 1}
                onClick={() => setRows(rows.filter((_, j) => j !== i))}
              />
            </div>
          ))}
          {tried && rows.filter((r) => r.recurring).length > 1 && (
            <p className="text-callout text-danger-fg">{t("subscriptions.oneRecurring")}</p>
          )}
          <div>
            <Button
              size="sm"
              icon="add"
              onClick={() =>
                setRows([...rows, { key: nextKey.current++, value: "", code: "", recurring: false, resolved: false }])
              }
            >
              {t("subscriptions.addThreshold")}
            </Button>
          </div>
        </div>
      </div>
    </Dialog>
  );
}

const alertRows = (r: ListAlertsResponse) => r.alerts;

function Triggered({ o }: { o: AlertOwner }) {
  const t = useT();
  const f = useFormat();
  const q = useQuery(AlertService.method.listTriggeredAlerts, { ...owner(o), pageSize: 20 });
  const rows = q.data?.triggeredAlerts ?? [];
  if (q.isPending || rows.length === 0) return null;
  return (
    <Section title={t("subscriptions.triggeredAlerts")}>
      <Card padded={false}>
        <ul className="divide-y divide-border text-callout">
          {rows.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 px-5 py-3">
              <span className="flex flex-col">
                <span className="font-mono font-medium text-fg">{r.alertCode}</span>
                <span className="text-caption text-fg-muted">{t(alertTypeKey(r.alertType))}</span>
              </span>
              <span className="flex flex-wrap items-center gap-2">
                {r.crossedThresholds.map((th) => (
                  <Badge key={`${th.value}-${th.code}`} tone="warning">
                    {th.code || f.number(th.value)}
                  </Badge>
                ))}
                <span className="font-mono text-fg">{f.number(r.currentValue)}</span>
                <span className="text-fg-muted">
                  <DateTime value={dateOf(r.triggeredAt)} time />
                </span>
              </span>
            </li>
          ))}
        </ul>
      </Card>
    </Section>
  );
}

/** The alerts of a subscription or a wallet, editable when allowed. */
export function AlertsPanel({ o, canEdit }: { o: AlertOwner; canEdit: boolean }) {
  const t = useT();
  const f = useFormat();
  const queryClient = useQueryClient();
  const list = useList(AlertService.method.listAlerts, owner(o), alertRows);
  const [editing, setEditing] = useState<Alert | "new">();
  const [deleting, setDeleting] = useState<Alert>();
  const remove = useMutation(AlertService.method.deleteAlert);
  const col = columnsOf<Alert>();
  const columns = useMemo(
    () => [
      col.display({
        id: "alert",
        header: t("subscriptions.alert"),
        cell: ({ row: { original: a } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">{a.name || a.code}</span>
            <span className="truncate font-mono text-caption text-fg-subtle">{a.code}</span>
          </span>
        ),
      }),
      col.display({
        id: "type",
        header: t("subscriptions.alertType"),
        meta: { truncate: true },
        cell: ({ row: { original: a } }) => t(alertTypeKey(a.alertType)),
      }),
      col.display({
        id: "thresholds",
        header: t("subscriptions.alertThresholds"),
        cell: ({ row: { original: a } }) => (
          <span className="flex flex-wrap gap-1">
            {a.thresholds.map((th) => (
              <Badge key={`${th.value}-${th.code}`} tone={th.recurring ? "accent" : "neutral"}>
                {f.number(th.value)}
                {th.recurring ? " ↻" : ""}
                {th.notifyOn.includes(AlertNotifyOn.RESOLVED) && (
                  <span title={t("subscriptions.notifyResolved")}> ✓</span>
                )}
              </Badge>
            ))}
          </span>
        ),
      }),
      col.display({
        id: "last",
        header: t("subscriptions.alertLastValue"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: a } }) => (a.previousValue ? f.number(a.previousValue) : "—"),
      }),
      ...(canEdit
        ? [
            col.display({
              id: "actions",
              header: "",
              meta: { width: "3rem", align: "end" },
              cell: ({ row: { original: a } }) => (
                <Menu
                  trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />}
                  items={[
                    { label: t("common.edit"), icon: "edit", onClick: () => setEditing(a) },
                    { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(a) },
                  ]}
                />
              ),
            }),
          ]
        : []),
    ],
    [col, t, f, canEdit],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <div className="flex flex-col gap-6">
      <Section
        title={t("subscriptions.alerts")}
        description={t("subscriptions.alertsHint")}
        actions={
          canEdit && (
            <Button size="sm" icon="add" onClick={() => setEditing("new")}>
              {t("subscriptions.newAlert")}
            </Button>
          )
        }
      >
        <DataTable
          aria-label={t("subscriptions.alerts")}
          columns={columns}
          getRowId={(a) => a.id}
          empty={
            <EmptyState
              compact
              icon="alerts"
              title={t("subscriptions.noAlerts")}
              description={t("subscriptions.noAlertsHint")}
            />
          }
          {...list.table}
        />
      </Section>
      <Triggered o={o} />
      {editing && (
        <AlertDialog
          o={o}
          alert={editing === "new" ? undefined : editing}
          onOpenChange={(open) => !open && setEditing(undefined)}
        />
      )}
      <Confirm
        open={!!deleting}
        onOpenChange={(open) => !open && setDeleting(undefined)}
        danger
        title={t("subscriptions.deleteAlert")}
        description={t("subscriptions.deleteAlertHint", { code: deleting?.code ?? "" })}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync({ ...owner(o), alertId: deleting.id });
          await queryClient.invalidateQueries();
          toast(t("subscriptions.alertDeleted"), { type: "success" });
        }}
      />
    </div>
  );
}
