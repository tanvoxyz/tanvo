import { createFileRoute } from "@tanstack/react-router";
import { ActivityLogs } from "../../plans/-kit.tsx";

export const Route = createFileRoute("/o/$org/coupons/$couponId/activity")({
  component: function CouponActivity() {
    const { couponId } = Route.useParams();
    return (
      <div className="px-6 py-6">
        <ActivityLogs resourceType="coupon" resourceId={couponId} />
      </div>
    );
  },
});
