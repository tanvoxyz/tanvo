// Forms over TanStack Form, bound to the components of libs/ui: each field
// component takes its value, errors and blur from the field it is in.

import { createFormHook, createFormHookContexts } from "@tanstack/react-form";
import { Button, type ButtonProps } from "@tanvo/ui/button";
import { Checkbox, RadioGroup, type RadioOption, Switch } from "@tanvo/ui/checkbox";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useI18n, useT } from "@tanvo/ui/i18n";
import { Input, type InputProps, Textarea } from "@tanvo/ui/input";
import { type Option, Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { errorReason, fieldViolations } from "~/lib/errors.ts";
import { errorMessage } from "~/lib/query.ts";

export const { fieldContext, formContext, useFieldContext, useFormContext } = createFormHookContexts();

type Labelled = {
  label?: ReactNode;
  description?: ReactNode;
  optional?: boolean;
  aside?: ReactNode;
  className?: string;
};

type ServerErrorsValue = {
  errors: Record<string, string>;
  clear: (name: string) => void;
  /** Records a field as shown; returns the function forgetting it. */
  register: (name: string) => () => void;
};

const ServerErrorsContext = createContext<ServerErrorsValue>({ errors: {}, clear: () => {}, register: () => () => {} });

// The errors a field shows: the client's after it was touched or a submit,
// and the server's until its value changes.
function useErrors(field: {
  name: string;
  state: { value: unknown; meta: { errors: unknown[]; isTouched: boolean; errorMap: Record<string, unknown> } };
}): unknown[] {
  const server = useContext(ServerErrorsContext);
  const { register } = server;
  useEffect(() => register(field.name), [register, field.name]);
  const value = field.state.value;
  const first = useRef(value);
  useEffect(() => {
    if (value !== first.current) {
      first.current = value;
      server.clear(field.name);
    }
  }, [value, field.name, server]);
  const meta = field.state.meta;
  const client = meta.errorMap.onSubmit || meta.isTouched ? meta.errors : [];
  const own = server.errors[field.name];
  return own ? [...client, own] : client;
}

/**
 * The errors the API returned for a form's fields. capture(err) shows the
 * field violations of err on the fields that rename maps them to (the API's
 * snake_case path, without the request's message name, in camelCase by
 * default), and the rest in a toast. Wrap the form in <ServerErrors value={…value}>.
 */
export function useServerErrors(rename?: (path: string) => string | undefined) {
  const t = useT();
  const { messages } = useI18n();
  const [errors, setErrors] = useState<Record<string, string>>({});
  const clear = useCallback(
    (name: string) =>
      setErrors((e) => {
        if (!(name in e)) return e;
        const { [name]: _, ...rest } = e;
        return rest;
      }),
    [],
  );
  const shown = useRef(new Map<string, number>());
  const register = useCallback((name: string) => {
    shown.current.set(name, (shown.current.get(name) ?? 0) + 1);
    return () => {
      const n = (shown.current.get(name) ?? 1) - 1;
      if (n > 0) shown.current.set(name, n);
      else shown.current.delete(name);
    };
  }, []);
  const value = useMemo(() => ({ errors, clear, register }), [errors, clear, register]);
  const capture = useCallback(
    (err: unknown) => {
      const fields: Record<string, string> = {};
      let unmapped = false;
      for (const v of fieldViolations(err)) {
        const path = v.field.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase());
        const name = rename ? rename(path) : path.split(".").slice(1).join(".") || path;
        // The reason is a code the strings translate; the description is the API's English.
        const key = `errors.${v.reason.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase())}` as MessageKey;
        const message = key in messages ? t(key) : v.description || v.reason;
        if (name && shown.current.has(name)) fields[name] ??= message;
        else unmapped = true;
      }
      setErrors(fields);
      if (unmapped || Object.keys(fields).length === 0) {
        // An error without fields shows its reason's string when there is one.
        const reason = errorReason(err);
        const key = `errors.${reason?.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase())}` as MessageKey;
        toast(Object.keys(fields).length === 0 && reason && key in messages ? t(key) : errorMessage(err), {
          type: "error",
        });
      }
    },
    [rename, t, messages],
  );
  return { errors, capture, clear, value };
}

/** Provides the server errors of useServerErrors to the fields under it. */
export function ServerErrors({ value, children }: { value: ServerErrorsValue; children: ReactNode }) {
  return <ServerErrorsContext.Provider value={value}>{children}</ServerErrorsContext.Provider>;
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
      error={useErrors(field)}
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
      error={useErrors(field)}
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
      error={useErrors(field)}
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

function ComboboxField({
  label,
  description,
  optional,
  className,
  items,
  placeholder,
  disabled,
}: Labelled & { items: readonly ComboboxItem[]; placeholder?: string; disabled?: boolean }) {
  const field = useFieldContext<string>();
  const value = field.state.value;
  const selected = value ? (items.find((i) => i.value === value) ?? { value, label: value }) : null;
  return (
    <Field
      label={label}
      description={description}
      optional={optional}
      className={className}
      error={useErrors(field)}
      name={field.name}
    >
      <Combobox
        items={items}
        value={selected}
        onValueChange={(i) => field.handleChange(i?.value ?? "")}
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
  disabled,
}: Labelled & { options: readonly RadioOption<V>[]; cards?: boolean; disabled?: boolean }) {
  const field = useFieldContext<V>();
  return (
    <Field label={label} description={description} className={className} error={useErrors(field)} name={field.name}>
      <RadioGroup
        options={options}
        value={field.state.value}
        onValueChange={(v) => field.handleChange(v)}
        cards={cards}
        disabled={disabled}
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
  fieldComponents: { TextField, TextareaField, SelectField, ComboboxField, RadioField, SwitchField, CheckboxField },
  formComponents: { SubmitButton },
});
