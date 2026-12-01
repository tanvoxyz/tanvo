// Building blocks shared by the catalog pages: value helpers, the tax and
// multi-value pickers, list filters kept in the URL, and the activity log of
// an object.
import { useQuery } from "@connectrpc/connect-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import {
  type ActivityLog,
  ActivitySource,
  type ListActivityLogsResponse,
  LogService,
} from "@tanvo/proto/tanvo/log/v1/log_pb";
import { TaxService } from "@tanvo/proto/tanvo/tax/v1/tax_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Combobox, type ComboboxItem } from "@tanvo/ui/combobox";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { DialogClose, Sheet } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { type Option, Select } from "@tanvo/ui/select";
import { type ReactNode, useMemo, useState } from "react";
import { z } from "zod";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";

/** A trimmed string, undefined when empty: empty strings are values the API rejects. */
export function str(x: string | undefined): string | undefined {
  return x?.trim() || undefined;
}

/** A code made of a name: lower case, words joined by underscores. */
export function codeOf(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 100);
}

/** A non-negative decimal: 12, 0.5, 1000.25. */
export const DECIMAL = /^\d+(\.\d+)?$/;
/** A whole number. */
export const INTEGER = /^\d+$/;

/** A zod schema of a required non-negative decimal. */
export function decimalSchema(required: string, invalid: string) {
  return z.string().trim().min(1, required).regex(DECIMAL, invalid);
}

/** A zod schema of an optional non-negative decimal. */
export function optionalDecimalSchema(invalid: string) {
  return z
    .string()
    .trim()
    .regex(/^(\d+(\.\d+)?)?$/, invalid);
}

/** The update mask of the form values that changed, by the message fields each value writes. */
export function changedPaths<V extends Record<string, unknown>>(
  fieldsOf: Partial<Record<keyof V, string[]>>,
  initial: V,
  values: V,
): string[] {
  const paths = new Set<string>();
  for (const key of Object.keys(fieldsOf) as (keyof V)[]) {
    if (JSON.stringify(initial[key]) !== JSON.stringify(values[key])) for (const f of fieldsOf[key] ?? []) paths.add(f);
  }
  return [...paths];
}

/** The taxes of the organization, as picker items labelled with their rate. */
export function useTaxItems(): { items: ComboboxItem[]; loading: boolean; byId: Map<string, ComboboxItem> } {
  const f = useFormat();
  const q = useQuery(TaxService.method.listTaxes, { pageSize: 1000 });
  return useMemo(() => {
    const items = (q.data?.taxes ?? []).map((tax) => ({
      value: tax.id,
      label: `${tax.name} (${f.number(tax.rate)} %)`,
      hint: tax.code,
    }));
    return { items, loading: q.isPending, byId: new Map(items.map((i) => [i.value, i])) };
  }, [q.data, q.isPending, f]);
}

/** The taxes applied to an object, picked from the organization's. */
export function TaxesInput({
  value,
  onChange,
  disabled,
}: {
  value: readonly string[];
  onChange: (value: string[]) => void;
  disabled?: boolean;
}) {
  const t = useT();
  const taxes = useTaxItems();
  return (
    <MultiPicker
      items={taxes.items}
      loading={taxes.loading}
      value={value}
      onChange={onChange}
      disabled={disabled}
      placeholder={t("plans.addTax")}
      aria-label={t("plans.taxes")}
    />
  );
}

/** Several values picked from a list: the picked ones as removable chips, a combobox adding more. */
export function MultiPicker({
  items,
  value,
  onChange,
  placeholder,
  disabled,
  loading,
  "aria-label": ariaLabel,
}: {
  items: readonly ComboboxItem[];
  value: readonly string[];
  onChange: (value: string[]) => void;
  placeholder?: string;
  disabled?: boolean;
  loading?: boolean;
  "aria-label"?: string;
}) {
  const t = useT();
  const [key, setKey] = useState(0);
  const byValue = new Map(items.map((i) => [i.value, i]));
  const left = items.filter((i) => !value.includes(i.value));
  return (
    <div className="flex flex-col gap-2">
      {value.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {value.map((v) => (
            <li
              key={v}
              className="inline-flex h-7 items-center gap-1 rounded-md border border-border bg-surface-raised pr-0.5 pl-2.5 text-callout text-fg"
            >
              <span className="max-w-64 truncate">{byValue.get(v)?.label ?? v}</span>
              {!disabled && (
                <Button
                  variant="ghost"
                  size="sm"
                  icon="close"
                  aria-label={t("common.remove")}
                  onClick={() => onChange(value.filter((x) => x !== v))}
                  className="size-6"
                />
              )}
            </li>
          ))}
        </ul>
      )}
      {!disabled && (
        <Combobox
          key={key}
          items={left}
          value={null}
          loading={loading}
          aria-label={ariaLabel}
          placeholder={placeholder ?? t("common.select")}
          onValueChange={(i) => {
            if (i) {
              onChange([...value, i.value]);
              setKey((k) => k + 1);
            }
          }}
        />
      )}
    </div>
  );
}

