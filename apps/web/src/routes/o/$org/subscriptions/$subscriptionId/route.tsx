import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet } from "@tanstack/react-router";
import { UsageAttributionService } from "@tanvo/proto/tanvo/attribution/v1/attribution_pb";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import {
  SubscriptionService,
  SubscriptionStatus,
  type TerminationCreditNote,
  TerminationInvoice,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Switch } from "@tanvo/ui/checkbox";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { InTimeZone, useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { Breadcrumbs, PageHeader } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { LinkTabs } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { CustomerName } from "../../invoices/-lib.tsx";
import { TerminationCreditNoteSelect } from "../-form.tsx";
import { SubscriptionStatusBadge, subscriptionName } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/subscriptions/$subscriptionId")({
  // The customer too, whose time zone the subscription's dates are in.
  loader: async ({ context, params }) => {
    const { subscription } = await ensure(context.queryClient, params.org, SubscriptionService.method.getSubscription, {
      subscriptionId: params.subscriptionId,
    });
    await ensure(context.queryClient, params.org, CustomerService.method.getCustomer, {
      customerId: subscription?.customerId ?? "",
    });
  },
  component: SubscriptionLayout,
});

function TerminateDialog({
  subscriptionId,
  creditNote,
  invoice,
  open,
  onOpenChange,
}: {
  subscriptionId: string;
  creditNote: TerminationCreditNote;
  invoice: TerminationInvoice;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [cn, setCn] = useState(creditNote);
  const [inv, setInv] = useState(invoice !== TerminationInvoice.SKIP);
  const terminate = useMutation(SubscriptionService.method.terminateSubscription);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("subscriptions.terminateTitle")}
      description={t("subscriptions.terminateHint")}
      footer={
        <>
          <DialogClose />
          <Button
            variant="danger"
            loading={terminate.isPending}
            onClick={async () => {
              await terminate.mutateAsync({
                subscriptionId,
                onTerminationCreditNote: cn || undefined,
                onTerminationInvoice: inv ? TerminationInvoice.GENERATE : TerminationInvoice.SKIP,
              });
              await queryClient.invalidateQueries();
              toast(t("subscriptions.terminated"), { type: "success" });
              onOpenChange(false);
            }}
          >
            {t("subscriptions.terminate")}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field
          label={t("subscriptions.onTerminationCreditNote")}
          description={t("subscriptions.onTerminationCreditNoteHint")}
        >
          <TerminationCreditNoteSelect value={cn} onChange={setCn} />
        </Field>
        <Switch
          label={t("subscriptions.terminationInvoice")}
          description={t("subscriptions.terminationInvoiceHint")}
          checked={inv}
          onCheckedChange={setInv}
        />
      </div>
    </Dialog>
  );
}

