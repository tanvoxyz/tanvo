import { createFileRoute } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { ButtonLink } from "~/components/link.tsx";
import { useOrg } from "~/lib/org.tsx";
import { RateCardTable } from "../-rate-card-list.tsx";

export const Route = createFileRoute("/o/$org/products/$productId/rate-cards")({
  component: ProductRateCards,
});

function ProductRateCards() {
  const t = useT();
  const org = useOrg();
  const { productId } = Route.useParams();
  const create = org.can("rate_cards:create") && (
    <ButtonLink to="/o/$org/products/rate-cards/new" params={{ org: org.id }} search={{ productId }} icon="add">
      {t("products.rateCards.new")}
    </ButtonLink>
  );
  return (
    <div className="flex flex-col gap-4 py-4">
      {create && <div className="flex justify-end px-6">{create}</div>}
      <RateCardTable filter={`product_id = "${productId}"`} filtered={false} empty={create} />
    </div>
  );
}
