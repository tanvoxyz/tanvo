import { useQuery, useSuspenseQuery } from "@connectrpc/connect-query";
import { createFileRoute, Link } from "@tanstack/react-router";
import { BillableMetricService } from "@tanvo/proto/tanvo/catalog/v1/metric_pb";
import { PlanService } from "@tanvo/proto/tanvo/catalog/v1/plan_pb";
import { CouponExpiration, CouponService } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Badge } from "@tanvo/ui/badge";
import { Card, Section } from "@tanvo/ui/card";
import { useT } from "@tanvo/ui/i18n";
import { DateTime } from "@tanvo/ui/money";
import { Code, DescriptionList } from "@tanvo/ui/page";
import { useOrg } from "~/lib/org.tsx";
import { dateOf } from "~/lib/proto.ts";
import { YesNo } from "../../plans/-kit.tsx";
import { Discount, useFrequency } from "../-lib.tsx";

export const Route = createFileRoute("/o/$org/coupons/$couponId/")({
  component: CouponOverview,
});

function CouponOverview() {
  const t = useT();
  const org = useOrg();
  const frequency = useFrequency();
  const { couponId } = Route.useParams();
  const { data } = useSuspenseQuery(CouponService.method.getCoupon, { couponId });
  const c = data.coupon!;
  const plans = useQuery(
    PlanService.method.listPlans,
    { pageSize: 1000 },
    { enabled: c.limitedPlans && org.can("plans:read") },
  ).data?.plans;
  const metrics = useQuery(
    BillableMetricService.method.listBillableMetrics,
    { pageSize: 1000 },
    { enabled: c.limitedBillableMetrics && org.can("billable_metrics:read") },
  ).data?.billableMetrics;
  const limits = c.limitedPlans
    ? c.limitedPlanIds.map((id) => {
        const p = plans?.find((x) => x.id === id);
        return (
          <Link key={id} to="/o/$org/plans/$planId" params={{ org: org.id, planId: id }}>
            <Badge>{p?.name ?? id}</Badge>
          </Link>
        );
      })
    : c.limitedBillableMetrics
      ? c.limitedBillableMetricIds.map((id) => {
          const m = metrics?.find((x) => x.id === id);
          return (
            <Link key={id} to="/o/$org/billable-metrics/$metricId" params={{ org: org.id, metricId: id }}>
              <Badge>{m?.name ?? id}</Badge>
            </Link>
          );
        })
      : null;
  return (
    <div className="grid gap-6 px-6 py-6 lg:grid-cols-[1fr_20rem]">
      <div className="flex min-w-0 flex-col gap-6">
        <Section title={t("coupons.sectionDiscount")}>
          <Card>
            <DescriptionList
              columns={2}
              items={[
                { label: t("coupons.discount"), value: <Discount coupon={c} /> },
                { label: t("coupons.frequency"), value: frequency(c) },
                { label: t("coupons.reusable"), value: <YesNo value={c.reusable} /> },
                {
                  label: t("coupons.expirationDate"),
                  value:
                    c.expiration === CouponExpiration.TIME_LIMIT ? (
                      <DateTime value={dateOf(c.expirationAt)} />
                    ) : (
                      t("coupons.noExpiration")
                    ),
                },
                {
                  label: t("coupons.appliesTo"),
                  value: limits ? <span className="flex flex-wrap gap-1">{limits}</span> : t("coupons.limits.none"),
                },
                c.terminatedAt && {
                  label: t("coupons.terminatedAt"),
                  value: <DateTime value={dateOf(c.terminatedAt)} time />,
                },
                c.description ? { label: t("common.description"), value: c.description } : null,
              ]}
            />
          </Card>
        </Section>
      </div>
      <Card>
        <DescriptionList
          items={[
            { label: t("common.code"), value: <Code>{c.code}</Code> },
            { label: t("common.id"), value: <span className="font-mono text-caption">{c.id}</span> },
            { label: t("common.createdAt"), value: <DateTime value={dateOf(c.createdAt)} time /> },
            { label: t("common.updatedAt"), value: <DateTime value={dateOf(c.updatedAt)} time /> },
          ]}
        />
      </Card>
    </div>
  );
}
