// The actions on a subscription, shared by its page's menu and the menu of
// its row in the subscription tables.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import {
  type Subscription,
  SubscriptionService,
  SubscriptionStatus,
  type TerminationCreditNote,
  TerminationInvoice,
} from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { Switch } from "@tanvo/ui/checkbox";
import { Confirm, Dialog, DialogClose } from "@tanvo/ui/dialog";
import { Field } from "@tanvo/ui/field";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { TerminationCreditNoteSelect } from "./-form.tsx";

/** The state of a subscription its actions depend on. */
export function subscriptionState(s: Subscription) {
  const active = s.status === SubscriptionStatus.ACTIVE;
  const pending = s.status === SubscriptionStatus.PENDING || s.status === SubscriptionStatus.INCOMPLETE;
  return { active, pending, live: active || pending };
}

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

/**
 * The actions on a subscription: items, its menu; and dialogs, what they
 * open.
 */
export function useSubscriptionActions(s: Subscription): { items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const subscriptionId = s.id;
  const [open, setOpen] = useState<"terminate" | "cancel">();
  const cancel = useMutation(SubscriptionService.method.cancelSubscription);
  const { active, pending } = subscriptionState(s);
  const canUpdate = org.can("subscriptions:update");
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
  const dialogs = open && (
    <>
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
    </>
  );
  return { items, dialogs };
}

/** The menu of a subscription's row: edit and change plan, then the rest. */
export function SubscriptionRowMenu({ subscription: s }: { subscription: Subscription }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const a = useSubscriptionActions(s);
  const { active, live } = subscriptionState(s);
  const params = { org: org.id, subscriptionId: s.id };
  const primary: MenuEntry[] = org.can("subscriptions:update")
    ? [
        ...(live
          ? [
              {
                label: t("common.edit"),
                icon: "edit" as const,
                onClick: () => navigate({ to: "/o/$org/subscriptions/$subscriptionId/edit", params }),
              },
            ]
          : []),
        ...(active
          ? [
              {
                label: t("subscriptions.changePlan"),
                icon: "plans" as const,
                onClick: () => navigate({ to: "/o/$org/subscriptions/$subscriptionId/change-plan", params }),
              },
            ]
          : []),
        "separator",
      ]
    : [];
  return <RowMenu items={[...primary, ...a.items]}>{a.dialogs}</RowMenu>;
}
