import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { PaymentMethodType } from "@tanvo/proto/tanvo/common/v1/enums_pb";
import { WalletService } from "@tanvo/proto/tanvo/wallet/v1/wallet_pb";
import { Button } from "@tanvo/ui/button";
import { Card } from "@tanvo/ui/card";
import { Switch } from "@tanvo/ui/checkbox";
import { Field } from "@tanvo/ui/field";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Input } from "@tanvo/ui/input";
import { Breadcrumbs, DescriptionList } from "@tanvo/ui/page";
import { Segmented } from "@tanvo/ui/tabs";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { FieldRow, FormPage, FormSection } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { cmp, isDecimal, mul } from "../invoices/-decimal.ts";
import { MoneyOf } from "../invoices/-lib.tsx";
import { PaymentMethodSelect } from "./$customerId/-wallet.tsx";

export const Route = createFileRoute("/o/$org/customers/$customerId_/wallets/$walletId_/top-up")({
  staticData: { focus: true },
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, WalletService.method.getWallet, { walletId: params.walletId }),
  component: TopUp,
});

function TopUp() {
  const t = useT();
  const f = useFormat();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { customerId, walletId } = Route.useParams();
  const w = useSuspenseQuery(WalletService.method.getWallet, { walletId }).data.wallet!;
  // Granting and voiding credits and ignoring the paid top-up limits need
  // wallets:update besides wallets:top_up.
  const privileged = org.can("wallets:update");
  const [mode, setMode] = useState<"add" | "void">("add");
  const [paid, setPaid] = useState("");
  const [granted, setGranted] = useState("");
  const [voided, setVoided] = useState("");
  const [name, setName] = useState("");
  const [po, setPo] = useState("");
  const [requiresPayment, setRequiresPayment] = useState(w.invoiceRequiresSuccessfulPayment);
  const [ignoreLimits, setIgnoreLimits] = useState(false);
  const [method, setMethod] = useState(PaymentMethodType.UNSPECIFIED);
  const [tried, setTried] = useState(false);
  const create = useMutation(WalletService.method.createWalletTransaction);
  const opt = (v: string) => !v.trim() || isDecimal(v);
  const valid =
    mode === "add"
      ? opt(paid) && opt(granted) && !!(paid.trim() || granted.trim())
      : isDecimal(voided) && cmp(voided, "0") > 0 && cmp(voided, w.creditsBalance || "0") <= 0;
  const params = { org: org.id, customerId, walletId };
  const back = () => navigate({ to: "/o/$org/customers/$customerId/wallets/$walletId", params });
  const title = w.name || w.code || t("wallets.wallet");
  const worth = (credits: string) => (isDecimal(credits) ? f.money(mul(credits, w.rateAmount), w.currency) : "—");

  return (
    <FormPage
      onCancel={back}
      values={[mode, paid, granted, voided, name, po, requiresPayment, ignoreLimits, method]}
      title={t("wallets.topUp")}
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
            t("wallets.topUp"),
          ]}
        />
      }
      onSubmit={async () => {
        setTried(true);
        if (!valid) return;
        await create.mutateAsync(
          mode === "add"
            ? {
                walletId,
                paidCredits: paid.trim() || undefined,
                grantedCredits: granted.trim() || undefined,
                name: name.trim() || undefined,
                purchaseOrderNumber: po.trim() || undefined,
                invoiceRequiresSuccessfulPayment: requiresPayment,
                ignorePaidTopUpLimits: ignoreLimits,
                paymentMethodType: method || undefined,
              }
            : { walletId, voidedCredits: voided.trim(), name: name.trim() || undefined },
        );
        await queryClient.invalidateQueries();
        toast(t(mode === "add" ? "wallets.toppedUp" : "wallets.creditsVoided"), { type: "success" });
        await back();
      }}
      actions={
        <Button
          type="submit"
          variant={mode === "void" ? "danger" : "primary"}
          loading={create.isPending}
          disabled={tried && !valid}
        >
          {t(mode === "add" ? "wallets.topUp" : "wallets.voidCredits")}
        </Button>
      }
    >
      <Card>
        <DescriptionList
          columns={3}
          items={[
            { label: t("wallets.balance"), value: <MoneyOf m={w.balanceAmount} currency={w.currency} /> },
            { label: t("wallets.credits"), value: f.number(w.creditsBalance || "0") },
            { label: t("wallets.rate"), value: f.money(w.rateAmount, w.currency) },
          ]}
        />
      </Card>
      <FormSection title={t("wallets.transaction")}>
        {privileged && (
          <Segmented
            aria-label={t("wallets.transaction")}
            value={mode}
            onValueChange={setMode}
            options={[
              { value: "add", label: t("wallets.addCredits") },
              { value: "void", label: t("wallets.voidCredits") },
            ]}
          />
        )}
        {mode === "add" ? (
          <>
            <FieldRow>
              <Field
                label={t("wallets.paidCredits")}
                optional
                description={t("wallets.worth", { amount: worth(paid || "0") })}
                error={tried && !opt(paid) ? t("wallets.invalid") : undefined}
              >
                <Input value={paid} onChange={(e) => setPaid(e.target.value)} inputMode="decimal" mono />
              </Field>
              {privileged && (
                <Field
                  label={t("wallets.grantedCredits")}
                  optional
                  description={t("wallets.worth", { amount: worth(granted || "0") })}
                  error={tried && !opt(granted) ? t("wallets.invalid") : undefined}
                >
                  <Input value={granted} onChange={(e) => setGranted(e.target.value)} inputMode="decimal" mono />
                </Field>
              )}
            </FieldRow>
            {tried && !paid.trim() && !granted.trim() && (
              <p className="text-callout text-danger-fg">{t("wallets.topUpEmpty")}</p>
            )}
            <FieldRow>
              <Field label={t("wallets.transactionName")} optional>
                <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />
              </Field>
              <Field label={t("subscriptions.purchaseOrder")} optional>
                <Input value={po} onChange={(e) => setPo(e.target.value)} maxLength={255} />
              </Field>
            </FieldRow>
            <Field label={t("wallets.paymentMethod")}>
              <PaymentMethodSelect value={method} onChange={setMethod} />
            </Field>
            <Switch
              label={t("wallets.requiresPayment")}
              description={t("wallets.requiresPaymentHint")}
              checked={requiresPayment}
              onCheckedChange={setRequiresPayment}
            />
            {privileged && (
              <Switch label={t("wallets.ignoreLimits")} checked={ignoreLimits} onCheckedChange={setIgnoreLimits} />
            )}
          </>
        ) : (
          <>
            <Field
              label={t("wallets.voidedCredits")}
              description={t("wallets.voidHint", { credits: f.number(w.creditsBalance || "0") })}
              error={tried && !valid ? t("wallets.voidInvalid") : undefined}
            >
              <Input value={voided} onChange={(e) => setVoided(e.target.value)} inputMode="decimal" mono />
            </Field>
            <Field label={t("wallets.transactionName")} optional>
              <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />
            </Field>
          </>
        )}
      </FormSection>
    </FormPage>
  );
}
