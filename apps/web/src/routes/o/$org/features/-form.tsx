// The feature form, shared by the creation and edit pages: the feature and
// its privileges.
import { create } from "@bufbuild/protobuf";
import { useStore } from "@tanstack/react-form";
import {
  type Feature,
  FeatureSchema,
  type Privilege,
  PrivilegeValueType,
} from "@tanvo/proto/tanvo/catalog/v1/feature_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Callout } from "@tanvo/ui/empty";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { useState } from "react";
import { z } from "zod";
import { useAppForm, withForm } from "~/components/form.tsx";
import { FieldRow, FormSection } from "~/components/page.tsx";
import { changedPaths, codeOf, str, ValuesInput } from "../plans/-kit.tsx";

/** The value types of privileges, as the form names them. */
export const valueTypeKeys = ["boolean", "integer", "string", "select"] as const;
export type ValueTypeKey = (typeof valueTypeKeys)[number];

const valueTypes: Record<ValueTypeKey, PrivilegeValueType> = {
  boolean: PrivilegeValueType.BOOLEAN,
  integer: PrivilegeValueType.INTEGER,
  string: PrivilegeValueType.STRING,
  select: PrivilegeValueType.SELECT,
};

/** The form's name of a value type. */
export function valueTypeKey(t: PrivilegeValueType): ValueTypeKey {
  return valueTypeKeys.find((k) => valueTypes[k] === t) ?? "string";
}

/** A privilege of the form; saved is set on privileges the feature already has. */
export type PrivilegeValues = {
  code: string;
  name: string;
  type: ValueTypeKey;
  options: string[];
  saved: boolean;
  /** The select options already saved, which an update cannot remove. */
  savedOptions: string[];
};

/** The values of the feature form. */
export type FeatureValues = {
  name: string;
  code: string;
  description: string;
  privileges: PrivilegeValues[];
};

function privilegeValues(p: Privilege): PrivilegeValues {
  return {
    code: p.code,
    name: p.name,
    type: valueTypeKey(p.valueType),
    options: [...p.selectOptions],
    saved: true,
    savedOptions: [...p.selectOptions],
  };
}

/** A new privilege of the form. */
export function newPrivilege(): PrivilegeValues {
  return { code: "", name: "", type: "boolean", options: [], saved: false, savedOptions: [] };
}

/** The values of a feature; a new one when f is unset. */
export function featureValues(f?: Feature): FeatureValues {
  return {
    name: f?.name ?? "",
    code: f?.code ?? "",
    description: f?.description ?? "",
    privileges: (f?.privileges ?? []).map(privilegeValues),
  };
}

/** The feature the values describe. */
export function featureOf(v: FeatureValues, id?: string): Feature {
  return create(FeatureSchema, {
    id,
    code: v.code.trim(),
    name: str(v.name),
    description: str(v.description),
    privileges: v.privileges.map((p) => ({
      code: p.code.trim(),
      name: str(p.name),
      valueType: valueTypes[p.type],
      selectOptions: p.type === "select" ? p.options : [],
    })),
  });
}

const fieldsOf: Partial<Record<keyof FeatureValues, string[]>> = {
  name: ["name"],
  description: ["description"],
  privileges: ["privileges"],
};

/** The update mask of the values that changed. */
export function featureChanges(initial: FeatureValues, v: FeatureValues): string[] {
  return changedPaths(fieldsOf, initial, v).filter((p) => p !== "privileges" || v.privileges.length > 0);
}

/** The codes of the saved privileges the values no longer list. */
export function removedPrivileges(initial: FeatureValues, v: FeatureValues): string[] {
  return initial.privileges.filter((p) => !v.privileges.some((q) => q.saved && q.code === p.code)).map((p) => p.code);
}

/** Maps the API's field paths to the form's. */
export function featureFieldName(path: string): string | undefined {
  return path.replace(/^feature\./, "");
}

/** The messages of privilegeErrors. */
type PrivilegeMessages = { required: string; duplicate: string; options: string };

/** The errors of the privileges, by path such as 1.code. */
export function privilegeErrors(ps: PrivilegeValues[], m: PrivilegeMessages): Record<string, string> {
  const out: Record<string, string> = {};
  ps.forEach((p, i) => {
    const code = p.code.trim();
    if (!code) out[`${i}.code`] = m.required;
    else if (ps.some((q, j) => j < i && q.code.trim() === code)) out[`${i}.code`] = m.duplicate;
    if (p.type === "select" && p.options.length === 0) out[`${i}.options`] = m.options;
  });
  return out;
}

function usePrivilegeMessages(): PrivilegeMessages {
  const t = useT();
  return {
    required: t("common.required"),
    duplicate: t("features.privileges.duplicate"),
    options: t("features.privileges.optionsRequired"),
  };
}

/** A new form over the feature values; it does not submit invalid privileges. */
export function useFeatureForm(defaultValues: FeatureValues, onSubmit: (v: FeatureValues) => Promise<void>) {
  const m = usePrivilegeMessages();
  return useAppForm({
    defaultValues,
    validators: {
      onSubmit: ({ value }) => (Object.keys(privilegeErrors(value.privileges, m)).length ? m.required : undefined),
    },
    onSubmit: ({ value }) => onSubmit(value),
  });
}

