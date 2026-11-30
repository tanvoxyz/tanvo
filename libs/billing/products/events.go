package products

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// emit records the webhook t of the catalog object id of the resource
// res with payload, in the transaction of the change (lago
// SendWebhookJob.perform_after_commit).
func (s *Service) emit(ctx context.Context, org core.OrganizationID, t webhook.EventType, res auditlog.ResourceType, id uuid.UUID, payload any) error {
	return kernel.Emit(ctx, s.d, org, t, string(res), id, payload)
}

// ProductPayload is the webhook payload of a product (lago
// V2::ProductSerializer): the product with its category's and metric's
// codes.
type ProductPayload struct {
	*catalog.Product
	// ProductCategoryCode is the code of its category; nil without one.
	ProductCategoryCode *string
	// BillableMetricCode is the code of its metric; nil without one.
	BillableMetricCode *string
}

// productPayload returns the payload of the product p.
//
// source: app/serializers/v2/product_serializer.rb
func productPayload(ctx context.Context, r port.Repos, p *catalog.Product) (ProductPayload, error) {
	out := ProductPayload{Product: p}
	if !p.ProductCategoryID.IsZero() {
		c, err := r.ProductCategories.Get(ctx, p.OrganizationID, p.ProductCategoryID)
		if err != nil {
			return out, fmt.Errorf("load product category: %w", err)
		}
		out.ProductCategoryCode = &c.Code
	}
	if !p.BillableMetricID.IsZero() {
		m, err := r.Metrics.GetWithDiscarded(ctx, p.OrganizationID, p.BillableMetricID)
		if err != nil {
			return out, fmt.Errorf("load billable metric: %w", err)
		}
		out.BillableMetricCode = &m.Code
	}
	return out, nil
}

// emitProduct records the webhook t of the product p.
func (s *Service) emitProduct(ctx context.Context, r port.Repos, t webhook.EventType, p *catalog.Product) error {
	payload, err := productPayload(ctx, r, p)
	if err != nil {
		return err
	}
	return s.emit(ctx, p.OrganizationID, t, auditlog.ResourceProduct, p.ID.UUID(), payload)
}

// FilterPayload is the webhook payload of a product filter (lago
// V2::ProductFilterSerializer): the filter with its product's and
// category's codes; a deleted filter has no values.
type FilterPayload struct {
	*catalog.ProductFilter
	// ProductCode is the code of its product.
	ProductCode string
	// ProductCategoryCode is the code of its product's category; nil
	// without one.
	ProductCategoryCode *string
}

// emitFilter records the webhook t of the filter f.
//
// source: app/serializers/v2/product_filter_serializer.rb
func (s *Service) emitFilter(ctx context.Context, r port.Repos, t webhook.EventType, f *catalog.ProductFilter) error {
	p, err := r.Products.Get(ctx, f.OrganizationID, f.ProductID)
	if err != nil {
		return fmt.Errorf("load product: %w", err)
	}
	pp, err := productPayload(ctx, r, p)
	if err != nil {
		return err
	}
	shown := *f
	if shown.DeletedAt != nil {
		shown.Values = []catalog.ProductFilterValue{}
	}
	payload := FilterPayload{ProductFilter: &shown, ProductCode: p.Code, ProductCategoryCode: pp.ProductCategoryCode}
	return s.emit(ctx, f.OrganizationID, t, auditlog.ResourceProductFilter, f.ID.UUID(), payload)
}

// RatePayload is the webhook payload of a rate card rate (lago
// V2::RateCardRateSerializer): the rate with its card's code and its
// status.
type RatePayload struct {
	*catalog.Rate
	// RateCardCode is the code of its card.
	RateCardCode string
	// Status is its status at the change.
	Status catalog.RateStatus
}

