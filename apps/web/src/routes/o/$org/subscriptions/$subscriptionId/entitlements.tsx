import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import {
  type Entitlement,
  EntitlementService,
  EntitlementSource,
  type Feature,
  FeatureService,
  type Privilege,
  PrivilegeValueType,
} from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Loader } from "@tanvo/ui/loader";
import { Menu } from "@tanvo/ui/menu";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useDeferredValue, useState } from "react";
import { QueryError } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId/entitlements")({
  component: SubscriptionEntitlements,
});

function FeaturePicker({
  value,
  onChange,
  exclude,
}: {
  value: Feature | undefined;
  onChange: (f: Feature | undefined) => void;
  exclude: Set<string>;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const search = useDeferredValue(text);
  const q = useQuery(FeatureService.method.listFeatures, { search: search || undefined, pageSize: 30 });
  const features = (q.data?.features ?? []).filter((x) => !exclude.has(x.id));
  const items: ComboboxItem[] = features.map((x) => ({ value: x.id, label: x.name || x.code, hint: x.code }));
  return (
    <Combobox
      aria-label={t("subscriptions.feature")}
      placeholder={t("subscriptions.searchFeature")}
      items={items}
      value={value ? { value: value.id, label: value.name || value.code } : null}
      onValueChange={(i) => onChange(i ? features.find((x) => x.id === i.value) : undefined)}
      onInputValueChange={setText}
      loading={q.isFetching}
    />
  );
}

const validValue = (p: Privilege, v: string) => {
  if (!v.trim()) return true;
  if (p.valueType === PrivilegeValueType.INTEGER) return /^-?\d+$/.test(v.trim());
  if (p.valueType === PrivilegeValueType.SELECT) return p.selectOptions.includes(v);
  return true;
};

function PrivilegeInput({ p, value, onChange }: { p: Privilege; value: string; onChange: (v: string) => void }) {
  const t = useT();
  switch (p.valueType) {
    case PrivilegeValueType.BOOLEAN:
      return (
        <Switch
          label={p.name || p.code}
          checked={value === "true"}
          onCheckedChange={(c) => onChange(c ? "true" : "false")}
        />
      );
    case PrivilegeValueType.SELECT:
      return (
        <Select
          aria-label={p.name || p.code}
          options={[
            { value: "", label: t("subscriptions.privilegeUnset") },
            ...p.selectOptions.map((o) => ({ value: o, label: o })),
          ]}
          value={value}
          onValueChange={onChange}
        />
      );
    default:
      return (
        <Input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          inputMode={p.valueType === PrivilegeValueType.INTEGER ? "numeric" : undefined}
          mono={p.valueType === PrivilegeValueType.INTEGER}
          maxLength={255}
        />
      );
  }
}

function EntitlementDialog({
  subscriptionId,
  entitlement,
  granted,
  onOpenChange,
}: {
  subscriptionId: string;
  entitlement?: Entitlement;
  granted: Set<string>;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [picked, setPicked] = useState<Feature>();
  const featureId = entitlement?.featureId ?? picked?.id ?? "";
  const feature = useQuery(FeatureService.method.getFeature, { featureId }, { enabled: !!featureId }).data?.feature;
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries((entitlement?.privileges ?? []).map((p) => [p.privilegeCode, p.value])),
  );
  const upsert = useMutation(EntitlementService.method.upsertEntitlement);
  const privileges = feature?.privileges ?? [];
  const valid = !!featureId && privileges.every((p) => validValue(p, values[p.code] ?? ""));
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t(entitlement ? "subscriptions.editEntitlement" : "subscriptions.addEntitlement")}
      description={t("subscriptions.entitlementHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            disabled={!valid}
            loading={upsert.isPending}
            onClick={async () => {
              await upsert.mutateAsync({
                subscriptionId,
                entitlement: {
                  featureId,
                  privileges: privileges
                    .filter((p) => (values[p.code] ?? "").trim())
                    .map((p) => ({ privilegeCode: p.code, value: values[p.code]!.trim() })),
                },
              });
              await queryClient.invalidateQueries();
              toast(t("subscriptions.entitlementSaved"), { type: "success" });
              onOpenChange(false);
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {entitlement ? (
          <Field label={t("subscriptions.feature")}>
            <Input value={entitlement.featureName || entitlement.featureCode} readOnly disabled />
          </Field>
        ) : (
          <Field label={t("subscriptions.feature")}>
            <FeaturePicker value={picked} onChange={setPicked} exclude={granted} />
          </Field>
        )}
        {featureId && !feature && <Loader compact className="min-h-16" />}
        {privileges.map((p) => (
          <Field
            key={p.code}
            label={p.valueType === PrivilegeValueType.BOOLEAN ? undefined : p.name || p.code}
            description={p.code}
            optional
            error={validValue(p, values[p.code] ?? "") ? undefined : t("subscriptions.invalid")}
          >
            <PrivilegeInput
              p={p}
              value={values[p.code] ?? ""}
              onChange={(v) => setValues({ ...values, [p.code]: v })}
            />
          </Field>
        ))}
      </div>
    </Dialog>
  );
}

function SubscriptionEntitlements() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { subscriptionId } = Route.useParams();
  const q = useQuery(EntitlementService.method.listEntitlements, { subscriptionId });
  const [editing, setEditing] = useState<Entitlement | "new">();
  const [removing, setRemoving] = useState<Entitlement>();
  const remove = useMutation(EntitlementService.method.deleteEntitlement);
  const removePrivilege = useMutation(EntitlementService.method.deleteEntitlementPrivilege);
  const canEdit = org.can("plans:update");
  const list = q.data?.entitlements ?? [];
  const granted = new Set(list.map((e) => e.featureId));
  const sourceBadge = (s: EntitlementSource) =>
    s === EntitlementSource.SUBSCRIPTION ? (
      <Badge tone="accent">{t("subscriptions.sourceSubscription")}</Badge>
    ) : (
      <Badge>{t("subscriptions.sourcePlan")}</Badge>
    );

  return (
    <div className="px-6 py-6">
      <Section
        title={t("subscriptions.entitlements")}
        description={t("subscriptions.entitlementsHint")}
        actions={
          canEdit && (
            <Button size="sm" icon="add" onClick={() => setEditing("new")}>
              {t("subscriptions.addEntitlement")}
            </Button>
          )
        }
      >
        {q.isError ? (
          <QueryError error={q.error} retry={() => q.refetch()} />
        ) : q.isPending ? (
          <Loader compact className="min-h-32" />
        ) : list.length === 0 ? (
          <EmptyState
            icon="features"
            title={t("subscriptions.noEntitlements")}
            description={t("subscriptions.noEntitlementsHint")}
          />
        ) : (
          <div className="flex flex-col gap-3">
            {list.map((e) => (
              <Card key={e.featureId}>
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex min-w-0 flex-col">
                    <span className="flex items-center gap-2 font-medium text-fg">
                      {e.featureName || e.featureCode}
                      {sourceBadge(e.source)}
                    </span>
                    <span className="font-mono text-caption text-fg-subtle">{e.featureCode}</span>
                  </div>
                  {canEdit && (
                    <Menu
                      trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />}
                      items={[
                        { label: t("common.edit"), icon: "edit", onClick: () => setEditing(e) },
                        {
                          label: t("subscriptions.removeEntitlement"),
                          icon: "delete",
                          danger: true,
                          onClick: () => setRemoving(e),
                        },
                      ]}
                    />
                  )}
                </div>
                {e.privileges.length > 0 && (
                  <ul className="mt-3 flex flex-col gap-2 border-border border-t pt-3 text-callout">
                    {e.privileges.map((p) => (
                      <li key={p.privilegeCode} className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-mono text-fg-muted">{p.privilegeCode}</span>
                        <span className="flex items-center gap-2">
                          <span className="font-mono text-fg">{p.value}</span>
                          {sourceBadge(p.source)}
                          {canEdit && p.source === EntitlementSource.SUBSCRIPTION && (
                            <Button
                              size="sm"
                              variant="ghost"
                              icon="close"
                              aria-label={t("subscriptions.resetPrivilege")}
                              loading={removePrivilege.isPending}
                              onClick={async () => {
                                await removePrivilege.mutateAsync({
                                  subscriptionId,
                                  featureId: e.featureId,
                                  privilegeCode: p.privilegeCode,
                                });
                                await queryClient.invalidateQueries();
                              }}
                            />
                          )}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </Card>
            ))}
          </div>
        )}
      </Section>
      {editing && (
        <EntitlementDialog
          subscriptionId={subscriptionId}
          entitlement={editing === "new" ? undefined : editing}
          granted={granted}
          onOpenChange={(o) => !o && setEditing(undefined)}
        />
      )}
      <Confirm
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(undefined)}
        danger
        title={t("subscriptions.removeEntitlement")}
        description={t("subscriptions.removeEntitlementHint", {
          name: removing?.featureName || removing?.featureCode || "",
        })}
        confirmLabel={t("common.remove")}
        onConfirm={async () => {
          if (!removing) return;
          await remove.mutateAsync({ subscriptionId, featureId: removing.featureId });
          await queryClient.invalidateQueries();
          toast(t("subscriptions.entitlementRemoved"), { type: "success" });
        }}
      />
    </div>
  );
}
