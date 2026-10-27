import { useMutation, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { RateCardService } from "@tanvo/proto/tanvo/catalog/v1/rate_card_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import {
  RateCardFields,
  rateCardChanges,
  rateCardFieldName,
  rateCardOf,
  rateCardValues,
  useRateCardForm,
} from "./-form.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/$rateCardId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, RateCardService.method.getRateCard, { rateCardId: params.rateCardId }),
  component: EditRateCard,
});

function EditRateCard() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { rateCardId } = Route.useParams();
  const { data } = useSuspenseQuery(RateCardService.method.getRateCard, { rateCardId });
  const c = data.rateCard!;
  const initial = useMemo(() => rateCardValues(c), [c]);
  const server = useServerErrors(rateCardFieldName);
  const update = useMutation(RateCardService.method.updateRateCard, { meta: { silent: true } });
  const params = { org: org.id, rateCardId };
  const back = () => navigate({ to: "/o/$org/products/rate-cards/$rateCardId", params });
  const form = useRateCardForm(initial, async (v) => {
    const paths = rateCardChanges(initial, v);
    if (paths.length === 0) return void back();
    try {
      await update.mutateAsync({
        rateCard: rateCardOf(v, { id: c.id, fixed: false, withRate: false }),
        updateMask: { paths },
      });
      await queryClient.invalidateQueries();
      toast(t("products.rateCards.updated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("products.rateCards.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/products/rate-cards" params={{ org: org.id }}>
                {t("products.tabs.rateCards")}
              </Link>,
              <Link key="card" to="/o/$org/products/rate-cards/$rateCardId" params={params}>
                {c.name}
              </Link>,
              t("common.edit"),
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
              <form.SubmitButton>{t("common.save")}</form.SubmitButton>
            </form.AppForm>
          </>
        }
      >
        <RateCardFields form={form} editing locked={c.ratesCount > 0} />
      </FormPage>
    </ServerErrors>
  );
}
