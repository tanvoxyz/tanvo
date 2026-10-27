import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, Outlet, useNavigate } from "@tanstack/react-router";
import { ContractService } from "@tanvo/proto/tanvo/subscription/v1/contract_pb";
import { SubscriptionStatus } from "@tanvo/proto/tanvo/subscription/v1/subscription_pb";
import { Button } from "@tanvo/ui/button";
import { CopyValue } from "@tanvo/ui/copy";
import { Confirm } from "@tanvo/ui/dialog";
import { useT } from "@tanvo/ui/i18n";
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
import { type ClosedView, ContractStatusBadge, closedView, contractName, statusOf } from "../-lib.tsx";

type ContractSearch = { status?: ClosedView };

export const Route = createFileRoute("/o/$org/contracts/$externalId")({
  validateSearch: (s: Record<string, unknown>): ContractSearch => ({
    status: s.status === "terminated" || s.status === "canceled" ? s.status : undefined,
  }),
  loaderDeps: ({ search }) => ({ status: search.status }),
  loader: ({ context, params, deps }) =>
    ensure(context.queryClient, params.org, ContractService.method.getContract, {
      externalId: params.externalId,
      status: statusOf(deps.status),
    }),
  component: ContractLayout,
});

function ContractLayout() {
  const t = useT();
  const org = useOrg();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { externalId } = Route.useParams();
  const { status } = Route.useSearch();
  const c = useSuspenseQuery(ContractService.method.getContract, { externalId, status: statusOf(status) }).data
    .contract!;
  const [ending, setEnding] = useState(false);
  const terminate = useMutation(ContractService.method.terminateContract);
  const live = c.status === SubscriptionStatus.ACTIVE || c.status === SubscriptionStatus.PENDING;
  const pending = c.status === SubscriptionStatus.PENDING;
  const params = { org: org.id, externalId };
  const search = { status: closedView(c.status) };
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
  return (
    <Main>
      <PageHeader
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/contracts" params={{ org: org.id }}>
                {t("contracts.title")}
              </Link>,
              contractName(c),
            ]}
          />
        }
        title={contractName(c)}
        badges={<ContractStatusBadge status={c.status} />}
        description={
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link
              to="/o/$org/customers/$customerId"
              params={{ org: org.id, customerId: c.customerId }}
              className="hover:underline"
            >
              <CustomerName id={c.customerId} />
            </Link>
            <CopyValue value={c.externalId} />
          </span>
        }
        actions={
          <>
            {live && org.can("contracts:update") && (
              <ButtonLink to="/o/$org/contracts/$externalId/edit" params={params} icon="edit">
                {t("common.edit")}
              </ButtonLink>
            )}
            <Menu trigger={<Button icon="more" aria-label={t("common.more")} />} items={items} />
          </>
        }
      />
      <LinkTabs
        tabs={[
          { to: "/o/$org/contracts/$externalId", params, search, label: t("common.overview"), exact: true },
          {
            to: "/o/$org/contracts/$externalId/rate-cards",
            params,
            search,
            label: t("contracts.rateCards"),
            count: c.rateCardsCount,
          },
        ]}
      />
      <Outlet />
      <Confirm
        open={ending}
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
          const res = await terminate.mutateAsync({ externalId });
          await navigate({
            to: "/o/$org/contracts/$externalId",
            params,
            search: { status: closedView(res.contract?.status ?? SubscriptionStatus.UNSPECIFIED) },
          });
          await queryClient.invalidateQueries();
          toast(pending ? t("contracts.canceled") : t("contracts.terminated"), { type: "success" });
        }}
      />
    </Main>
  );
}
