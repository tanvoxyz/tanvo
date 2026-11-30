import { createFileRoute } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { PlanTable } from "../../../plans/-plan-list.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/$rateCardId/plans")({
  component: RateCardPlans,
});

/** The plans the rate card is applied to. */
function RateCardPlans() {
  const t = useT();
  const { rateCardId } = Route.useParams();
  return (
    <div className="py-4">
      <PlanTable
        filter={`rate_card_id = "${rateCardId}"`}
        filtered={false}
        emptyHint={t("products.rateCards.plansEmptyHint")}
      />
    </div>
  );
}
