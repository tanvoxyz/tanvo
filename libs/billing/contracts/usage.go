package contracts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/fees"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// UsageFilters narrow the cards of a contract's current usage; an empty
// field matches every card. They apply after the version selection, so a
// superseded card never stands in for the card that replaced it.
type UsageFilters struct {
	// RateCardCode is the rate card's code.
	RateCardCode string
	// ProductCode is the product's code.
	ProductCode string
	// ProductFilterCode is the product filter's code.
	ProductFilterCode string
	// ProductType is the product's type.
	ProductType catalog.ProductType
}

// UsageInput is a request for a contract's current usage.
type UsageInput struct {
	// Timestamp is the instant the usage is computed at; the clock's now
	// when zero.
	Timestamp time.Time
	// SkipTaxes leaves the fees untaxed (lago apply_taxes: false).
	SkipTaxes bool
	// Filters narrow the cards.
	Filters UsageFilters
}

// RateCardUsage is one card's usage on its open billing window (lago
// RateCardUsage). A card with pricing groups has one fee per group.
type RateCardUsage struct {
	// Card is the contract rate card.
	Card *subscription.RateCard
	// RateCard is the applied rate card.
	RateCard *catalog.RateCard
	// Product is the rate card's product.
	Product *catalog.Product
	// Category is the product's category, or nil.
	Category *catalog.ProductCategory
	// Filter is the rate card's product filter, or nil.
	Filter *catalog.ProductFilter
	// Metric is the metered product's metric, or nil.
	Metric *catalog.BillableMetric
	// Segment is the open window, not stored.
	Segment *subscription.BillingSegment
	// Phase is the card's phase pricing the window, or nil.
	Phase *catalog.RatePhase
	// Fees are the window's fees, not stored.
	Fees []*invoice.Fee
}

// Units is the sum of the fees' units.
func (u *RateCardUsage) Units() money.Decimal {
	out := money.Zero
	for _, f := range u.Fees {
		out = out.Add(f.Units)
	}
	return out
}

// EventsCount is the sum of the fees' events.
func (u *RateCardUsage) EventsCount() int64 {
	var n int64
	for _, f := range u.Fees {
		n += f.EventsCount
	}
	return n
}

// Amount is the sum of the fees' amounts, in cents.
func (u *RateCardUsage) Amount() int64 {
	var n int64
	for _, f := range u.Fees {
		n += f.Amount
	}
	return n
}

// TaxesAmount is the sum of the fees' taxes, in cents.
func (u *RateCardUsage) TaxesAmount() int64 {
	var n int64
	for _, f := range u.Fees {
		n += f.TaxesAmount
	}
	return n
}

// Rate sources of a card's window.
const (
	// RateSourceRate: the card's rate prices the window.
	RateSourceRate = "rate"
	// RateSourcePhaseOverride: a phase's override prices the window.
	RateSourcePhaseOverride = "phase_override"
)

// RateSource tells what prices the window: [RateSourcePhaseOverride] or
// [RateSourceRate].
func (u *RateCardUsage) RateSource() string {
	if !u.Segment.RatePhaseID.IsZero() {
		return RateSourcePhaseOverride
	}
	return RateSourceRate
}

// InvoiceDisplayName is the name the card's fees print: the product
// filter's, else the product's.
func (u *RateCardUsage) InvoiceDisplayName() string {
	if u.Filter != nil {
		return u.Filter.InvoiceName()
	}
	return u.Product.InvoiceName()
}

// Usage is a contract's current usage.
type Usage struct {
	// Contract is the contract.
	Contract *subscription.Subscription
	// Customer is its customer.
	Customer *customer.Customer
	// Currency is the currency the contract bills in.
	Currency money.Currency
	// RateCards are the cards' usages, the oldest window first, then the
	// one closing first, then by rate card code.
	RateCards []RateCardUsage
	// Amount is the sum of the cards' amounts, in cents.
	Amount int64
	// TaxesAmount is the sum of the cards' taxes, in cents.
	TaxesAmount int64
	// TotalAmount is Amount plus TaxesAmount.
	TotalAmount int64
}

