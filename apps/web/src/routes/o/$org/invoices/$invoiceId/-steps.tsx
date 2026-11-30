// The state of an invoice's external steps (taxes, PDF, syncs, payment)
// after their last attempt, with a retry for the failed ones.
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import {
  type Invoice,
  InvoiceService,
  InvoiceStatus,
  type InvoiceStep,
  InvoiceStepKind,
  InvoiceStepStatus,
} from "@tanvo/proto/tanvo/invoice/v1/invoice_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";

const kindKeys = {
  [InvoiceStepKind.TAX]: "invoices.step.tax",
  [InvoiceStepKind.RENDERING]: "invoices.step.rendering",
  [InvoiceStepKind.ACCOUNTING_SYNC]: "invoices.step.accountingSync",
  [InvoiceStepKind.CRM_SYNC]: "invoices.step.crmSync",
  [InvoiceStepKind.PAYMENT]: "invoices.step.payment",
} as const;

const statuses = {
  [InvoiceStepStatus.SUCCEEDED]: { key: "invoices.stepStatus.succeeded", tone: "success" },
  [InvoiceStepStatus.RETRYING]: { key: "invoices.stepStatus.retrying", tone: "warning" },
  [InvoiceStepStatus.FAILED]: { key: "invoices.stepStatus.failed", tone: "danger" },
} as const satisfies Record<number, { key: string; tone: Tone }>;

/** The retry of a failed step, or undefined when the invoice offers none. */
function useRetry(inv: Invoice) {
  const queryClient = useQueryClient();
  const t = useT();
  const retry = useMutation(InvoiceService.method.retryInvoice);
  const retryPayment = useMutation(InvoiceService.method.retryInvoicePayment);
  const retrySync = useMutation(InvoiceService.method.retryInvoiceSync);
  const download = useMutation(InvoiceService.method.downloadInvoice);
  const invoiceId = inv.id;
  const finalized = inv.status === InvoiceStatus.FINALIZED;
  const run = (f: () => Promise<unknown>) => async () => {
    await f();
    await queryClient.invalidateQueries();
    toast(t("invoices.stepRetried"), { type: "success" });
  };
  const pending = retry.isPending || retryPayment.isPending || retrySync.isPending || download.isPending;
  const of = (kind: InvoiceStepKind) => {
    switch (kind) {
      case InvoiceStepKind.TAX:
        return inv.status === InvoiceStatus.FAILED ? run(() => retry.mutateAsync({ invoiceId })) : undefined;
      case InvoiceStepKind.RENDERING:
        return finalized ? run(() => download.mutateAsync({ invoiceId })) : undefined;
      case InvoiceStepKind.ACCOUNTING_SYNC:
      case InvoiceStepKind.CRM_SYNC:
        return finalized ? run(() => retrySync.mutateAsync({ invoiceId })) : undefined;
      case InvoiceStepKind.PAYMENT:
        return finalized ? run(() => retryPayment.mutateAsync({ invoiceId })) : undefined;
      default:
        return undefined;
    }
  };
  return { of, pending };
}

function StepRow({ step, onRetry, pending }: { step: InvoiceStep; onRetry?: () => void; pending: boolean }) {
  const t = useT();
  const f = useFormat();
  const status = statuses[step.status as keyof typeof statuses];
  const name = t(kindKeys[step.kind as keyof typeof kindKeys] ?? "invoices.error.other");
  const at = dateOf(step.updatedAt);
  return (
    <li className="flex items-start gap-3 py-2">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="text-callout font-medium">{name}</span>
          {status && (
            <Badge tone={status.tone} dot>
              {t(status.key)}
            </Badge>
          )}
        </div>
        {at && (
          <p className="text-caption text-fg-muted">
            {t("invoices.stepAttempt", { attempt: step.attempt, date: f.dateTime(at) })}
          </p>
        )}
        {step.error && <p className="text-caption break-words text-danger-fg">{step.error}</p>}
      </div>
      {onRetry && step.status !== InvoiceStepStatus.SUCCEEDED && (
        <Button
          size="sm"
          variant="ghost"
          icon="refresh"
          aria-label={t("invoices.retryStep", { step: name })}
          title={t("invoices.retryStep", { step: name })}
          loading={pending}
          onClick={onRetry}
        />
      )}
    </li>
  );
}

/** The invoice's processing steps; nothing while none ran. */
export function InvoiceSteps({ invoice }: { invoice: Invoice }) {
  const t = useT();
  const org = useOrg();
  const { data } = useQuery(InvoiceService.method.listInvoiceSteps, { invoiceId: invoice.id });
  const retry = useRetry(invoice);
  const steps = data?.steps ?? [];
  if (!steps.length) return null;
  const canRetry = org.can("invoices:update");
  return (
    <Section title={t("invoices.steps")}>
      <Card>
        <ul className="divide-y divide-border">
          {steps.map((s) => (
            <StepRow key={s.kind} step={s} onRetry={canRetry ? retry.of(s.kind) : undefined} pending={retry.pending} />
          ))}
        </ul>
      </Card>
    </Section>
  );
}