/** The sections of the feature form; editing keeps the code as it is. */
export const FeatureFields = withForm({
  defaultValues: featureValues(),
  props: { editing: false, removed: [] as string[] },
  render: function Render({ form, editing, removed }) {
    const t = useT();
    const m = usePrivilegeMessages();
    const [codeTouched, setCodeTouched] = useState(editing);
    const privileges = useStore(form.store, (s) => s.values.privileges);
    const showErrors = useStore(form.store, (s) => s.submissionAttempts > 0);
    const errors = showErrors ? privilegeErrors(privileges, m) : {};
    const required = z.string().trim().min(1, t("common.required"));
    return (
      <>
        <FormSection title={t("features.sectionSettings")} description={t("features.sectionSettingsHint")}>
          <FieldRow>
            <form.AppField
              name="name"
              listeners={{
                onChange: ({ value }) => {
                  if (!codeTouched) form.setFieldValue("code", codeOf(value));
                },
              }}
            >
              {(f) => <f.TextField label={t("common.name")} placeholder={t("features.namePlaceholder")} optional />}
            </form.AppField>
            <form.AppField
              name="code"
              validators={{ onBlur: required, onSubmit: required }}
              listeners={{ onChange: () => setCodeTouched(true) }}
            >
              {(f) => (
                <f.TextField label={t("common.code")} description={t("features.codeHint")} mono disabled={editing} />
              )}
            </form.AppField>
          </FieldRow>
          <form.AppField name="description">
            {(f) => <f.TextareaField label={t("common.description")} rows={2} optional />}
          </form.AppField>
        </FormSection>
        <FormSection title={t("features.sectionPrivileges")} description={t("features.sectionPrivilegesHint")}>
          {removed.length > 0 && (
            <Callout tone="warning">{t("features.privileges.removedHint", { codes: removed.join(", ") })}</Callout>
          )}
          <form.Field name="privileges" mode="array">
            {(list) => (
              <div className="flex flex-col gap-3">
                {privileges.map((p, i) => (
                  <PrivilegeCard
                    // biome-ignore lint/suspicious/noArrayIndexKey: privileges are positional while edited.
                    key={i}
                    value={p}
                    errors={{ code: errors[`${i}.code`], options: errors[`${i}.options`] }}
                    onChange={(v) => form.setFieldValue(`privileges[${i}]`, v)}
                    onRemove={() => list.removeValue(i)}
                  />
                ))}
                <div>
                  <Button
                    variant="secondary"
                    size="sm"
                    icon="add"
                    onClick={() => list.pushValue(newPrivilege())}
                    disabled={privileges.length >= 50}
                  >
                    {t("features.privileges.add")}
                  </Button>
                </div>
              </div>
            )}
          </form.Field>
        </FormSection>
      </>
    );
  },
});

function PrivilegeCard({
  value: p,
  errors,
  onChange,
  onRemove,
}: {
  value: PrivilegeValues;
  errors: { code?: string; options?: string };
  onChange: (v: PrivilegeValues) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const [codeTouched, setCodeTouched] = useState(p.saved || !!p.code);
  const set = (patch: Partial<PrivilegeValues>) => onChange({ ...p, ...patch });
  return (
    <Card className="flex flex-col gap-4">
      <div className="flex items-start gap-3">
        <div className="grid min-w-0 flex-1 gap-3 sm:grid-cols-3">
          <Field label={t("common.name")} optional>
            <Input
              value={p.name}
              placeholder={t("features.privileges.namePlaceholder")}
              onChange={(e) =>
                set(codeTouched ? { name: e.target.value } : { name: e.target.value, code: codeOf(e.target.value) })
              }
            />
          </Field>
          <Field label={t("common.code")} error={errors.code}>
            <Input
              mono
              value={p.code}
              disabled={p.saved}
              onChange={(e) => {
                setCodeTouched(true);
                set({ code: e.target.value });
              }}
            />
          </Field>
          <Field label={t("features.privileges.valueType")}>
            <Select
              options={valueTypeKeys.map((k) => ({ value: k, label: t(`features.valueTypes.${k}`) }))}
              value={p.type}
              onValueChange={(type) => set({ type })}
              disabled={p.saved}
            />
          </Field>
        </div>
        <Button
          variant="ghost"
          size="sm"
          icon="delete"
          className="mt-6"
          aria-label={t("common.remove")}
          onClick={onRemove}
        />
      </div>
      {p.type === "select" && (
        <Field
          label={t("features.privileges.options")}
          description={p.saved ? t("features.privileges.optionsSavedHint") : t("features.privileges.optionsHint")}
          error={errors.options}
        >
          <ValuesInput
            aria-label={t("features.privileges.options")}
            value={p.options}
            // Saved options stay: an update only adds options.
            locked={p.savedOptions}
            onChange={(options) => set({ options })}
            placeholder={t("features.privileges.optionPlaceholder")}
            max={100}
          />
        </Field>
      )}
    </Card>
  );
}
