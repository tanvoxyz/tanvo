import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import {
  type ListWalletTransactionsResponse,
  RecurringMethod,
  RecurringRuleStatus,
  RecurringTrigger,
  SettlementStatus,
  TransactionType,
  WalletService,
  WalletStatus,
  type WalletTransaction,
} from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Badge } from "@tanvo/ui/badge";
import { Button } from "@tanvo/ui/button";
import { Card, Section, Stat } from "@tanvo/ui/card";
import { columnsOf, DataTable } from "@tanvo/ui/data-table";
import { Confirm } from "@tanvo/ui/dialog";
import { EmptyState } from "@tanvo/ui/empty";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Menu, type MenuEntry } from "@tanvo/ui/menu";
import { DateTime } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo, useState } from "react";
import { ButtonLink } from "~/components/link.tsx";
import { QueryError } from "~/components/page.tsx";
import { useList } from "~/lib/list.ts";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { feeTypeKey, MoneyOf } from "../../../invoices/-lib.tsx";
import { AlertsPanel } from "../../../subscriptions/-alerts.tsx";
import { intervalKey } from "../../../subscriptions/-lib.tsx";
import { settlementKey, settlementTone, sourceKey, transactionStatusKey, WalletStatusBadge } from "../-wallet.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId/wallets/$walletId")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, WalletService.method.getWallet, { walletId: params.walletId }),
  component: WalletDetail,
});

const txRows = (r: ListWalletTransactionsResponse) => r.walletTransactions;

function Transactions({ walletId, currency }: { walletId: string; currency: string }) {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const list = useList(WalletService.method.listWalletTransactions, { walletId }, txRows);
  const payUrl = useMutation(WalletService.method.generateWalletTransactionPaymentUrl);
  const col = columnsOf<WalletTransaction>();
  const columns = useMemo(
    () => [
      col.display({
        id: "tx",
        header: t("wallets.transaction"),
        cell: ({ row: { original: x } }) => (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-fg">
              {x.name || t(transactionStatusKey(x.transactionStatus))}
            </span>
            <span className="truncate text-caption text-fg-subtle">
              {t(transactionStatusKey(x.transactionStatus))} · {t(sourceKey(x.source))}
            </span>
          </span>
        ),
      }),
      col.display({
        id: "status",
        header: t("common.status"),
        meta: { width: "8rem" },
        cell: ({ row: { original: x } }) => (
          <Badge tone={settlementTone(x.status)} dot>
            {t(settlementKey(x.status))}
          </Badge>
        ),
      }),
      col.display({
        id: "date",
        header: t("common.createdAt"),
        meta: { width: "10rem" },
        cell: ({ row: { original: x } }) => <DateTime value={dateOf(x.createdAt)} time />,
      }),
      col.display({
        id: "credits",
        header: t("wallets.credits"),
        meta: { width: "8rem", align: "end" },
        cell: ({ row: { original: x } }) => (
          <span className="font-mono">
            {x.transactionType === TransactionType.OUTBOUND ? "−" : "+"}
            {f.number(x.creditAmount)}
          </span>
        ),
      }),
      col.display({
        id: "amount",
        header: t("common.amount"),
        meta: { width: "9rem", align: "end" },
        cell: ({ row: { original: x } }) => <MoneyOf m={x.amount} currency={currency} />,
      }),
      col.display({
        id: "actions",
        header: "",
        meta: { width: "3rem", align: "end" },
        cell: ({ row: { original: x } }) => {
          const items: MenuEntry[] = [
            ...(x.invoiceId
              ? [
                  {
                    label: t("wallets.viewInvoice"),
                    icon: "invoices" as const,
                    render: <Link to="/o/$org/invoices/$invoiceId" params={{ org: org.id, invoiceId: x.invoiceId }} />,
                  },
                ]
              : []),
            ...(x.status === SettlementStatus.PENDING && x.transactionType === TransactionType.INBOUND
              ? [
                  {
                    label: t("wallets.copyPaymentUrl"),
                    icon: "link" as const,
                    onClick: async () => {
                      const res = await payUrl.mutateAsync({ walletTransactionId: x.id });
                      await navigator.clipboard.writeText(res.paymentUrl);
                      toast(t("common.copied"), { type: "success" });
                    },
                  },
                ]
              : []),
          ];
          return items.length ? (
            <Menu
              trigger={<Button size="sm" variant="ghost" icon="more" aria-label={t("common.more")} />}
              items={items}
            />
          ) : null;
        },
      }),
    ],
    [col, t, f, currency, org.id, payUrl],
  );
  if (list.isError) return <QueryError error={list.error} retry={() => list.refetch()} />;
  return (
    <DataTable
      aria-label={t("wallets.transactions")}
      columns={columns}
      getRowId={(x) => x.id}
      empty={<EmptyState compact icon="wallets" title={t("wallets.noTransactions")} />}
      {...list.table}
    />
  );
}

