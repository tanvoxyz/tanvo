import { createFileRoute } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { PlanTable } from "../../plans/-plan-list.tsx";

export const Route = createFileRoute("/o/$org/products/$productId/plans")({
  component: ProductPlans,
});

/** The plans with a rate card of the product. */
function ProductPlans() {
  const t = useT();
  const { productId } = Route.useParams();
  return (
    <div className="py-4">
      <PlanTable filter={`product_id = "${productId}"`} filtered={false} emptyHint={t("products.plans.emptyHint")} />
    </div>
  );
}
