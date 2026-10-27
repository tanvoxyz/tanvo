import { useMutation, useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { CouponService } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { Breadcrumbs } from "@tanvo/ui/page";
import { Spinner } from "@tanvo/ui/spinner";
import { toast } from "@tanvo/ui/toast";
import { useMemo } from "react";
import { ServerErrors, useServerErrors } from "~/components/form.tsx";
import { FormPage } from "~/components/page.tsx";
import { ensure } from "~/lib/loader.ts";
import { useOrg } from "~/lib/org.tsx";
import { CouponFields, couponChanges, couponFieldName, couponOf, couponValues, useCouponForm } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/coupons/$couponId_/edit")({
  loader: ({ context, params }) =>
    ensure(context.queryClient, params.org, CouponService.method.getCoupon, { couponId: params.couponId }),
  component: EditCoupon,
});

function EditCoupon() {
  const { couponId } = Route.useParams();
  // An applied coupon keeps its discount, code and limits.
  const applied = useQuery(CouponService.method.listAppliedCoupons, {
    filter: `coupon_id = "${couponId}"`,
    pageSize: 1,
  });
  if (applied.isPending)
    return (
      <div className="flex justify-center py-20">
        <Spinner />
      </div>
    );
  return <EditForm couponId={couponId} applied={(applied.data?.appliedCoupons.length ?? 0) > 0} />;
}

function EditForm({ couponId, applied }: { couponId: string; applied: boolean }) {
  const t = useT();
  const org = useOrg();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data } = useSuspenseQuery(CouponService.method.getCoupon, { couponId });
  const c = data.coupon!;
  const initial = useMemo(() => couponValues(c), [c]);
  const server = useServerErrors(couponFieldName);
  const update = useMutation(CouponService.method.updateCoupon, { meta: { silent: true } });
  const params = { org: org.id, couponId };
  const back = () => navigate({ to: "/o/$org/coupons/$couponId", params });
  const form = useCouponForm(initial, async (v) => {
    const paths = couponChanges(initial, v, applied);
    if (paths.length === 0) return void back();
    try {
      await update.mutateAsync({ coupon: couponOf(v, c.id), updateMask: { paths } });
      await queryClient.invalidateQueries();
      toast(t("coupons.updated"), { type: "success" });
      await back();
    } catch (err) {
      server.capture(err);
    }
  });
  return (
    <ServerErrors value={server.value}>
      <FormPage
        title={t("coupons.edit")}
        breadcrumbs={
          <Breadcrumbs
            items={[
              <Link key="list" to="/o/$org/coupons" params={{ org: org.id }}>
                {t("coupons.title")}
              </Link>,
              <Link key="coupon" to="/o/$org/coupons/$couponId" params={params}>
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
        <CouponFields form={form} editing applied={applied} />
      </FormPage>
    </ServerErrors>
  );
}