function Rules({ walletId, canEdit }: { walletId: string; canEdit: boolean }) {
  const t = useT();
  const f = useFormat();
  const queryClient = useQueryClient();
  const q = useQuery(WalletService.method.listRecurringTransactionRules, { walletId });
  const terminate = useMutation(WalletService.method.terminateRecurringTransactionRule);
  const rules = (q.data?.recurringTransactionRules ?? []).filter((r) => r.status !== RecurringRuleStatus.TERMINATED);
  if (q.isPending || rules.length === 0) return null;
  return (
    <Section title={t("wallets.rules")}>
      <Card padded={false}>
        <ul className="divide-y divide-border text-callout">
          {rules.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
              <span className="flex flex-col">
                <span className="font-medium text-fg">
                  {r.trigger === RecurringTrigger.THRESHOLD
                    ? t("wallets.ruleThresholdSummary", { credits: f.number(r.thresholdCredits) })
                    : t("wallets.ruleIntervalSummary", { interval: t(intervalKey(r.interval)) })}
                </span>
                <span className="text-fg-muted">
                  {r.method === RecurringMethod.TARGET
                    ? t("wallets.ruleTargetSummary", { credits: f.number(r.targetOngoingBalance) })
                    : t("wallets.ruleFixedSummary", {
                        paid: f.number(r.paidCredits || "0"),
                        granted: f.number(r.grantedCredits || "0"),
                      })}
                </span>
              </span>
              {canEdit && (
                <Button
                  size="sm"
                  variant="ghost"
                  icon="stop"
                  loading={terminate.isPending}
                  onClick={async () => {
                    await terminate.mutateAsync({ walletId, ruleId: r.id });
                    await queryClient.invalidateQueries();
                    toast(t("wallets.ruleTerminated"), { type: "success" });
                  }}
                >
                  {t("wallets.terminateRule")}
                </Button>
              )}
            </li>
          ))}
        </ul>
      </Card>
    </Section>
  );
}