// ratePayloads returns the payloads of the rates of the card c, latest
// effective first, with the active one at now (lago
// RateCard#active_rate: the latest effective rate), or nil.
func ratePayloads(c *catalog.RateCard, rates []*catalog.Rate, now time.Time) ([]RatePayload, *RatePayload) {
	sorted := slices.Clone(rates)
	slices.SortStableFunc(sorted, func(a, b *catalog.Rate) int { return b.EffectiveFrom.Compare(a.EffectiveFrom) })
	out := make([]RatePayload, 0, len(sorted))
	var active *RatePayload
	for _, rate := range sorted {
		out = append(out, RatePayload{Rate: rate, RateCardCode: c.Code, Status: catalog.RateStatusAt(rate, rates, now)})
		if active == nil && !rate.EffectiveFrom.After(now) {
			active = &out[len(out)-1]
		}
	}
	return out, active
}

// ratePayload returns the payload of the rate of the card c, with its
// status among the card's rates now.
//
// source: app/serializers/v2/rate_card_rate_serializer.rb
func (s *Service) ratePayload(ctx context.Context, r port.Repos, c *catalog.RateCard, rate *catalog.Rate) (RatePayload, error) {
	rates, err := r.Rates.ListByRateCard(ctx, c.OrganizationID, c.ID)
	if err != nil {
		return RatePayload{}, fmt.Errorf("list rates: %w", err)
	}
	if !slices.ContainsFunc(rates, func(o *catalog.Rate) bool { return o.ID == rate.ID }) {
		rates = append(rates, rate)
	}
	return RatePayload{Rate: rate, RateCardCode: c.Code, Status: catalog.RateStatusAt(rate, rates, s.d.Now())}, nil
}

// recordRate records the activity log a and the webhook t of the rate of
// the card c, whose attributes before an update are before.
func (s *Service) recordRate(ctx context.Context, r port.Repos, a auditlog.ActivityType, t webhook.EventType, before map[string]any, c *catalog.RateCard, rate *catalog.Rate) error {
	payload, err := s.ratePayload(ctx, r, c, rate)
	if err != nil {
		return err
	}
	if err := s.logChange(ctx, r, a, auditlog.ResourceRateCardRate, rate.ID.UUID(), c.OrganizationID, before, payload); err != nil {
		return err
	}
	return s.emit(ctx, c.OrganizationID, t, auditlog.ResourceRateCardRate, rate.ID.UUID(), payload)
}

// rateSnapshot returns the logged attributes of the rate of the card c,
// for the prior state of an update.
func (s *Service) rateSnapshot(ctx context.Context, r port.Repos, c *catalog.RateCard, rate *catalog.Rate) (map[string]any, error) {
	payload, err := s.ratePayload(ctx, r, c, rate)
	if err != nil {
		return nil, err
	}
	return auditlog.ObjectOf(payload)
}

// RateCardPayload is the webhook payload of a rate card (lago
// V2::RateCardSerializer with its webhook expansions): the card with its
// product's and filter's codes, its active rate, its rates and its taxes.
type RateCardPayload struct {
	*catalog.RateCard
	// ProductCode is the code of its product.
	ProductCode string
	// ProductFilterCode is the code of its filter; nil without one.
	ProductFilterCode *string
	// ActiveRate is its latest effective rate; nil before its first.
	ActiveRate *RatePayload
	// Rates are its kept rates, latest effective first.
	Rates []RatePayload
	// Taxes are its kept taxes.
	Taxes []*catalog.Tax
}

