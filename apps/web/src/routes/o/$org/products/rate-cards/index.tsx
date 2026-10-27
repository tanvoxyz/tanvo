import { createFileRoute } from "@tanstack/react-router";
import { useT } from "@tanvo/ui/i18n";
import { Toolbar } from "@tanvo/ui/page";
import { Main } from "@tanvo/ui/shell";
import { ButtonLink } from "~/components/link.tsx";
import { SearchField, useListSearch } from "~/components/search.tsx";
import { useOrg } from "~/lib/org.tsx";
import { FilterSelect, filterSearch, useFilter } from "../../plans/-kit.tsx";
import { CatalogHeader } from "../-catalog.tsx";
import { RateCardTable } from "../-rate-card-list.tsx";
import { useProducts } from "./-form.tsx";

export const Route = createFileRoute("/o/$org/products/rate-cards/")({
  validateSearch: filterSearch(["product"]),
  component: RateCards,
});

function RateCards() {
  const t = useT();
  const org = useOrg();
  const q = useListSearch();
  const product = useFilter("product");
  const products = useProducts();
  const create = org.can("rate_cards:create") && (
    <ButtonLink
      to="/o/$org/products/rate-cards/new"
      params={{ org: org.id }}
      search={product ? { productId: product } : {}}
      variant="primary"
      icon="add"
    >
      {t("products.rateCards.new")}
    </ButtonLink>
  );
  return (
    <Main>
      <CatalogHeader actions={create} />
      <Toolbar>
        <SearchField placeholder={t("products.searchPlaceholder")} />
        <FilterSelect
          name="product"
          label={t("products.rateCards.product")}
          allLabel={t("products.rateCards.allProducts")}
          options={products.map((p) => ({ value: p.id, label: p.name }))}
        />
      </Toolbar>
      <RateCardTable
        filter={product ? `product_id = "${product.replace(/"/g, "")}"` : ""}
        search={q}
        products={products}
        filtered={!!(q || product)}
        empty={create}
      />
    </Main>
  );
}