function WalletDetail() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const queryClient = useQueryClient();
  const { customerId, walletId } = Route.useParams();
  const w = useSuspenseQuery(WalletService.method.getWallet, { walletId }).data.wallet!;
  const [terminating, setTerminating] = useState(false);
  const terminate = useMutation(WalletService.method.terminateWallet);
  const active = w.status === WalletStatus.ACTIVE;
  const params = { org: org.id, customerId, walletId };
  const items: MenuEntry[] = [
    {
      label: t("wallets.copyId"),
      icon: "copy",
      onClick: async () => {
        await navigator.clipboard.writeText(w.id);
        toast(t("common.copied"), { type: "success" });
      },
    },
    ...(active && org.can("wallets:terminate")
      ? ([
          "separator",
          { label: t("wallets.terminate"), icon: "close", danger: true, onClick: () => setTerminating(true) },
        ] as MenuEntry[])
      : []),
  ];
  return (
    <div className="flex flex-col gap-6 px-6 py-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <Link
            to="/o/$org/customers/$customerId/wallets"
            params={{ org: org.id, customerId }}
            className="text-caption text-fg-muted hover:text-fg"
          >
            ← {t("wallets.title")}
          </Link>
          <h2 className="flex flex-wrap items-center gap-2 text-title text-fg">
            {w.name || w.code || t("wallets.wallet")}
            <WalletStatusBadge w={w} />
          </h2>
        </div>
        <div className="flex items-center gap-2">
          {active && org.can("wallets:update") && (
            <ButtonLink size="sm" icon="edit" to="/o/$org/customers/$customerId/wallets/$walletId/edit" params={params}>
              {t("common.edit")}
            </ButtonLink>
          )}
          {active && org.can("wallets:top_up") && (
            <ButtonLink
              size="sm"
              variant="primary"
              icon="add"
              to="/o/$org/customers/$customerId/wallets/$walletId/top-up"
              params={params}
            >
              {t("wallets.topUp")}
            </ButtonLink>
          )}
          <Menu trigger={<Button size="sm" icon="more" aria-label={t("common.more")} />} items={items} />
        </div>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat
          label={t("wallets.balance")}
          value={<MoneyOf m={w.balanceAmount} currency={w.currency} />}
          hint={t("wallets.creditsCount", { credits: f.number(w.creditsBalance || "0") })}
        />
        <Stat
          label={t("wallets.ongoingBalance")}
          value={<MoneyOf m={w.ongoingBalanceAmount} currency={w.currency} />}
          hint={t("wallets.creditsCount", { credits: f.number(w.creditsOngoingBalance || "0") })}
        />
        <Stat
          label={t("wallets.ongoingUsage")}
          value={<MoneyOf m={w.ongoingUsageBalanceAmount} currency={w.currency} />}
          hint={t("wallets.creditsCount", { credits: f.number(w.creditsOngoingUsageBalance || "0") })}
        />
        <Stat
          label={t("wallets.consumed")}
          value={<MoneyOf m={w.consumedAmount} currency={w.currency} />}
          hint={t("wallets.creditsCount", { credits: f.number(w.consumedCredits || "0") })}
        />
      </div>
      <div className="grid gap-6 lg:grid-cols-[1fr_20rem]">
        <div className="flex min-w-0 flex-col gap-6">
          <Section title={t("wallets.transactions")}>
            <Transactions walletId={walletId} currency={w.currency} />
          </Section>
          <Rules walletId={walletId} canEdit={active && org.can("wallets:update")} />
          <AlertsPanel o={{ walletId }} canEdit={active && org.can("wallets:update")} />
        </div>
        <Section title={t("common.details")}>
          <Card>
            <DescriptionList
              items={[
                { label: t("common.code"), value: w.code ? <span className="font-mono">{w.code}</span> : undefined },
                { label: t("wallets.rate"), value: f.money(w.rateAmount, w.currency) },
                { label: t("wallets.priority"), value: w.priority ? String(w.priority) : undefined },
                {
                  label: t("wallets.expiresAt"),
                  value: w.expiresAt ? <DateTime value={dateOf(w.expiresAt)} /> : undefined,
                },
                {
                  label: t("wallets.minTopUp"),
                  value: w.paidTopUpMinAmount ? f.money(w.paidTopUpMinAmount, w.currency) : undefined,
                },
                {
                  label: t("wallets.maxTopUp"),
                  value: w.paidTopUpMaxAmount ? f.money(w.paidTopUpMaxAmount, w.currency) : undefined,
                },
                {
                  label: t("wallets.appliesTo"),
                  value:
                    w.allowedFeeTypes.length || w.billableMetricIds.length
                      ? [
                          ...w.allowedFeeTypes.map((x) => t(feeTypeKey(x))),
                          ...(w.billableMetricIds.length
                            ? [t("wallets.metricsCount", { count: w.billableMetricIds.length })]
                            : []),
                        ].join(", ")
                      : t("wallets.allFees"),
                },
                {
                  label: t("wallets.requiresPayment"),
                  value: t(w.invoiceRequiresSuccessfulPayment ? "common.yes" : "common.no"),
                },
                { label: t("wallets.traceable"), value: t(w.traceable ? "common.yes" : "common.no") },
                {
                  label: t("wallets.lastSync"),
                  value: w.lastBalanceSyncAt ? <DateTime value={dateOf(w.lastBalanceSyncAt)} time /> : undefined,
                },
                { label: t("common.createdAt"), value: <DateTime value={dateOf(w.createdAt)} time /> },
                !!w.terminatedAt && {
                  label: t("wallets.terminatedOn"),
                  value: <DateTime value={dateOf(w.terminatedAt)} time />,
                },
              ]}
            />
          </Card>
        </Section>
      </div>
      <Confirm
        open={terminating}
        onOpenChange={setTerminating}
        danger
        title={t("wallets.terminateTitle")}
        description={t("wallets.terminateHint")}
        confirmLabel={t("wallets.terminate")}
        onConfirm={async () => {
          await terminate.mutateAsync({ walletId });
          await queryClient.invalidateQueries();
          toast(t("wallets.terminated"), { type: "success" });
        }}
      />
    </div>
  );
}
