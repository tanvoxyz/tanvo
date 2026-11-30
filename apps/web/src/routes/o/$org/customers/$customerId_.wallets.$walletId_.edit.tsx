import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { RecurringRuleStatus, WalletService } from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useRef, useState } from "react";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { maskOf } from "~/lib/proto.ts";
import { endOfDay } from "../subscriptions/-form.tsx";
import { ruleInit } from "./$customerId/-wallet.tsx";
import { type WalletEdit, WalletFields, walletEdit, walletValid } from "./$customerId/-wallet-form.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId_/wallets/$walletId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, WalletService.method.getWallet, { walletId: params.walletId }),
  component: EditWallet,
});

function EditWallet() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId, walletId } = Route.useParams();
  const w = useSuspenseQuery(WalletService.method.getWallet, { walletId }).data.wallet!;
  const keys = useRef(0);
  const [value, setValue] = useState<WalletEdit>(() =>
    walletEdit(
      {
        ...w,
        recurringTransactionRules: w.recurringTransactionRules.filter(
          (r) => r.status !== RecurringRuleStatus.TERMINATED,
        ),
      },
      () => keys.current++,
    ),
  );
  const [tried, setTried] = useState(false);
  const update = useMutation(WalletService.method.updateWallet);
  const replaceRules = useMutation(WalletService.method.replaceRecurringTransactionRules);
  const valid = walletValid(value, false);
  const params = { org: org.id, customerId, walletId };
  const back = () => navigate({ to: "/o/$org/customers/$customerId/wallets/$walletId", params });
  const title = w.name || w.code || t("wallets.wallet");

  return (
    <FormPage
      title={t("wallets.edit")}
      description={title}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="w" to="/o/$org/customers/$customerId/wallets" params={{ org: org.id, customerId }}>
              {t("wallets.title")}
            </Link>,
            <Link key="d" to="/o/$org/customers/$customerId/wallets/$walletId" params={params}>
              {title}
            </Link>,
            t("common.edit"),
          ]}
        />
      }
      onSubmit={async () => {
        setTried(true);
        if (!valid) return;
        await update.mutateAsync({
          wallet: {
            id: walletId,
            name: value.name.trim() || undefined,
            priority: value.priority.trim() ? Number(value.priority) : undefined,
            expiresAt: endOfDay(value.expiresAt),
            paidTopUpMinAmount: value.paidTopUpMin.trim() || undefined,
            paidTopUpMaxAmount: value.paidTopUpMax.trim() || undefined,
            invoiceRequiresSuccessfulPayment: value.invoiceRequiresSuccessfulPayment,
            allowedFeeTypes: value.feeTypes,
            billableMetricIds: value.metricIds,
            paymentMethodType: value.paymentMethodType || undefined,
            purchaseOrderNumber: value.purchaseOrderNumber.trim() || undefined,
          },
          updateMask: maskOf([
            "name",
            "priority",
            "expires_at",
            "paid_top_up_min_amount",
            "paid_top_up_max_amount",
            "invoice_requires_successful_payment",
            "allowed_fee_types",
            "billable_metric_ids",
            "payment_method_type",
            "purchase_order_number",
          ]),
        });
        await replaceRules.mutateAsync({ walletId, recurringTransactionRules: value.rules.map(ruleInit) });
        await queryClient.invalidateQueries();
        toast(t("wallets.saved"), { type: "success" });
        await back();
      }}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button
            type="submit"
            variant="primary"
            loading={update.isPending || replaceRules.isPending}
            disabled={tried && !valid}
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <WalletFields
        value={value}
        onChange={setValue}
        currency={w.currency}
        creating={false}
        privileged
        tried={tried}
        nextKey={() => keys.current++}
      />
    </FormPage>
  );
}
