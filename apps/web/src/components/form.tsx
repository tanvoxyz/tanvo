// Forms over TanStack Form, bound to the components of libs/ui: each field
// component takes its value, errors and blur from the field it is in.

import { createFormHook, createFormHookContexts } from "@tanstack/react-form";
import { Button, type ButtonProps } from "@tanvo/ui/button";
import { Checkbox, RadioGroup, type RadioOption, Switch } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { Input, type InputProps, Textarea } from "@tanvo/ui/input";
import { type Option, Select } from "@tanvo/ui/select";
import type { ReactNode } from "react";
import { fieldViolations } from "~/lib/errors.ts";

export const { fieldContext, formContext, useFieldContext, useFormContext } = createFormHookContexts();

type Labelled = {
  label?: ReactNode;
  description?: ReactNode;
  optional?: boolean;
  aside?: ReactNode;
  className?: string;
};

function errorsOf(meta: { errors: unknown[]; isTouched: boolean; errorMap: Record<string, unknown> }): unknown[] {
  // Server errors show at once; the others after the field was touched.
  if (meta.errorMap.onServer || meta.errorMap.onSubmit) return meta.errors;
  return meta.isTouched ? meta.errors : [];
}

function TextField({
  label,
  description,
  optional,
  aside,
  className,
  ...input
}: Labelled & Omit<InputProps, "value" | "onChange">) {
  const field = useFieldContext<string>();
  return (
    <Field
      label={label}
      description={description}
      optional={optional}
      aside={aside}
      className={className}
      error={errorsOf(field.state.meta)}
      name={field.name}
    >
      <Input
        value={field.state.value ?? ""}
        onChange={(e) => field.handleChange(e.target.value)}
        onBlur={field.handleBlur}
        {...input}
      />
    </Field>
  );
}

function TextareaField({ label, description, optional, className, rows }: Labelled & { rows?: number }) {
  const field = useFieldContext<string>();
  return (
    <Field
      label={label}
      description={description}
      optional={optional}
      className={className}
      error={errorsOf(field.state.meta)}
      name={field.name}
    >
      <Textarea
        rows={rows}
        value={field.state.value ?? ""}
        onChange={(e) => field.handleChange(e.target.value)}
        onBlur={field.handleBlur}
      />
    </Field>
  );
}

function SelectField<V extends string>({
  label,
  description,
  optional,
  className,
  options,
  placeholder,
  disabled,
}: Labelled & { options: readonly Option<V>[]; placeholder?: string; disabled?: boolean }) {
  const field = useFieldContext<V>();
  return (
    <Field
      label={label}
      description={description}
      optional={optional}
      className={className}
      error={errorsOf(field.state.meta)}
      name={field.name}
    >
      <Select
        options={options}
        value={field.state.value || null}
        onValueChange={(v) => field.handleChange(v)}
        placeholder={placeholder}
        disabled={disabled}
      />
    </Field>
  );
}

function RadioField<V extends string>({
  label,
  description,
  className,
  options,
  cards,
}: Labelled & { options: readonly RadioOption<V>[]; cards?: boolean }) {
  const field = useFieldContext<V>();
  return (
    <Field
      label={label}
      description={description}
      className={className}
      error={errorsOf(field.state.meta)}
      name={field.name}
    >
      <RadioGroup
        options={options}
        value={field.state.value}
        onValueChange={(v) => field.handleChange(v)}
        cards={cards}
      />
    </Field>
  );
}

function SwitchField({ label, description, disabled }: Labelled & { disabled?: boolean }) {
  const field = useFieldContext<boolean>();
  return (
    <Switch
      label={label}
      description={description}
      checked={!!field.state.value}
      onCheckedChange={(c) => field.handleChange(c)}
      disabled={disabled}
    />
  );
}

function CheckboxField({ label, description, disabled }: Labelled & { disabled?: boolean }) {
  const field = useFieldContext<boolean>();
  return (
    <Checkbox
      label={label}
      description={description}
      checked={!!field.state.value}
      onCheckedChange={(c) => field.handleChange(c)}
      disabled={disabled}
    />
  );
}

/** The submit button of a form: disabled until valid, loading while submitting. */
function SubmitButton({ children, variant = "primary", ...props }: Omit<ButtonProps, "type">) {
  const form = useFormContext();
  return (
    <form.Subscribe selector={(s) => [s.isSubmitting, s.canSubmit] as const}>
      {([submitting, canSubmit]) => (
        <Button type="submit" variant={variant} loading={submitting} disabled={!canSubmit} {...props}>
          {children}
        </Button>
      )}
    </form.Subscribe>
  );
}

export const { useAppForm, withForm } = createFormHook({
  fieldContext,
  formContext,
  fieldComponents: { TextField, TextareaField, SelectField, RadioField, SwitchField, CheckboxField },
  formComponents: { SubmitButton },
});

/**
 * The field errors of an API error, keyed by the form's field names; map
 * renames the API's field paths. Returned from an onSubmitAsync validator,
 * they show on their fields.
 */
export function serverFieldErrors(
  err: unknown,
  map: Record<string, string> = {},
): { fields: Record<string, string> } | undefined {
  const violations = fieldViolations(err);
  if (violations.length === 0) return undefined;
  const fields: Record<string, string> = {};
  for (const v of violations) {
    const name = map[v.field] ?? v.field.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase());
    fields[name] ??= v.description || v.reason;
  }
  return { fields };
}
