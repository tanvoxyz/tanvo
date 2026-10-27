import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { RateCardService } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { productTypeKey } from "../-lib.ts";
import {
  RateCardFields,
  rateCardFieldName,
  rateCardOf,
  rateCardValues,
  useProducts,
  useRateCardForm,
} from "./-form.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/new")({
  validateSearch: (s: Record<string, unknown>): { productId?: string } =>
    typeof s.productId === "string" && s.productId ? { productId: s.productId } : {},
  component: NewRateCard,
});

function NewRateCard() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const { productId } = Route.useSearch();
  const products = useProducts();
  const server = useServerErrors(rateCardFieldName);
  const createCard = useMutation(RateCardService.method.createRateCard, { meta: { silent: true } });
  const [initial] = useState(() => rateCardValues(undefined, productId));
  const form = useRateCardForm(initial, async (v) => {
    const product = products.find((p) => p.id === v.productId);
    const fixed = !!product && productTypeKey(product.productType) === "fixed";
    try {
      const res = await createCard.mutateAsync({ rateCard: rateCardOf(v, { fixed, withRate: true }) });
      toast(t("products.rateCards.created"), { type: "success" });
      await navigate({
        to: "/o/$org/products/rate-cards/$rateCardId",
        params: { org: org.id, rateCardId: res.rateCard?.id ?? "" },
      });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/products/rate-cards", params: { org: org.id } });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("products.rateCards.new")}
        description={t("products.rateCards.formHint")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/products/rate-cards" params={{ org: org.id }}>
                {t("products.tabs.rateCards")}
              </Link>,
              t("products.rateCards.new"),
            ]}
          />
        }
        onSubmit={() => form.handleSubmit()}
        actions={
          <>
            <Button variant="ghost" onClick={back}>
              {t("common.cancel")}
            </Button>
            <form.AppForm>
              <form.SubmitButton>{t("common.create")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <RateCardFields form={form} editing={false} locked={false} />
      </FormPage>
    </ServerErrors>
  );
}
