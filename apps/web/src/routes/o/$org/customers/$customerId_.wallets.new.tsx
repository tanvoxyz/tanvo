import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CustomerService } from "@tanvo/proto/tanvo/customer/v1/customer_pb";
import { WalletService } from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useRef, useState } from "react";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { endOfDay } from "../subscriptions/-form.tsx";
import { customerName } from "./-lib.ts";
import { ruleInit } from "./$customerId/-wallet.tsx";
import { newWallet, type WalletEdit, WalletFields, walletValid } from "./$customerId/-wallet-form.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId_/wallets/new")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CustomerService.method.getCustomer, { customerId: params.customerId }),
  component: NewWallet,
});

function NewWallet() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId } = Route.useParams();
  const c = useSuspenseQuery(CustomerService.method.getCustomer, { customerId }).data.customer!;
  const keys = useRef(0);
  const [value, setValue] = useState<WalletEdit>(newWallet);
  const [tried, setTried] = useState(false);
  const create = useMutation(WalletService.method.createWallet);
  const valid = !!c.currency && walletValid(value, true);
  const params = { org: org.id, customerId };
  const back = () => navigate({ to: "/o/$org/customers/$customerId/wallets", params });

  return (
    <FormPage
      title={t("wallets.new")}
      description={t("wallets.newHint")}
      breadcrumbs={
        <Breadcrumbs
          items={[
            <Link key="c" to="/o/$org/customers/$customerId" params={params}>
              {customerName(c)}
            </Link>,
            <Link key="w" to="/o/$org/customers/$customerId/wallets" params={params}>
              {t("wallets.title")}
            </Link>,
            t("wallets.new"),
          ]}
        />
      }
      onSubmit={async () => {
        setTried(true);
        if (!valid) return;
        const res = await create.mutateAsync({
          wallet: {
            customerId,
            currency: c.currency,
            name: value.name.trim() || undefined,
            code: value.code.trim() || undefined,
            rateAmount: value.rateAmount.trim(),
            priority: value.priority.trim() ? Number(value.priority) : undefined,
            expiresAt: endOfDay(value.expiresAt),
            paidTopUpMinAmount: value.paidTopUpMin.trim() || undefined,
            paidTopUpMaxAmount: value.paidTopUpMax.trim() || undefined,
            invoiceRequiresSuccessfulPayment: value.invoiceRequiresSuccessfulPayment,
            allowedFeeTypes: value.feeTypes,
            billableMetricIds: value.metricIds,
            paymentMethodType: value.paymentMethodType || undefined,
            purchaseOrderNumber: value.purchaseOrderNumber.trim() || undefined,
            traceable: value.traceable,
            paidCredits: value.paidCredits.trim() || undefined,
            grantedCredits: value.grantedCredits.trim() || undefined,
            transactionName: value.transactionName.trim() || undefined,
            ignorePaidTopUpLimitsOnCreation: value.ignoreLimits,
            recurringTransactionRules: value.rules.map(ruleInit),
          },
        });
        await queryClient.invalidateQueries();
        toast(t("wallets.created"), { type: "success" });
        await navigate({
          to: "/o/$org/customers/$customerId/wallets/$walletId",
          params: { ...params, walletId: res.wallet?.id ?? "" },
        });
      }}
      actions={
        <>
          <Button variant="ghost" onClick={back}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" loading={create.isPending} disabled={tried && !valid}>
            {t("wallets.create")}
          </Button>
        </>
      }
    >
      <WalletFields
        value={value}
        onChange={setValue}
        currency={c.currency}
        creating
        privileged={org.can("wallets:update")}
        tried={tried}
        nextKey={() => keys.current++}
      />
    </FormPage>
  );
}
