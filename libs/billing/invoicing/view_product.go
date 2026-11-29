package invoicing

import (
	"context"
	"maps"
	"slices"

	"github.com/tanvoxyz/tanvo/libs/billing/fees"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// FeeProduct names the catalog records a product fee was priced from,
// discarded ones included, each nil when gone (lago V2::FeeSerializer).
type FeeProduct struct {
	// Product is the billed product.
	Product *catalog.Product
	// Category is the product's category; nil without one.
	Category *catalog.ProductCategory
	// Filter is the product filter the fee was billed on; nil for the
	// default bucket and true-ups.
	Filter *catalog.ProductFilter
	// FilterValues are the filter's values when the fee was billed, else
	// (fees billed before they were kept) the filter's current values.
	FilterValues map[string][]*string
	// RateCard is the rate card of the contract's card.
	RateCard *catalog.RateCard
	// ContractRateCard is the contract's rate card.
	ContractRateCard *subscription.RateCard
	// Rate is the rate the fee was priced at.
	Rate *catalog.Rate
}

// FilterValueEntries returns the filter values as key and value pairs,
// by key then in stored order, a nil value matching every value of the
// key.
func (p *FeeProduct) FilterValueEntries() []catalog.ProductFilterValue {
	var out []catalog.ProductFilterValue
	for _, k := range slices.Sorted(maps.Keys(p.FilterValues)) {
		for _, v := range p.FilterValues[k] {
			out = append(out, catalog.ProductFilterValue{Key: k, Value: v})
		}
	}
	return out
}

// feeProduct loads what the product fee f was priced from.
//
// source: app/serializers/v2/fee_serializer.rb:82-118
func (v *viewer) feeProduct(ctx context.Context, f *invoice.Fee) (*FeeProduct, error) {
	out := &FeeProduct{}
	var err error
	if !f.ProductID.IsZero() {
		if out.Product, err = cached(ctx, v.products, f.ProductID, "product", func(ctx context.Context, id core.ProductID) (*catalog.Product, error) {
			return v.r.Products.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	if out.Product != nil && !out.Product.ProductCategoryID.IsZero() {
		if out.Category, err = cached(ctx, v.categories, out.Product.ProductCategoryID, "product category", func(ctx context.Context, id core.ProductCategoryID) (*catalog.ProductCategory, error) {
			return v.r.ProductCategories.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	if !f.ProductFilterID.IsZero() {
		if out.Filter, err = cached(ctx, v.productFilters, f.ProductFilterID, "product filter", func(ctx context.Context, id core.ProductFilterID) (*catalog.ProductFilter, error) {
			return v.r.ProductFilters.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	out.FilterValues = f.Properties.ProductFilterValues
	if out.FilterValues == nil && out.Filter != nil {
		out.FilterValues = fees.ProductFilterValues(out.Filter)
	}
	if !f.SubscriptionRateCardID.IsZero() {
		if out.ContractRateCard, err = cached(ctx, v.contractRateCards, f.SubscriptionRateCardID, "contract rate card", func(ctx context.Context, id core.SubscriptionRateCardID) (*subscription.RateCard, error) {
			return v.r.ContractRateCards.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	if out.ContractRateCard != nil {
		if out.RateCard, err = cached(ctx, v.rateCards, out.ContractRateCard.RateCardID, "rate card", func(ctx context.Context, id core.RateCardID) (*catalog.RateCard, error) {
			return v.r.RateCards.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	if !f.RateCardRateID.IsZero() {
		if out.Rate, err = cached(ctx, v.rates, f.RateCardRateID, "rate", func(ctx context.Context, id core.RateCardRateID) (*catalog.Rate, error) {
			return v.r.Rates.Get(ctx, v.org, id)
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}
