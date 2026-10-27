// Display helpers of coupons: the discount, frequency and status.
import { type Coupon, CouponStatus, CouponType } from "@tanvo/proto/tanvo/coupon/v1/coupon_pb";
import { Badge } from "@tanvo/ui/badge";
import { useFormat, useT } from "@tanvo/ui/i18n";
import { Money } from "@tanvo/ui/money";
import { frequencyKey } from "./-form.tsx";

/** The discount of a coupon: an amount or a rate. */
export function Discount({ coupon: c }: { coupon: Pick<Coupon, "couponType" | "amount" | "percentageRate"> }) {
  const f = useFormat();
  return c.couponType === CouponType.PERCENTAGE ? (
    <span className="tabular">{f.number(c.percentageRate)} %</span>
  ) : (
    <Money amount={c.amount?.amount} currency={c.amount?.currency ?? ""} />
  );
}

/** How often a coupon applies, with its number of invoices. */
export function useFrequency() {
  const t = useT();
  return (c: Pick<Coupon, "frequency" | "frequencyDuration">) => {
    const k = frequencyKey(c.frequency);
    return k === "recurring"
      ? t("coupons.frequencyRecurring", { count: c.frequencyDuration })
      : t(`coupons.frequencies.${k}`);
  };
}

/** The status badge of a coupon or an applied coupon. */
export function StatusBadge({ status }: { status: CouponStatus }) {
  const t = useT();
  return status === CouponStatus.TERMINATED ? (
    <Badge dot>{t("coupons.status.terminated")}</Badge>
  ) : (
    <Badge tone="success" dot>
      {t("coupons.status.active")}
    </Badge>
  );
}
