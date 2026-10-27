import { useMutation } from "@connectrpc/connect-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CouponService } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { toast } from "@tanvo/ui/toast";
import { useState } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { useOrg } from "~/lib/org.tsx";
import { CouponFields, couponFieldName, couponOf, couponValues, useCouponForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/coupons/new")({
  component: NewCoupon,
});

function NewCoupon() {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const server = useServerErrors(couponFieldName);
  const createCoupon = useMutation(CouponService.method.createCoupon, { meta: { silent: true } });
  const [initial] = useState(() => couponValues());
  const form = useCouponForm(initial, async (v) => {
    try {
      const res = await createCoupon.mutateAsync({ coupon: couponOf(v) });
      toast(t("coupons.created"), { type: "success" });
      await navigate({ to: "/o/$org/coupons/$couponId", params: { org: org.id, couponId: res.coupon?.id ?? "" } });
    } catch (err) {
      server.capture(err);
    }
  });
  const back = () => navigate({ to: "/o/$org/coupons", params: { org: org.id } });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("coupons.new")}
        description={t("coupons.formDescription")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/coupons" params={{ org: org.id }}>
                {t("coupons.title")}
              </Link>,
              t("coupons.new"),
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
        <CouponFields form={form} editing={false} applied={false} />
      </FormPage>
    </ServerErrors>
  );
}
