import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useStore } from "@tanstack/react-form";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CustomerPortalService } from "@tanvo/proto/tanvo/portal/v1/portal_pb";
import { Card } from "@tanvo/ui/card";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Money } from "@tanvo/ui/money";
import { DescriptionList } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { ServerErrors, useAppForm, useServerErrors } from "~/components/form.tsx";
import { ButtonLink } from "~/components/link.tsx";
import {
  cmp,
  ensurePortal,
  isDecimal,
  mul,
  PortalNotFound,
  PortalPageTitle,
  useCredits,
  usePortalToken,
} from "../-lib.tsx";

export const Route = createFileRoute("/customer-portal/$token/wallets/$walletId")({
  loader: ({ context, params }) =>
    ensurePortal(context.queryClient, params.token, CustomerPortalService.method.getPortalWallet, {
      walletId: params.walletId,
    }),
  component: TopUp,
  notFoundComponent: PortalNotFound,
});

function TopUp() {
  const t = useT();
  const f = useFormat();
  const credits = useCredits();
  const token = usePortalToken();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { walletId } = Route.useParams();
  const w = useSuspenseQuery(CustomerPortalService.method.getPortalWallet, { walletId }).data.wallet!;
  const topUp = useMutation(CustomerPortalService.method.topUpPortalWallet, { meta: { silent: true } });
  const server = useServerErrors();
  const min = w.paidTopUpMinCredits || undefined;
  const max = w.paidTopUpMaxCredits || undefined;
  const worth = (c: string) => f.money(mul(c, w.rateAmount), w.currency);

  const validate = (value: string) => {
    if (!isDecimal(value) || cmp(value, "0") <= 0) return t("portal.topUpInvalid");
    if (min && cmp(value, min) < 0) return t("portal.topUpBelowMin", { credits: f.number(min), amount: worth(min) });
    if (max && cmp(value, max) > 0) return t("portal.topUpAboveMax", { credits: f.number(max), amount: worth(max) });
    return undefined;
  };

  const form = useAppForm({
    defaultValues: { paidCredits: "" },
    onSubmit: async ({ value }) => {
      try {
        await topUp.mutateAsync({ walletId, paidCredits: value.paidCredits.trim() });
      } catch (err) {
        server.capture(err);
        return;
      }
      await queryClient.invalidateQueries();
      toast(t("portal.toppedUp"), { type: "success" });
      await navigate({ to: "/customer-portal/$token", params: { token } });
    },
  });
  const paid = useStore(form.store, (s) => s.values.paidCredits);
  const title = w.name || t("portal.wallets");

  return (
    <>
      <PortalPageTitle title={t("portal.topUp")} description={t("portal.topUpHint")} />
      <Card>
        <DescriptionList
          columns={3}
          items={[
            {
              label: w.name ? `${title} · ${t("portal.balance")}` : t("portal.balance"),
              value: (
                <span className="flex flex-col">
                  <span className="tabular">{credits(w.creditsBalance)}</span>
                  <Money
                    amount={w.balanceAmount?.amount}
                    currency={w.currency}
                    className="text-caption text-fg-muted"
                  />
                </span>
              ),
            },
            !!min && { label: t("portal.topUpMin"), value: `${credits(min)} · ${worth(min)}` },
            !!max && { label: t("portal.topUpMax"), value: `${credits(max)} · ${worth(max)}` },
          ]}
        />
      </Card>
      <ServerErrors value={server.value}>
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            e.stopPropagation();
            void form.handleSubmit();
          }}
          className="flex flex-col gap-6"
        >
          <Card className="flex flex-col gap-4">
            <form.AppField
              name="paidCredits"
              validators={{ onChange: ({ value }) => validate(value), onSubmit: ({ value }) => validate(value) }}
            >
              {(field) => (
                <field.TextField
                  label={t("portal.topUpCredits")}
                  description={
                    <>
                      {t("portal.topUpWorth", { amount: isDecimal(paid) ? worth(paid) : worth("0") })}
                      {" · "}
                      {t("portal.rate", { amount: f.money(w.rateAmount || "0", w.currency) })}
                    </>
                  }
                  inputMode="decimal"
                  autoFocus
                  mono
                />
              )}
            </form.AppField>
          </Card>
          <div className="flex justify-end gap-2">
            <ButtonLink to="/customer-portal/$token" params={{ token }} variant="ghost">
              {t("common.cancel")}
            </ButtonLink>
            <form.AppForm>
              <form.SubmitButton>{t("portal.topUp")}</form.SubmitButton>
            </form.AppForm>
          </div>
        </form>
      </ServerErrors>
    </>
  );
}