function SubscriptionLayout() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { subscriptionId } = Route.useParams();
  const s = useSuspenseQuery(SubscriptionService.method.getSubscription, { subscriptionId }).data.subscription!;
  const customer = useSuspenseQuery(CustomerService.method.getCustomer, { customerId: s.customerId }).data.customer;
  const [open, setOpen] = useState<"terminate" | "cancel">();
  const cancel = useMutation(SubscriptionService.method.cancelSubscription);
  const params = { org: org.id, subscriptionId };
  const active = s.status === SubscriptionStatus.ACTIVE;
  const pending = s.status === SubscriptionStatus.PENDING || s.status === SubscriptionStatus.INCOMPLETE;
  const live = active || pending;
  const canUpdate = org.can("subscriptions:update");
  // The attribution tab shows once the organization has attribution types.
  const attributionTypes = useQuery(
    UsageAttributionService.method.listUsageAttributionTypes,
    { pageSize: 1 },
    { enabled: org.can("usage_attribution_types:read") },
  );
  const hasAttribution = (attributionTypes.data?.usageAttributionTypes.length ?? 0) > 0;

  const items: MenuEntry[] = [
    {
      label: t("subscriptions.copyId"),
      icon: "copy",
      onClick: async () => {
        await navigator.clipboard.writeText(s.id);
        toast(t("common.copied"), { type: "success" });
      },
    },
    ...(canUpdate && active
      ? ([
          "separator",
          { label: t("subscriptions.terminate"), icon: "close", danger: true, onClick: () => setOpen("terminate") },
        ] as MenuEntry[])
      : []),
    ...(canUpdate && pending
      ? ([
          "separator",
          { label: t("subscriptions.cancel"), icon: "close", danger: true, onClick: () => setOpen("cancel") },
        ] as MenuEntry[])
      : []),
  ];
  const name = subscriptionName(s);
  return (
    <InTimeZone timeZone={customer?.applicableTimezone}>
      <Main>
        <PageHeader
          breadcrumbs={
            <Breadcrumbs
              items={[
                <Link key="list" to="/o/$org/subscriptions" params={{ org: org.id }}>
                  {t("subscriptions.title")}
                </Link>,
                name,
              ]}
            />
          }
          title={name}
          badges={<SubscriptionStatusBadge s={s} />}
          description={
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <Link
                to="/o/$org/customers/$customerId"
                params={{ org: org.id, customerId: s.customerId }}
                className="text-accent-fg hover:underline"
              >
                <CustomerName id={s.customerId} />
              </Link>
              <CopyValue value={s.externalId} />
            </span>
          }
          actions={
            <>
              {canUpdate && live && (
                <ButtonLink to="/o/$org/subscriptions/$subscriptionId/edit" params={params} icon="edit">
                  {t("common.edit")}
                </ButtonLink>
              )}
              {canUpdate && active && (
                <ButtonLink to="/o/$org/subscriptions/$subscriptionId/change-plan" params={params} icon="plans">
                  {t("subscriptions.changePlan")}
                </ButtonLink>
              )}
              <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
            </>
          }
        />
        <LinkTabs
          tabs={[
            { to: "/o/$org/subscriptions/$subscriptionId", params, label: t("common.overview"), exact: true },
            {
              to: "/o/$org/subscriptions/$subscriptionId/usage",
              params,
              label: t("subscriptions.tabUsage"),
              hidden: !live || !org.can("customers:read"),
            },
            {
              to: "/o/$org/subscriptions/$subscriptionId/attribution",
              params,
              label: t("subscriptions.tabAttribution"),
              hidden: !hasAttribution || !org.can("attributed_usage:read"),
            },
            {
              to: "/o/$org/subscriptions/$subscriptionId/invoices",
              params,
              label: t("subscriptions.tabInvoices"),
              hidden: !org.can("invoices:read"),
            },
            { to: "/o/$org/subscriptions/$subscriptionId/alerts", params, label: t("subscriptions.tabAlerts") },
            {
              to: "/o/$org/subscriptions/$subscriptionId/entitlements",
              params,
              label: t("subscriptions.tabEntitlements"),
              hidden: !org.can("features:read"),
            },
          ]}
        />
        <Outlet />
        {open === "terminate" && (
          <TerminateDialog
            subscriptionId={subscriptionId}
            creditNote={s.onTerminationCreditNote}
            invoice={s.onTerminationInvoice}
            open
            onOpenChange={(o) => !o && setOpen(undefined)}
          />
        )}
        <Confirm
          open={open === "cancel"}
          onOpenChange={(o) => !o && setOpen(undefined)}
          danger
          title={t("subscriptions.cancelTitle")}
          description={t("subscriptions.cancelHint")}
          confirmLabel={t("subscriptions.cancel")}
          onConfirm={async () => {
            await cancel.mutateAsync({ subscriptionId });
            await queryClient.invalidateQueries();
            toast(t("subscriptions.canceled"), { type: "success" });
          }}
        />
      </Main>
    </InTimeZone>
  );
}
