// The actions on a customer, shared by its page's menu and the menu of its
// row in the customer list.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { type Customer, CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { customerName } from "./-lib.ts";

/**
 * The actions on a customer: items, its menu; and dialogs, what they open.
 * onDeleted runs after the customer was deleted.
 */
export function useCustomerActions(
  c: Customer,
  { onDeleted }: { onDeleted?: () => unknown } = {},
): { items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const customerId = c.id;
  const [deleting, setDeleting] = useState(false);
  const portal = useMutation(CustomerService.method.generatePortalUrl);
  const checkout = useMutation(CustomerService.method.generateCheckoutUrl);
  const del = useMutation(CustomerService.method.deleteCustomer);

  const copy = async (url: string, message: string) => {
    await navigator.clipboard.writeText(url);
    toast(message, { type: "success" });
  };
  const hasPayment = c.connections.some((x) => x.provider && x.isDefault);
  const items: MenuEntry[] = [
    ...(org.can("customers:update")
      ? [
          {
            label: t("customers.portalLink"),
            icon: "link" as const,
            onClick: async () =>
              copy((await portal.mutateAsync({ customerId })).portalUrl, t("customers.portalLinkCopied")),
          },
        ]
      : []),
    ...(hasPayment
      ? [
          {
            label: t("customers.checkoutLink"),
            icon: "payments" as const,
            onClick: async () =>
              copy((await checkout.mutateAsync({ customerId })).checkoutUrl, t("customers.checkoutLinkCopied")),
          },
        ]
      : []),
    ...(org.can("customers:delete")
      ? ([
          "separator",
          { label: t("common.delete"), icon: "delete", danger: true, onClick: () => setDeleting(true) },
        ] as MenuEntry[])
      : []),
  ];

  const dialogs = deleting && (
    <Confirm
      open={deleting}
      onOpenChange={setDeleting}
      danger
      title={t("customers.deleteTitle", { name: customerName(c) })}
      description={t("customers.deleteHint")}
      confirmLabel={t("common.delete")}
      onConfirm={async () => {
        await del.mutateAsync({ customerId });
        toast(t("customers.deleted"), { type: "success" });
        if (onDeleted) await onDeleted();
        await queryClient.invalidateQueries();
      }}
    />
  );
  return { items, dialogs };
}

/** The menu of a customer's row: edit, then the customer's actions. */
export function CustomerRowMenu({ customer }: { customer: Customer }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const a = useCustomerActions(customer);
  const edit: MenuEntry[] = org.can("customers:update")
    ? [
        {
          label: t("common.edit"),
          icon: "edit",
          onClick: () =>
            navigate({ to: "/o/$org/customers/$customerId/edit", params: { org: org.id, customerId: customer.id } }),
        },
        "separator",
      ]
    : [];
  return <RowMenu items={[...edit, ...a.items]}>{a.dialogs}</RowMenu>;
}