/** Free-text values entered one at a time: chips and an input adding on Enter. */
export function ValuesInput({
  value,
  onChange,
  placeholder,
  "aria-label": ariaLabel,
  max = 1000,
  locked = [],
}: {
  value: readonly string[];
  onChange: (value: string[]) => void;
  placeholder?: string;
  "aria-label"?: string;
  max?: number;
  /** Values shown without a remove button. */
  locked?: readonly string[];
}) {
  const t = useT();
  const [text, setText] = useState("");
  const add = () => {
    const parts = text
      .split(",")
      .map((s) => s.trim())
      .filter((s) => s && !value.includes(s));
    if (parts.length) onChange([...value, ...new Set(parts)].slice(0, max));
    setText("");
  };
  return (
    <div className="flex flex-col gap-2">
      {value.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {value.map((v) => (
            <li
              key={v}
              className="inline-flex h-7 items-center gap-1 rounded-md border border-border bg-surface-raised pr-0.5 pl-2.5 font-mono text-callout text-fg"
            >
              <span className="max-w-64 truncate">{v}</span>
              {locked.includes(v) ? (
                <span className="w-2" />
              ) : (
                <Button
                  variant="ghost"
                  size="sm"
                  icon="close"
                  aria-label={t("common.remove")}
                  onClick={() => onChange(value.filter((x) => x !== v))}
                  className="size-6"
                />
              )}
            </li>
          ))}
        </ul>
      )}
      <Input
        size="sm"
        value={text}
        aria-label={ariaLabel}
        placeholder={placeholder}
        onChange={(e) => setText(e.target.value)}
        onBlur={add}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === ",") {
            e.preventDefault();
            add();
          }
        }}
      />
    </div>
  );
}

/** The search params of a list with filters: q and each named filter. */
export function filterSearch<K extends string>(keys: readonly K[]) {
  return (search: Record<string, unknown>): { q?: string } & Partial<Record<K, string>> => {
    const out: Record<string, string> = {};
    for (const k of ["q", ...keys]) {
      const v = search[k];
      if (typeof v === "string" && v) out[k] = v;
    }
    return out as { q?: string } & Partial<Record<K, string>>;
  };
}

/** The value of a filter of the page's URL. */
export function useFilter(key: string): string {
  const search = useSearch({ strict: false }) as Record<string, string | undefined>;
  return search[key] ?? "";
}

/** A select writing a filter to the page's URL; the empty value clears it. */
export function FilterSelect({
  name,
  options,
  allLabel,
  label,
}: {
  name: string;
  options: readonly Option[];
  allLabel: string;
  label: string;
}) {
  const navigate = useNavigate();
  const value = useFilter(name);
  return (
    <div className="w-full sm:w-48">
      <Select
        size="sm"
        aria-label={label}
        options={[{ value: "all", label: allLabel }, ...options]}
        value={value || "all"}
        onValueChange={(v) =>
          void navigate({
            to: ".",
            search: ((s: Record<string, unknown>) => ({ ...s, [name]: v === "all" ? undefined : v })) as never,
            replace: true,
          })
        }
      />
    </div>
  );
}

/** A value shown when it is set, a dash otherwise. */
export function orDash(v: ReactNode): ReactNode {
  return v === undefined || v === null || v === "" ? <span className="text-fg-subtle">—</span> : v;
}

/** A yes or no. */
export function YesNo({ value }: { value: boolean }) {
  const t = useT();
  return value ? <Badge tone="success">{t("common.yes")}</Badge> : <Badge>{t("common.no")}</Badge>;
}

const logRows = (r: ListActivityLogsResponse) => r.activityLogs;

const sourceKeys: Record<ActivitySource, "plans.activity.api" | "plans.activity.dashboard" | "plans.activity.system"> =
  {
    [ActivitySource.UNSPECIFIED]: "plans.activity.system",
    [ActivitySource.API]: "plans.activity.api",
    [ActivitySource.DASHBOARD]: "plans.activity.dashboard",
    [ActivitySource.SYSTEM]: "plans.activity.system",
  };

