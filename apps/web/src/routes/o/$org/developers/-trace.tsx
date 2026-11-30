// Why an event is or is not billed, and its deletion while no invoice
// bills it (a Tanvo addition).
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { type Event, EventBilling, EventNotBillableReason, EventService } from "@tanvo/proto/tanvo/event/v1/event_pb";
import { Badge, type Tone } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section } from "@tanvo/ui/card";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { useOrg } from "~/lib/org.tsx";

const billings = {
  [EventBilling.BILLED]: { key: "developers.billing.billed", hint: "developers.billingHint.billed", tone: "success" },
  [EventBilling.DRAFT]: { key: "developers.billing.draft", hint: "developers.billingHint.draft", tone: "info" },
  [EventBilling.PENDING]: { key: "developers.billing.pending", hint: "developers.billingHint.pending", tone: "accent" },
  [EventBilling.NOT_BILLABLE]: { key: "developers.billing.notBillable", hint: "", tone: "warning" },
} as const satisfies Record<number, { key: string; hint: string; tone: Tone }>;

const reasons = {
  [EventNotBillableReason.METRIC_NOT_FOUND]: "developers.notBillable.metricNotFound",
  [EventNotBillableReason.MISSING_PROPERTY]: "developers.notBillable.missingProperty",
  [EventNotBillableReason.SUBSCRIPTION_NOT_FOUND]: "developers.notBillable.subscriptionNotFound",
  [EventNotBillableReason.OUTSIDE_SUBSCRIPTION]: "developers.notBillable.outsideSubscription",
  [EventNotBillableReason.NO_CHARGE]: "developers.notBillable.noCharge",
} as const;

/** The billing of event e and, for those who may, its deletion; onDeleted runs after it. */
export function EventTrace({ event: e, onDeleted }: { event: Event; onDeleted: () => void }) {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const [deleting, setDeleting] = useState(false);
  const keys = { transactionId: e.transactionId, externalSubscriptionId: e.externalSubscriptionId };
  const { data } = useQuery(EventService.method.traceEvent, keys);
  const del = useMutation(EventService.method.deleteEvent);
  const trace = data?.trace;
  const billing = trace && billings[trace.billing as keyof typeof billings];
  const reason = trace && reasons[trace.reason as keyof typeof reasons];
  const canDelete =
    org.can("events:delete") && !!e.externalSubscriptionId && !!trace && trace.billing !== EventBilling.BILLED;
  return (
    <Section
      title={t("developers.billing")}
      actions={
        canDelete && (
          <Button size="sm" variant="ghost" icon="delete" onClick={() => setDeleting(true)}>
            {t("developers.deleteEvent")}
          </Button>
        )
      }
    >
      <Card>
        {billing ? (
          <div className="flex flex-col gap-2">
            <div>
              <Badge tone={billing.tone} dot>
                {t(billing.key)}
              </Badge>
            </div>
            <p className="text-callout text-fg-muted">{reason ? t(reason) : billing.hint && t(billing.hint)}</p>
            {trace.invoiceId && (
              <Link
                className="text-callout text-accent-fg hover:underline"
                to="/o/$org/invoices/$invoiceId"
                params={{ org: org.id, invoiceId: trace.invoiceId }}
              >
                {t("developers.viewInvoice")}
              </Link>
            )}
          </div>
        ) : (
          <p className="text-callout text-fg-muted">{t("common.loading")}</p>
        )}
      </Card>
      <Confirm
        open={deleting}
        onOpenChange={setDeleting}
        danger
        title={t("developers.deleteEventTitle")}
        description={t("developers.deleteEventHint")}
        confirmLabel={t("common.delete")}
        onConfirm={async () => {
          await del.mutateAsync(keys);
          await queryClient.invalidateQueries();
          toast(t("developers.eventDeleted"), { type: "success" });
          onDeleted();
        }}
      />
    </Section>
  );
}
