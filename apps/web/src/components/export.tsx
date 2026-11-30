// The CSV export of the invoice and credit note lists.
import { useMutation } from "@connectrpc/connect-query";
import { DataExportFormat, DataExportService } from "@tanvo/proto/tanvo/export/v1/export_pb";
import { Button } from "@tanvo/ui/button";
import { RadioGroup } from "@tanvo/ui/checkbox";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { type MessageKey, useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { useOrg } from "~/lib/org.tsx";

/** The lists that can be exported, each with a simple and a detailed export. */
export type ExportKind = "invoices" | "creditNotes";

const types = {
  invoices: [
    { value: "invoices", label: "common.exportInvoices", hint: "common.exportInvoicesHint" },
    { value: "invoiceFees", label: "common.exportInvoiceFees", hint: "common.exportInvoiceFeesHint" },
  ],
  creditNotes: [
    { value: "creditNotes", label: "common.exportCreditNotes", hint: "common.exportCreditNotesHint" },
    { value: "creditNoteItems", label: "common.exportCreditNoteItems", hint: "common.exportCreditNoteItemsHint" },
  ],
} as const satisfies Record<ExportKind, readonly { value: string; label: MessageKey; hint: MessageKey }[]>;

type ExportType = (typeof types)[ExportKind][number]["value"];

const permissions: Record<ExportKind, string> = { invoices: "invoices:export", creditNotes: "credit_notes:export" };

/**
 * A button exporting a list, with its filter and search, to a CSV file
 * emailed to the member; nothing when the member may not export it.
 */
export function ExportButton({ kind, filter, search }: { kind: ExportKind; filter: string; search?: string }) {
  const t = useT();
  const org = useOrg();
  const [open, setOpen] = useState(false);
  if (!org.can(permissions[kind])) return null;
  return (
    <>
      <Button icon="download" onClick={() => setOpen(true)}>
        {t("common.export")}
      </Button>
      {open && <ExportDialog kind={kind} filter={filter} search={search} onClose={() => setOpen(false)} />}
    </>
  );
}

function ExportDialog({
  kind,
  filter,
  search,
  onClose,
}: {
  kind: ExportKind;
  filter: string;
  search?: string;
  onClose: () => void;
}) {
  const t = useT();
  const org = useOrg();
  const errors = useServerErrors();
  const [type, setType] = useState<ExportType>(types[kind][0].value);
  const opts = { meta: { silent: true } };
  const mutations = {
    invoices: useMutation(DataExportService.method.exportInvoices, opts),
    invoiceFees: useMutation(DataExportService.method.exportInvoiceFees, opts),
    creditNotes: useMutation(DataExportService.method.exportCreditNotes, opts),
    creditNoteItems: useMutation(DataExportService.method.exportCreditNoteItems, opts),
  };
  const m = mutations[type];
  return (
    <Dialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t("common.exportTitle")}
      description={t("common.exportHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={m.isPending}
            onClick={async () => {
              try {
                await m.mutateAsync({ format: DataExportFormat.CSV, filter, search: search ?? "" });
                toast(t("common.exportStarted"), { type: "success" });
                onClose();
              } catch (err) {
                errors.capture(err);
              }
            }}
          >
            {t("common.exportGenerate")}
          </Button>
        </>
      }
    >
      <ServerErrors value={errors.value}>
        <div className="flex flex-col gap-4">
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-body">
            <dt className="text-fg-muted">{t("common.exportRecipient")}</dt>
            <dd className="min-w-0 truncate text-fg">{org.user?.email}</dd>
            <dt className="text-fg-muted">{t("common.exportExpiry")}</dt>
            <dd className="text-fg">{t("common.exportExpiresIn")}</dd>
          </dl>
          <Field label={t("common.exportType")} description={(filter || search) && t("common.exportFilters")}>
            <RadioGroup
              aria-label={t("common.exportType")}
              value={type}
              onValueChange={setType}
              options={types[kind].map((o) => ({ value: o.value, label: t(o.label), description: t(o.hint) }))}
            />
          </Field>
        </div>
      </ServerErrors>
    </Dialog>
  );
}