/** The activity log of one object: who changed what, newest first. */
export function ActivityLogs({ resourceType, resourceId }: { resourceType: string; resourceId: string }) {
  const t = useT();
  const org = useOrg();
  const allowed = org.can("audit_logs:read");
  const filter = `resource_type = "${resourceType}" AND resource_id = "${resourceId}"`;
  const list = useList(LogService.method.listActivityLogs, { filter }, logRows, { enabled: allowed });
  const [open, setOpen] = useState<ActivityLog | null>(null);
  const col = columnsOf<ActivityLog>();
  const columns = useMemo(
    () => [
      col.accessor("activityType", {
        header: t("plans.activity.type"),
        cell: (c) => <Code>{c.getValue()}</Code>,
      }),
      col.display({
        id: "by",
        header: t("plans.activity.by"),
        meta: { truncate: true },
        cell: ({ row: { original: l } }) => (
          <span className="flex items-center gap-2">
            <Badge>{t(sourceKeys[l.activitySource])}</Badge>
            <span className="truncate text-fg-muted">{l.userEmail || l.apiKeyId}</span>
          </span>
        ),
      }),
      col.accessor((l) => dateOf(l.loggedAt), {
        id: "loggedAt",
        header: t("plans.activity.at"),
        meta: { width: "11rem", align: "end" },
        cell: (c) => <DateTime value={c.getValue()} time />,
      }),
    ],
    [col, t],
  );
  if (!allowed) {
    return (
      <EmptyState compact icon="lock" title={t("common.forbidden")} description={t("plans.activity.forbiddenHint")} />
    );
  }
  return (
    <>
      {list.isError ? (
        <QueryError className="mx-0" error={list.error} retry={() => list.refetch()} />
      ) : (
        <DataTable
          aria-label={t("plans.activity.title")}
          columns={columns}
          getRowId={(l) => l.activityId}
          onRowClick={setOpen}
          empty={
            <EmptyState
              compact
              icon="logs"
              title={t("plans.activity.emptyTitle")}
              description={t("plans.activity.emptyHint")}
            />
          }
          {...list.table}
        />
      )}
      <Sheet
        open={!!open}
        onOpenChange={(o) => !o && setOpen(null)}
        title={open?.activityType ?? ""}
        description={open && <DateTime value={dateOf(open.loggedAt)} time />}
      >
        {open && (
          <div className="flex flex-col gap-5">
            <DescriptionList
              items={[
                { label: t("plans.activity.source"), value: t(sourceKeys[open.activitySource]) },
                { label: t("plans.activity.by"), value: open.userEmail || open.apiKeyId || undefined },
                { label: t("common.id"), value: <span className="font-mono">{open.resourceId}</span> },
              ]}
            />
            {open.activityObjectChanges && Object.keys(open.activityObjectChanges).length > 0 && (
              <div className="flex flex-col gap-2">
                <h3 className="text-headline text-fg">{t("plans.activity.changes")}</h3>
                <ul className="flex flex-col divide-y divide-divider rounded-md border border-border">
                  {Object.entries(open.activityObjectChanges).map(([field, change]) => {
                    const [before, after] = Array.isArray(change) ? change : [undefined, change];
                    return (
                      <li key={field} className="flex flex-col gap-1 px-3 py-2">
                        <span className="font-mono text-caption text-fg-muted">{field}</span>
                        <span className="flex flex-wrap items-center gap-2 font-mono text-callout">
                          <span className="text-fg-subtle line-through">{JSON.stringify(before ?? null)}</span>
                          <span className="text-fg">{JSON.stringify(after ?? null)}</span>
                        </span>
                      </li>
                    );
                  })}
                </ul>
              </div>
            )}
            {open.activityObject && (
              <pre className="max-h-96 overflow-auto rounded-md bg-fill p-3 font-mono text-caption text-fg">
                {JSON.stringify(open.activityObject, null, 2)}
              </pre>
            )}
          </div>
        )}
      </Sheet>
    </>
  );
}

/**
 * A sheet holding one form: submit, a button given form={id}, submits it;
 * the footer holds cancel and submit.
 */
export function FormSheet({
  id,
  title,
  description,
  onClose,
  onSubmit,
  submit,
  width,
  children,
}: {
  id: string;
  title: ReactNode;
  description?: ReactNode;
  onClose: () => void;
  onSubmit: () => void;
  submit: ReactNode;
  width?: "md" | "lg";
  children: ReactNode;
}) {
  return (
    <Sheet
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      description={description}
      width={width}
      footer={
        <>
          <DialogClose />
          {submit}
        </>
      }
    >
      <form
        id={id}
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          onSubmit();
        }}
      >
        {children}
      </form>
    </Sheet>
  );
}

/** A row's menu of actions in a table cell: clicks in it do not reach the row. */
export function RowMenu({ items }: { items: readonly (MenuEntry | false | null | undefined)[] }) {
  const t = useT();
  const shown = items.filter((i): i is MenuEntry => !!i);
  if (!shown.some((i) => i !== "separator")) return null;
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: stops the row's click.
    <span onClick={(e) => e.stopPropagation()} className="inline-flex">
      <Menu trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />} items={shown} />
    </span>
  );
}