// emitRateCard records the webhook t of the card c.
//
// source: app/serializers/v2/rate_card_serializer.rb
func (s *Service) emitRateCard(ctx context.Context, r port.Repos, t webhook.EventType, c *catalog.RateCard) error {
	org := c.OrganizationID
	p, err := r.Products.Get(ctx, org, c.ProductID)
	if err != nil {
		return fmt.Errorf("load product: %w", err)
	}
	payload := RateCardPayload{RateCard: c, ProductCode: p.Code, Taxes: []*catalog.Tax{}}
	if !c.ProductFilterID.IsZero() {
		f, err := r.ProductFilters.Get(ctx, org, c.ProductFilterID)
		if err != nil {
			return fmt.Errorf("load product filter: %w", err)
		}
		payload.ProductFilterCode = &f.Code
	}
	rates, err := r.Rates.ListByRateCard(ctx, org, c.ID)
	if err != nil {
		return fmt.Errorf("list rates: %w", err)
	}
	payload.Rates, payload.ActiveRate = ratePayloads(c, rates, s.d.Now())
	if len(c.TaxIDs) > 0 {
		taxes, err := r.Taxes.ListByIDs(ctx, org, c.TaxIDs)
		if err != nil {
			return fmt.Errorf("load taxes: %w", err)
		}
		payload.Taxes = taxes
	}
	return s.emit(ctx, org, t, auditlog.ResourceRateCard, c.ID.UUID(), payload)
}

// PlanRateCardPayload is the webhook payload of a plan rate card (lago
// V2::PlanRateCardSerializer): the plan rate card with its plan's and
// rate card's codes. Its update logs carry its phases too.
type PlanRateCardPayload struct {
	*catalog.PlanRateCard
	// PlanCode is the code of its plan.
	PlanCode string
	// RateCardCode is the code of its rate card.
	RateCardCode string
	// Phases are its kept phases by position, in update logs only (lago
	// SERIALIZED_INCLUDED_OBJECTS plan_rate_card).
	Phases []*catalog.RatePhase `json:",omitempty"`
}

// planRateCardPayload returns the payload of the plan rate card p.
//
// source: app/serializers/v2/plan_rate_card_serializer.rb
func planRateCardPayload(ctx context.Context, r port.Repos, p *catalog.PlanRateCard) (PlanRateCardPayload, error) {
	out := PlanRateCardPayload{PlanRateCard: p}
	plan, err := r.Plans.Get(ctx, p.OrganizationID, p.PlanID)
	if err != nil {
		return out, fmt.Errorf("load plan: %w", err)
	}
	c, err := r.RateCards.Get(ctx, p.OrganizationID, p.RateCardID)
	if err != nil {
		return out, fmt.Errorf("load rate card: %w", err)
	}
	out.PlanCode, out.RateCardCode = plan.Code, c.Code
	return out, nil
}

// recordPlanRateCard records the activity log a and the webhook t of the
// plan rate card p; an update log carries its phases, and its prior
// state is before.
//
// source: app/services/utils/activity_log.rb:150-157
func (s *Service) recordPlanRateCard(ctx context.Context, r port.Repos, a auditlog.ActivityType, t webhook.EventType, before map[string]any, p *catalog.PlanRateCard) error {
	payload, err := planRateCardPayload(ctx, r, p)
	if err != nil {
		return err
	}
	logged := payload
	if a.IsUpdate() {
		if logged.Phases, err = r.PlanRateCards.ListPhases(ctx, p.OrganizationID, p.ID); err != nil {
			return fmt.Errorf("list phases: %w", err)
		}
	}
	if err := s.logChange(ctx, r, a, auditlog.ResourcePlanRateCard, p.ID.UUID(), p.OrganizationID, before, logged); err != nil {
		return err
	}
	return s.emit(ctx, p.OrganizationID, t, auditlog.ResourcePlanRateCard, p.ID.UUID(), payload)
}

// planRateCardSnapshot returns the logged attributes of the plan rate
// card p with its phases, for the prior state of an update.
func planRateCardSnapshot(ctx context.Context, r port.Repos, p *catalog.PlanRateCard) (map[string]any, error) {
	payload, err := planRateCardPayload(ctx, r, p)
	if err != nil {
		return nil, err
	}
	if payload.Phases, err = r.PlanRateCards.ListPhases(ctx, p.OrganizationID, p.ID); err != nil {
		return nil, fmt.Errorf("list phases: %w", err)
	}
	return auditlog.ObjectOf(payload)
}