// Usage prices, for each card of the contract with the external ID
// effective at the timestamp, the billing window open at that instant,
// through the code that invoices it (lago Contracts::CurrentUsageService).
// It reads the active contract, else the pending one, which has no usage
// yet; there is no current usage of a terminated contract. A tax
// provider's failure is a [kernel.TaxProviderFailure].
//
// source: app/services/contracts/current_usage_service.rb:19-156, app/controllers/api/v2/contracts/usage_controller.rb:10-26
func (s *Service) Usage(ctx context.Context, org core.OrganizationID, externalID string, in UsageInput) (*Usage, error) {
	if t := in.Filters.ProductType; t != "" && !t.Valid() {
		return nil, fieldError("product_type", CodeValueIsInvalid)
	}
	ts := in.Timestamp
	if ts.IsZero() {
		ts = s.d.Now()
	}
	var out *Usage
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		ct, err := r.Contracts.GetTerminatable(ctx, org, externalID)
		if errors.Is(err, core.ErrNotFound) {
			return core.NotFound(Resource)
		}
		if err != nil {
			return fmt.Errorf("load contract %s: %w", externalID, err)
		}
		cenv, err := customerEnv(ctx, r, ct)
		if err != nil {
			return err
		}
		out = &Usage{Contract: ct, Customer: cenv.Customer}
		var plan *catalog.Plan
		if !ct.PlanID.IsZero() {
			if plan, err = r.Plans.Get(ctx, org, ct.PlanID); err != nil {
				return fmt.Errorf("load plan %s: %w", ct.PlanID, err)
			}
		}
		out.Currency = currencyOf(plan, cenv)
		if ct.Status == subscription.StatusPending {
			// A pending contract has not started billing.
			return nil
		}
		if out.RateCards, err = s.cardUsages(ctx, r, ct, cenv, ts, in.Filters); err != nil {
			return err
		}
		var all []*invoice.Fee
		for _, u := range out.RateCards {
			all = append(all, u.Fees...)
		}
		if !in.SkipTaxes && len(all) > 0 {
			// Never stored: it only carries what the taxes are computed
			// with.
			inv := kernel.NewInvoice(s.d, cenv, kernel.InvoiceKind{Type: invoice.TypeContract}, out.Currency, ts)
			inv.IssuingDate = cenv.Today(ts)
			for _, f := range all {
				f.InvoiceID = inv.ID
			}
			if _, err := kernel.NewTaxResolver(r, cenv).Compute(ctx, s.d, kernel.TaxInput{Invoice: inv, Fees: all, Draft: true, Inline: true}); err != nil {
				return err
			}
		}
		for _, u := range out.RateCards {
			out.Amount += u.Amount()
			out.TaxesAmount += u.TaxesAmount()
		}
		out.TotalAmount = out.Amount + out.TaxesAmount
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// cardUsages prices the open window of each card of ct effective on the
// local day of ts and matching the filters.
//
// source: app/services/contracts/current_usage_service.rb:67-140
func (s *Service) cardUsages(ctx context.Context, r port.Repos, ct *subscription.Subscription, cenv *kernel.CustomerEnv, ts time.Time, flt UsageFilters) ([]RateCardUsage, error) {
	org := ct.OrganizationID
	loc := cenv.Location
	// The cards starting before the contract ends.
	cards, err := r.ContractRateCards.ListBeforeContractEnd(ctx, org, ct.ID)
	if err != nil {
		return nil, fmt.Errorf("list rate cards of %s: %w", ct.ID, err)
	}
	rcs := map[core.RateCardID]*catalog.RateCard{}
	for _, c := range cards {
		if _, ok := rcs[c.RateCardID]; ok {
			continue
		}
		rc, err := r.RateCards.Get(ctx, org, c.RateCardID)
		if err != nil {
			return nil, fmt.Errorf("load rate card %s: %w", c.RateCardID, err)
		}
		rcs[c.RateCardID] = rc
	}
	slices.SortStableFunc(cards, func(a, b *subscription.RateCard) int {
		return cmp.Or(a.EffectiveDate.Compare(b.EffectiveDate),
			a.CreatedAt.Compare(b.CreatedAt),
			cmp.Compare(a.ID.String(), b.ID.String()))
	})
	// The latest version of each product and filter effective on the day
	// (lago ContractRateCards::SelectEffectiveService).
	type groupKey struct {
		product core.ProductID
		filter  core.ProductFilterID
	}
	day := core.DateOf(ts, loc)
	selected := map[groupKey]*subscription.RateCard{}
	var order []groupKey
	for _, c := range cards {
		if c.EffectiveDate.After(day) {
			continue
		}
		rc := rcs[c.RateCardID]
		k := groupKey{product: rc.ProductID, filter: rc.ProductFilterID}
		if _, ok := selected[k]; !ok {
			order = append(order, k)
		}
		selected[k] = c
	}
	var out []RateCardUsage
	for _, k := range order {
		card := selected[k]
		u, err := s.cardUsage(ctx, r, ct, cenv, card, rcs[card.RateCardID], ts, flt)
		if err != nil {
			return nil, err
		}
		if u != nil {
			out = append(out, *u)
		}
	}
	slices.SortStableFunc(out, func(a, b RateCardUsage) int {
		return cmp.Or(a.Segment.StartedAt.Compare(b.Segment.StartedAt),
			a.Segment.EndedAt.Compare(b.Segment.EndedAt),
			cmp.Compare(a.RateCard.Code, b.RateCard.Code))
	})
	return out, nil
}

// cardUsage prices the window of card open at ts, or returns nil when the
// card does not match the filters, has no rates or no window covers ts.
//
// source: app/services/contracts/current_usage_service.rb:87-140
func (s *Service) cardUsage(ctx context.Context, r port.Repos, ct *subscription.Subscription, cenv *kernel.CustomerEnv, card *subscription.RateCard, rc *catalog.RateCard, ts time.Time, flt UsageFilters) (*RateCardUsage, error) {
	org := ct.OrganizationID
	p, err := r.Products.Get(ctx, org, rc.ProductID)
	if err != nil {
		return nil, fmt.Errorf("load product %s: %w", rc.ProductID, err)
	}
	u := &RateCardUsage{Card: card, RateCard: rc, Product: p}
	if !rc.ProductFilterID.IsZero() {
		if u.Filter, err = r.ProductFilters.Get(ctx, org, rc.ProductFilterID); err != nil {
			return nil, fmt.Errorf("load product filter %s: %w", rc.ProductFilterID, err)
		}
	}
	filterCode := ""
	if u.Filter != nil {
		filterCode = u.Filter.Code
	}
	if !matches(flt.RateCardCode, rc.Code) || !matches(flt.ProductCode, p.Code) ||
		!matches(flt.ProductFilterCode, filterCode) || !matches(string(flt.ProductType), string(p.ProductType)) {
		return nil, nil
	}
	sch, err := buildScheduleFrom(ctx, r, ct, cenv.Location, card, false)
	if nf := (*core.NotFoundError)(nil); errors.As(err, &nf) && nf.Resource == ResourceRate {
		// A card without rates has no usage.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	seg := sch.SegmentCovering(ts)
	if seg == nil {
		return nil, nil
	}
	if u.Segment, err = s.segmentRow(ct, card, sch, *seg, subscription.SegmentPending, s.d.Now()); err != nil {
		return nil, err
	}
	if seg.PhaseCode != "" {
		phases, err := r.ContractRateCards.ListPhases(ctx, org, card.ID)
		if err != nil {
			return nil, fmt.Errorf("list phases of %s: %w", card.ID, err)
		}
		if i := slices.IndexFunc(phases, func(ph *catalog.RatePhase) bool { return ph.Code == seg.PhaseCode }); i >= 0 {
			u.Phase = phases[i]
		}
	}
	if !p.ProductCategoryID.IsZero() {
		if u.Category, err = r.ProductCategories.Get(ctx, org, p.ProductCategoryID); err != nil {
			return nil, fmt.Errorf("load product category %s: %w", p.ProductCategoryID, err)
		}
	}
	if p.ProductType == catalog.ProductTypeMetered {
		if u.Metric, err = r.Metrics.Get(ctx, org, p.BillableMetricID); err != nil {
			return nil, fmt.Errorf("load metric of product %s: %w", p.ID, err)
		}
	}
	ps := fees.ProductSegment{
		Segment: u.Segment, Contract: ct, Card: card, RateCard: rc, Product: p, Location: cenv.Location, CurrentUsage: true,
	}
	// A placeholder invoice, never stored, that the fees reference.
	inv := &invoice.Invoice{OrganizationID: org, CustomerID: ct.CustomerID, Currency: u.Segment.Currency}
	if u.Fees, err = fees.New(s.d).ProductFees(ctx, r, inv, ps); err != nil {
		return nil, err
	}
	return u, nil
}

// matches reports whether the filter value want is empty or is got.
func matches(want, got string) bool { return want == "" || want == got }
