// The actions on a contract, shared by its page's menu and the menu of its
// row in the contract tables.
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { type Contract, ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
import { type MenuEntry, RowMenu } from "@tanvo/ui/menu";
import { toast } from "@tanvo/ui/toast";
import { type ReactNode, useState } from "react";
import { useOrg } from "~/lib/org.tsx";
import { contractName } from "./-lib.tsx";

/** Whether a contract is still running or yet to start. */
export function contractLive(c: Contract) {
  return c.status === SubscriptionStatus.ACTIVE || c.status === SubscriptionStatus.PENDING;
}

/**
 * The actions on a contract: edit, the entry its row menu leads with (its
 * page shows a button); items, the rest; and dialogs, what they open.
 * onEnded runs after it was terminated or canceled, with its new status.
 */
export function useContractActions(
  c: Contract,
  { onEnded }: { onEnded?: (status: SubscriptionStatus) => unknown } = {},
): { edit: MenuEntry[]; items: MenuEntry[]; dialogs: ReactNode } {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const [ending, setEnding] = useState(false);
  const terminate = useMutation(ContractService.method.terminateContract);
  const live = contractLive(c);
  const pending = c.status === SubscriptionStatus.PENDING;
  const params = { org: org.id, externalId: c.externalId };
  const edit: MenuEntry[] =
    live && org.can("contracts:update")
      ? [
          {
            label: t("common.edit"),
            icon: "edit",
            render: <Link to="/o/$org/contracts/$externalId/edit" params={params} />,
          },
        ]
      : [];
  const items: MenuEntry[] = [
    {
      label: t("contracts.viewCustomer"),
      icon: "customer",
      render: <Link to="/o/$org/customers/$customerId" params={{ org: org.id, customerId: c.customerId }} />,
    },
    ...(live && org.can("contracts:terminate")
      ? ([
          "separator",
          {
            label: pending ? t("contracts.cancel") : t("contracts.terminate"),
            icon: "void",
            danger: true,
            onClick: () => setEnding(true),
          },
        ] as MenuEntry[])
      : []),
  ];
  const dialogs = ending && (
    <Confirm
      open
      onOpenChange={setEnding}
      danger
      title={
        pending
          ? t("contracts.cancelTitle", { name: contractName(c) })
          : t("contracts.terminateTitle", { name: contractName(c) })
      }
      description={pending ? t("contracts.cancelHint") : t("contracts.terminateHint")}
      confirmLabel={pending ? t("contracts.cancel") : t("contracts.terminate")}
      onConfirm={async () => {
        const res = await terminate.mutateAsync({ externalId: c.externalId });
        if (onEnded) await onEnded(res.contract?.status ?? SubscriptionStatus.UNSPECIFIED);
        await queryClient.invalidateQueries();
        toast(pending ? t("contracts.canceled") : t("contracts.terminated"), { type: "success" });
      }}
    />
  );
  return { edit, items, dialogs };
}

/** The menu of a contract's row: edit, view the customer, terminate. */
export function ContractRowMenu({ contract }: { contract: Contract }) {
  const a = useContractActions(contract);
  return <RowMenu items={[...a.edit, "separator", ...a.items]}>{a.dialogs}</RowMenu>;
}
