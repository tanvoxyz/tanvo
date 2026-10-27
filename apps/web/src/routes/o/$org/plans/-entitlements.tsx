// The entitlements of the plan form: the features the plan grants and their
// privilege values.
import { useQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { type Feature, FeatureService, PrivilegeValueType } from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Combobox } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { type ReactNode, useMemo, useState } from "react";
import { withForm } from "~/components/form.tsx";
import { useOrg } from "~/lib/org.tsx";
import { type EntitlementValues, planValues } from "./-lib.ts";

/** The features granted by the plan. */
export const Entitlements = withForm({
  defaultValues: planValues(),
  render: function Render({ form }) {
    const t = useT();
    const org = useOrg();
    const features = useQuery(
      FeatureService.method.listFeatures,
      { pageSize: 1000 },
      { enabled: org.can("features:read") },
    );
    const byId = useMemo(() => new Map((features.data?.features ?? []).map((f) => [f.id, f])), [features.data]);
    const granted = useStore(form.store, (s) => s.values.entitlements);
    const [pickerKey, setPickerKey] = useState(0);
    const left = (features.data?.features ?? []).filter((f) => !granted.some((g) => g.featureId === f.id));
    return (
      <form.Field name="entitlements" mode="array">
        {(list) => (
          <div className="flex flex-col gap-3">
            {granted.map((e, i) => (
              <EntitlementCard
                key={e.featureId}
                value={e}
                feature={byId.get(e.featureId)}
                onChange={(v) => form.setFieldValue(`entitlements[${i}]`, v)}
                onRemove={() => list.removeValue(i)}
              />
            ))}
            <div className="w-full sm:w-80">
              <Combobox
                key={pickerKey}
                items={left.map((f) => ({ value: f.id, label: f.name || f.code, hint: f.code }))}
                loading={features.isPending}
                value={null}
                placeholder={t("plans.entitlements.add")}
                aria-label={t("plans.entitlements.add")}
                onValueChange={(item) => {
                  if (!item) return;
                  list.pushValue({ featureId: item.value, privileges: {} });
                  setPickerKey((k) => k + 1);
                }}
              />
            </div>
          </div>
        )}
      </form.Field>
    );
  },
});

function EntitlementCard({
  value,
  feature,
  onChange,
  onRemove,
}: {
  value: EntitlementValues;
  feature: Feature | undefined;
  onChange: (v: EntitlementValues) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const set = (code: string, v: string) => onChange({ ...value, privileges: { ...value.privileges, [code]: v } });
  return (
    <Card className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col">
          <span className="truncate text-body font-medium text-fg">
            {feature?.name || feature?.code || value.featureId}
          </span>
          {feature && <span className="truncate font-mono text-caption text-fg-muted">{feature.code}</span>}
        </div>
        <Button variant="ghost" size="sm" icon="delete" aria-label={t("common.remove")} onClick={onRemove} />
      </div>
      {feature && feature.privileges.length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          {feature.privileges.map((p) => {
            const v = value.privileges[p.code] ?? "";
            const label = p.name || p.code;
            let control: ReactNode;
            switch (p.valueType) {
              case PrivilegeValueType.BOOLEAN:
                control = (
                  <Switch
                    aria-label={label}
                    checked={v === "true"}
                    onCheckedChange={(c) => set(p.code, c ? "true" : "false")}
                  />
                );
                break;
              case PrivilegeValueType.SELECT:
                control = (
                  <Select
                    aria-label={label}
                    options={p.selectOptions.map((o) => ({ value: o, label: o }))}
                    value={v || null}
                    onValueChange={(o) => set(p.code, o)}
                    placeholder={t("common.select")}
                  />
                );
                break;
              case PrivilegeValueType.INTEGER:
                control = (
                  <Input
                    mono
                    inputMode="numeric"
                    aria-label={label}
                    value={v}
                    onChange={(e) => set(p.code, e.target.value.replace(/[^\d-]/g, ""))}
                  />
                );
                break;
              default:
                control = <Input aria-label={label} value={v} onChange={(e) => set(p.code, e.target.value)} />;
            }
            return (
              <Field key={p.code} label={label} description={<span className="font-mono">{p.code}</span>} optional>
                {control}
              </Field>
            );
          })}
        </div>
      )}
    </Card>
  );
}
