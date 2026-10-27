// The dialogs of an invoice's actions: its payment status, its metadata,
// resending it and adjusting a fee of a draft.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { PaymentStatus } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import {
  type Fee,
  FeeAdjustmentMode,
  FeeService,
  type Invoice,
  InvoiceService,
} from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Button } from "@tanvo/ui/button";
import { Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { Input, Textarea } from "@tanvo/ui/input";
import { Select } from "@tanvo/ui/select";
import { toast } from "@tanvo/ui/toast";
import { useEffect, useState } from "react";
import { enumKey } from "~/lib/proto.ts";
import { paymentStatusKey } from "./-lib.tsx";

const decimal = /^\d+(\.\d+)?$/;

/** Changes the payment status of a manually paid invoice. */
export function PaymentStatusDialog({
  invoice,
  open,
  onOpenChange,
}: {
  invoice: Invoice;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [value, setValue] = useState(invoice.paymentStatus);
  useEffect(() => {
    if (open) setValue(invoice.paymentStatus);
  }, [open, invoice.paymentStatus]);
  const update = useMutation(InvoiceService.method.updateInvoice);
  const options = [PaymentStatus.PENDING, PaymentStatus.SUCCEEDED, PaymentStatus.FAILED].map((v) => ({
    value: enumKey(PaymentStatus, v),
    label: t(paymentStatusKey(v)),
  }));
  const save = async () => {
    await update.mutateAsync({
      invoice: { id: invoice.id, paymentStatus: value },
      updateMask: { paths: ["payment_status"] },
    });
    await queryClient.invalidateQueries();
    toast(t("invoices.paymentStatusUpdated"), { type: "success" });
    onOpenChange(false);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={t("invoices.updatePaymentStatus")}
      description={t("invoices.updatePaymentStatusHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" loading={update.isPending} onClick={save}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <Field label={t("invoices.paymentStatus")}>
        <Select
          options={options}
          value={enumKey(PaymentStatus, value)}
          onValueChange={(v) => setValue(PaymentStatus[v.toUpperCase() as keyof typeof PaymentStatus])}
        />
      </Field>
    </Dialog>
  );
}

type Pair = { key: string; value: string };

/** Edits the metadata of an invoice: at most 5 pairs. */
export function MetadataDialog({
  invoice,
  open,
  onOpenChange,
}: {
  invoice: Invoice;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [pairs, setPairs] = useState<Pair[]>([]);
  useEffect(() => {
    if (open) setPairs(invoice.metadata.map((m) => ({ key: m.key, value: m.value })));
  }, [open, invoice.metadata]);
  const update = useMutation(InvoiceService.method.updateInvoice);
  const set = (i: number, patch: Partial<Pair>) => setPairs((p) => p.map((x, j) => (j === i ? { ...x, ...patch } : x)));
  const save = async () => {
    await update.mutateAsync({
      invoice: {
        id: invoice.id,
        metadata: pairs.filter((p) => p.key.trim()).map((p) => ({ key: p.key.trim(), value: p.value })),
      },
      updateMask: { paths: ["metadata"] },
    });
    await queryClient.invalidateQueries();
    toast(t("invoices.metadataSaved"), { type: "success" });
    onOpenChange(false);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("invoices.editMetadata")}
      description={t("invoices.editMetadataHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" loading={update.isPending} onClick={save}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-2">
        {pairs.map((p, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: pairs are positional
          <div key={i} className="grid grid-cols-[1fr_1fr_auto] items-center gap-2">
            <Input
              size="sm"
              aria-label={t("common.key")}
              placeholder={t("common.key")}
              value={p.key}
              maxLength={20}
              onChange={(e) => set(i, { key: e.target.value })}
            />
            <Input
              size="sm"
              aria-label={t("common.value")}
              placeholder={t("common.value")}
              value={p.value}
              maxLength={140}
              onChange={(e) => set(i, { value: e.target.value })}
            />
            <Button
              variant="ghost"
              size="sm"
              icon="delete"
              aria-label={t("common.remove")}
              onClick={() => setPairs((x) => x.filter((_, j) => j !== i))}
            />
          </div>
        ))}
        {pairs.length < 5 && (
          <div>
            <Button
              variant="secondary"
              size="sm"
              icon="add"
              onClick={() => setPairs((x) => [...x, { key: "", value: "" }])}
            >
              {t("common.add")}
            </Button>
          </div>
        )}
      </div>
    </Dialog>
  );
}

const emails = (s: string) =>
  s
    .split(/[,;\s]+/)
    .map((x) => x.trim())
    .filter(Boolean);

/** Sends a document's email again, to its customer or other recipients. */
export function ResendDialog({
  open,
  onOpenChange,
  title,
  onSend,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  onSend: (r: { to: string[]; cc: string[]; bcc: string[] }) => Promise<unknown>;
}) {
  const t = useT();
  const [to, setTo] = useState("");
  const [cc, setCc] = useState("");
  const [bcc, setBcc] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (open) {
      setTo("");
      setCc("");
      setBcc("");
    }
  }, [open]);
  const send = async () => {
    setBusy(true);
    try {
      await onSend({ to: emails(to), cc: emails(cc), bcc: emails(bcc) });
      toast(t("invoices.emailSent"), { type: "success" });
      onOpenChange(false);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={t("invoices.resendHint")}
      footer={
        <>
          <DialogClose />
          <Button variant="primary" icon="send" loading={busy} onClick={send}>
            {t("invoices.send")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label={t("invoices.to")} description={t("invoices.toHint")} optional>
          <Input value={to} onChange={(e) => setTo(e.target.value)} type="email" />
        </Field>
        <Field label={t("invoices.cc")} optional>
          <Input value={cc} onChange={(e) => setCc(e.target.value)} type="email" />
        </Field>
        <Field label={t("invoices.bcc")} optional>
          <Input value={bcc} onChange={(e) => setBcc(e.target.value)} type="email" />
        </Field>
      </div>
    </Dialog>
  );
}

type Mode = "displayName" | "units" | "unitsAndUnitPrice";

/** Adjusts a fee of a draft invoice: its name, its units or its units and unit price. */
export function AdjustFeeDialog({
  invoiceId,
  fee,
  currency,
  onOpenChange,
}: {
  invoiceId: string;
  fee: Fee | undefined;
  currency: string;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<Mode>("units");
  const [name, setName] = useState("");
  const [units, setUnits] = useState("");
  const [unitAmount, setUnitAmount] = useState("");
  useEffect(() => {
    if (fee) {
      setMode("units");
      setName(fee.invoiceDisplayName);
      setUnits(fee.units);
      setUnitAmount(fee.unitAmount);
    }
  }, [fee]);
  const adjust = useMutation(FeeService.method.adjustFee);
  const reset = useMutation(FeeService.method.deleteFeeAdjustment);
  const valid =
    mode === "displayName" ? !!name.trim() : decimal.test(units) && (mode === "units" || decimal.test(unitAmount));
  const done = async (message: string) => {
    await queryClient.invalidateQueries();
    toast(message, { type: "success" });
    onOpenChange(false);
  };
  const save = async () => {
    if (!fee) return;
    await adjust.mutateAsync({
      invoiceId,
      feeId: fee.id,
      mode:
        mode === "displayName"
          ? FeeAdjustmentMode.DISPLAY_NAME
          : mode === "units"
            ? FeeAdjustmentMode.UNITS
            : FeeAdjustmentMode.UNITS_AND_UNIT_PRICE,
      invoiceDisplayName: name.trim() || undefined,
      units: mode === "displayName" ? undefined : units,
      unitAmount: mode === "unitsAndUnitPrice" ? unitAmount : undefined,
    });
    await done(t("invoices.feeAdjusted"));
  };
  return (
    <Dialog
      open={!!fee}
      onOpenChange={onOpenChange}
      title={t("invoices.adjustFee")}
      description={t("invoices.adjustFeeHint")}
      footer={
        <>
          {fee?.adjusted && (
            <Button
              variant="ghost"
              loading={reset.isPending}
              onClick={async () => {
                await reset.mutateAsync({ feeId: fee.id });
                await done(t("invoices.adjustmentRemoved"));
              }}
            >
              {t("invoices.removeAdjustment")}
            </Button>
          )}
          <DialogClose />
          <Button variant="primary" disabled={!valid} loading={adjust.isPending} onClick={save}>
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label={t("invoices.adjustmentMode")}>
          <Select<Mode>
            options={[
              { value: "displayName", label: t("invoices.adjust.displayName") },
              { value: "units", label: t("invoices.adjust.units") },
              { value: "unitsAndUnitPrice", label: t("invoices.adjust.unitsAndUnitPrice") },
            ]}
            value={mode}
            onValueChange={setMode}
          />
        </Field>
        <Field label={t("invoices.lineName")} optional={mode !== "displayName"}>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />
        </Field>
        {mode !== "displayName" && (
          <Field label={t("invoices.units")}>
            <Input value={units} onChange={(e) => setUnits(e.target.value)} inputMode="decimal" mono />
          </Field>
        )}
        {mode === "unitsAndUnitPrice" && (
          <Field label={t("invoices.unitPrice")}>
            <Input
              value={unitAmount}
              onChange={(e) => setUnitAmount(e.target.value)}
              inputMode="decimal"
              suffix={currency}
              mono
            />
          </Field>
        )}
      </div>
    </Dialog>
  );
}

/** A dialog asking for a free text, such as a reason. */
export function TextDialog({
  open,
  onOpenChange,
  title,
  description,
  label,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  label: string;
  onSubmit: (text: string) => Promise<unknown>;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      footer={
        <>
          <DialogClose />
          <Button
            variant="primary"
            loading={busy}
            disabled={!text.trim()}
            onClick={async () => {
              setBusy(true);
              try {
                await onSubmit(text.trim());
                onOpenChange(false);
              } finally {
                setBusy(false);
              }
            }}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <Field label={label}>
        <Textarea value={text} onChange={(e) => setText(e.target.value)} />
      </Field>
    </Dialog>
  );
}
