package fees

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/metering"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period/schedule"
	"github.com/tanvoxyz/tanvo/libs/pricing"
)

// ProductSegment is a billing segment of a contract rate card with what
// pricing it needs.
type ProductSegment struct {
	// Segment is the billing segment.
	Segment *subscription.BillingSegment
	// Contract is the segment's contract.
	Contract *subscription.Subscription
	// Card is the contract rate card the segment prices.
	Card *subscription.RateCard
	// RateCard is the applied rate card.
	RateCard *catalog.RateCard
	// Product is the rate card's product.
	Product *catalog.Product
	// Location is the customer's time zone.
	Location *time.Location
	// Events, when not nil, is what the events of the segment's invoice
	// group hold: a metered segment none of them reaches is priced
	// without reading its events.
	Events *SegmentEvents
	// MaxTimestamp, when set, caps the events a metered segment reads
	// (inclusive): the instant before the segment starts, for a recurring
	// in-advance segment invoiced at renewal (see
	// [RecurringAdvanceInvoiceable]).
	MaxTimestamp time.Time
	// CurrentUsage prices the segment's usage so far for current usage
	// (lago Fees::ChargeService in the current_usage context): no
	// true-up, the current usage units of an in-advance or prorating
	// card, a product filter's fee only with units, nothing read from the
	// invoice, and empty fees kept.
	CurrentUsage bool
}

// RecurringAdvanceInvoiceable reports whether a segment of rate card rc
// over product p of metric m is invoiced at renewal, priced on the usage
// carried over from before it starts: billed in advance, metered, shown
// on invoices, of a recurring metric (lago
// BillingSegment#recurring_advance_invoiceable?). m is nil for a fixed
// product.
//
// source: app/models/billing_segment.rb:67-73
func RecurringAdvanceInvoiceable(rc *catalog.RateCard, p *catalog.Product, m *catalog.BillableMetric) bool {
	return rc.BillingTiming == catalog.BillingTimingAdvance && p.ProductType == catalog.ProductTypeMetered &&
		rc.DisplayOnInvoice && m != nil && m.Recurring
}

// productRate is the rate a segment is priced with: the phase's override,
// else the rate card rate.
type productRate struct {
	minAmount      int64
	conversionRate *money.Decimal
}

// segmentPricing is a segment with its rate and pricing currency.
type segmentPricing struct {
	ProductSegment
	rate productRate
	cur  pricingCurrency
	days int
}

// chargesDuration sets the charges duration of sp, a segment of a
// product of metric m, to the full anchored cycle when its rate card
// prorates a recurring metric: the segment's days over its positive
// proration ratio, rounded half away from zero (lago
// Fees::ChargeService::Sources::BillingSegment#duration_in_days). The
// service window stays the segment.
//
// source: app/services/fees/charge_service/sources/billing_segment.rb:156-164
func (sp *segmentPricing) chargesDuration(m *catalog.BillableMetric) {
	ratio := sp.Segment.ProrationRatio
	if !sp.RateCard.Proration || !m.Recurring || !ratio.IsPositive() {
		return
	}
	if days, ok := money.NewFromInt(int64(sp.days)).Div(ratio).Round(0, money.HalfUp).Int64(); ok {
		sp.days = int(days)
	}
}

// rateNotFound is the failure of a segment whose rate is gone (lago
// not_found_failure!(resource: "rate")).
func rateNotFound() error { return core.NotFound("rate") }

// loadSegment resolves the rate and the pricing currency of ps.
//
// source: app/models/billing_segment.rb:98-122
func loadSegment(ctx context.Context, r port.Repos, ps ProductSegment) (*segmentPricing, error) {
	seg := ps.Segment
	org := seg.OrganizationID
	sp := &segmentPricing{ProductSegment: ps, days: schedule.DaysBetween(seg.StartedAt, seg.EndedAt, ps.Location)}
	if !seg.RatePhaseID.IsZero() {
		phases, err := r.ContractRateCards.ListPhases(ctx, org, ps.Card.ID)
		if err != nil {
			return nil, fmt.Errorf("list phases of %s: %w", ps.Card.ID, err)
		}
		i := slices.IndexFunc(phases, func(p *catalog.RatePhase) bool { return p.ID == seg.RatePhaseID })
		if i < 0 || phases[i].Override == nil {
			return nil, rateNotFound()
		}
		o := phases[i].Override
		sp.rate = productRate{minAmount: o.MinAmount, conversionRate: o.PricingUnitConversionRate}
	} else {
		rt, err := r.Rates.Get(ctx, org, seg.RateCardRateID)
		if errors.Is(err, core.ErrNotFound) {
			return nil, rateNotFound()
		}
		if err != nil {
			return nil, fmt.Errorf("load rate %s: %w", seg.RateCardRateID, err)
		}
		sp.rate = productRate{minAmount: rt.MinAmount, conversionRate: rt.PricingUnitConversionRate}
	}
	sp.cur = pricingCurrency{fiat: seg.Currency, unit: seg.Currency}
	if !seg.PricingUnitID.IsZero() {
		pu, err := r.PricingUnits.Get(ctx, org, seg.PricingUnitID)
		if err != nil {
			return nil, fmt.Errorf("load pricing unit %s: %w", seg.PricingUnitID, err)
		}
		unit, err := money.NewCustomCurrency(pu.Code, pu.Name, catalog.PricingUnitExponent)
		if err != nil {
			return nil, fmt.Errorf("pricing unit %s: %w", pu.ID, err)
		}
		if sp.rate.conversionRate == nil {
			return nil, fmt.Errorf("segment %s: %w: no pricing unit conversion rate", seg.ID, core.ErrInvalidValue)
		}
		sp.cur.unit, sp.cur.pricingUnit = unit, pu
		sp.cur.applied = &pricing.AppliedPricingUnit{Unit: unit, ConversionRate: *sp.rate.conversionRate}
	}
	return sp, nil
}

// proratedMinimum returns the segment's minimum prorated by its ratio, in
// minor units of the pricing unit when the card has one (lago
// BillingSegment#prorated_min_amount_cents).
//
// source: app/models/billing_segment.rb:114-122
func (sp *segmentPricing) proratedMinimum() money.Decimal {
	m := money.NewFromInt(sp.rate.minAmount).Mul(sp.Segment.ProrationRatio)
	if sp.cur.applied == nil {
		return m
	}
	return m.Div(sp.cur.fiat.SubunitToUnit()).Div(sp.cur.applied.ConversionRate).Mul(sp.cur.unit.SubunitToUnit())
}

// structure returns the pricing structure of the segment's rate (lago
// ChargeModels::PricingStructure.from_billing_segment).
//
// source: app/services/charge_models/pricing_structure.rb:43-55
func (sp *segmentPricing) structure(props pricing.Properties) pricing.PricingStructure {
	return pricing.PricingStructure{Properties: props, Prorated: sp.RateCard.Proration, Currency: sp.cur.unit, ProductCatalog: true}
}

// properties decodes the segment's rate properties.
func (sp *segmentPricing) properties() (pricing.Properties, error) {
	seg := sp.Segment
	props, err := pricing.DecodeProperties(pricing.ChargeModel(seg.RateModel), seg.RateProperties.Raw())
	if err != nil {
		return nil, fmt.Errorf("properties of segment %s: %w", seg.ID, err)
	}
	return props, nil
}

// newProductFee returns a product fee of the segment on inv, with its period
// boundaries (lago BillingPeriodBoundaries#to_contract_fee_properties),
// paid in advance when the rate card bills in advance.
//
// source: app/services/billing_segments/fees/compute_service.rb:46
func (s *Service) newProductFee(sp *segmentPricing, inv *invoice.Invoice) *invoice.Fee {
	seg := sp.Segment
	now := s.d.Now()
	return &invoice.Fee{
		ID:                     core.NewID[core.FeeID](s.d.IDs),
		OrganizationID:         seg.OrganizationID,
		InvoiceID:              inv.ID,
		SubscriptionID:         seg.SubscriptionID,
		Type:                   core.FeeTypeProduct,
		SubscriptionRateCardID: seg.RateCardID,
		ProductID:              sp.Product.ID,
		RateCardRateID:         seg.RateCardRateID,
		RatePhaseID:            seg.RatePhaseID,
		PreciseAmount:          money.Zero,
		PreciseUnitAmount:      money.Zero,
		Units:                  money.Zero,
		TotalAggregatedUnits:   money.Zero,
		TaxesPreciseAmount:     money.Zero,
		TaxesRate:              money.Zero,
		Currency:               seg.Currency,
		PayInAdvance:           sp.RateCard.BillingTiming == catalog.BillingTimingAdvance,
		Invoiceable:            true,
		PaymentStatus:          invoice.FeePaymentStatusPending,
		Properties: invoice.FeeProperties{
			From: seg.StartedAt, To: seg.EndedAt,
			ChargesFrom: seg.StartedAt, ChargesTo: seg.EndedAt,
			Timestamp: seg.BillingAt, ChargesDurationDays: sp.days,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// productTrueUp returns the true-up fee of parent when the usage used (and its
// precise counterpart) is below the segment's prorated minimum, nil
// otherwise (lago Fees::CreateTrueUpService with a billing segment).
//
// source: app/services/fees/create_true_up_service.rb:17-41, :54-64
func (s *Service) productTrueUp(sp *segmentPricing, parent *invoice.Fee, used, precise money.Decimal) (*invoice.Fee, error) {
	minimum := sp.proratedMinimum()
	amounts, err := pricing.ComputeAmounts(pricing.AmountsInput{
		Currency:    sp.cur.fiat,
		PricingUnit: sp.cur.applied,
		TrueUp:      &pricing.TrueUp{ProratedMinimum: &minimum, UsedAmountCents: &used, UsedPreciseAmountCents: &precise},
	})
	if err != nil {
		return nil, fmt.Errorf("true-up of segment %s: %w", sp.Segment.ID, err)
	}
	if amounts.TrueUp == nil {
		return nil, nil
	}
	clone := invoice.CloneFee(*parent)
	f := &clone
	f.ID = core.NewID[core.FeeID](s.d.IDs)
	setAmount(f, amounts.TrueUp, sp.cur.pricingUnit)
	f.Units, f.TotalAggregatedUnits = money.One, money.One
	f.EventsCount = 0
	f.ProductFilterID = core.ProductFilterID{}
	f.Properties.ProductFilterValues = nil
	f.TrueUpParentFeeID = parent.ID
	return f, nil
}

// ProductFees returns the fees of the billing segment ps on inv (domain
// §21.4), not stored: for a fixed product, the fee of the card's units
// prorated by the segment's ratio and its true-up; for a metered one, the
// fees of the usage the segment covers, per pricing group, and their
// true-up, without the empty ones. A metered segment whose fees inv
// already holds (same card and period) returns them (fee identity).
func (s *Service) ProductFees(ctx context.Context, r port.Repos, inv *invoice.Invoice, ps ProductSegment) ([]*invoice.Fee, error) {
	sp, err := loadSegment(ctx, r, ps)
	if err != nil {
		return nil, err
	}
	if ps.Product.ProductType == catalog.ProductTypeFixed {
		return s.fixedProductFees(sp, inv)
	}
	return s.meteredProductFees(ctx, r, sp, inv)
}

// fixedProductFees prices the card's units over a fixed product's
// segment (lago BillingSegments::Fees::ComputeService).
//
// source: app/services/billing_segments/fees/compute_service.rb:15-131
func (s *Service) fixedProductFees(sp *segmentPricing, inv *invoice.Invoice) ([]*invoice.Fee, error) {
	props, err := sp.properties()
	if err != nil {
		return nil, err
	}
	units := money.Zero
	if sp.Card.Units != nil {
		units = *sp.Card.Units
	}
	prorated := units.Mul(sp.Segment.ProrationRatio)
	zero := money.Zero
	agg := pricing.AggregationResult{
		Units: prorated, CurrentUsageUnits: &prorated, FullUnits: &units, Count: 1, PreciseTotalAmountCents: &zero,
	}
	res, err := pricing.Apply(sp.structure(props), agg, pricing.ApplyOptions{})
	if err != nil {
		return nil, fmt.Errorf("price segment %s: %w", sp.Segment.ID, err)
	}
	minimum := sp.proratedMinimum()
	amounts, err := pricing.ComputeAmounts(pricing.AmountsInput{
		Currency: sp.cur.fiat, Result: &res, PricingUnit: sp.cur.applied,
		TrueUp: &pricing.TrueUp{ProratedMinimum: &minimum},
	})
	if err != nil {
		return nil, fmt.Errorf("amounts of segment %s: %w", sp.Segment.ID, err)
	}
	f := s.newProductFee(sp, inv)
	setAmount(f, amounts.Amount, sp.cur.pricingUnit)
	f.Units = units
	if f.AmountDetails, err = details(res.Details); err != nil {
		return nil, err
	}
	out := []*invoice.Fee{f}
	if amounts.TrueUp != nil && !sp.CurrentUsage {
		clone := invoice.CloneFee(*f)
		t := &clone
		t.ID = core.NewID[core.FeeID](s.d.IDs)
		setAmount(t, amounts.TrueUp, sp.cur.pricingUnit)
		t.Units = money.One
		t.TrueUpParentFeeID = f.ID
		out = append(out, t)
	}
	return out, nil
}

// meteredProductFees aggregates and prices the usage of a metered
// product's segment (lago Fees::ChargeService with a billing segment
// source, in the finalize context).
//
// source: app/services/fees/charge_service.rb:43-75, :292-366, :393-414, app/services/fees/charge_service/sources/billing_segment.rb
func (s *Service) meteredProductFees(ctx context.Context, r port.Repos, sp *segmentPricing, inv *invoice.Invoice) ([]*invoice.Fee, error) {
	if !sp.CurrentUsage {
		if existing, err := billedSegmentFees(ctx, r, inv, sp.Segment); err != nil || len(existing) > 0 {
			return existing, err
		}
	}
	org := sp.Segment.OrganizationID
	m, err := r.Metrics.Get(ctx, org, sp.Product.BillableMetricID)
	if err != nil {
		return nil, fmt.Errorf("load metric of product %s: %w", sp.Product.ID, err)
	}
	sp.chargesDuration(m)
	filters, err := r.ProductFilters.ListAll(ctx, org, sp.Product.ID)
	if err != nil {
		return nil, fmt.Errorf("list filters of product %s: %w", sp.Product.ID, err)
	}
	var selected *catalog.ProductFilter
	if id := sp.RateCard.ProductFilterID; !id.IsZero() {
		if selected, err = r.ProductFilters.Get(ctx, org, id); err != nil {
			return nil, fmt.Errorf("load product filter %s: %w", id, err)
		}
		if emptyFilter(selected) {
			return nil, nil
		}
	}
	priced, err := PricedProductFilters(ctx, r, sp.ProductSegment)
	if err != nil {
		return nil, err
	}
	props, err := sp.properties()
	if err != nil {
		return nil, err
	}
	metric := kernel.MeteringMetricFilters(m)
	seg := sp.Segment
	req := metering.Request{
		Metric:         kernel.MeteringMetric(m),
		OrganizationID: org.String(),
		SubscriptionID: sp.Contract.ExternalID,
		From:           seg.StartedAt,
		To:             kernel.MeteringTo(seg.EndedAt),
		PeriodDays:     sp.days,
		Location:       sp.Location,
		Filter:         ProductFilterScope(filters, metric, selected, priced),
		GroupBy:        props.Groups().PricingGroupKeys,
		Prorated:       sp.RateCard.Proration,
		Dynamic:        seg.RateModel == catalog.ChargeModel(pricing.Dynamic),
		MaxTimestamp:   sp.MaxTimestamp,
	}
	if sp.CurrentUsage {
		req.CurrentUsage = true
		req.PayInAdvance = sp.RateCard.BillingTiming == catalog.BillingTimingAdvance
	}
	req.BypassAggregation = sp.Events.bypass(sp.ProductSegment, m, filters, metric, selected)
	if p, ok := props.(pricing.PercentageProperties); ok {
		req.FreeUnitsPerEvents = int(p.FreeUnitsPerEvents)
		req.FreeUnitsPerTotalAggregation = deref(p.FreeUnitsPerTotalAggregation)
	}
	agg, err := s.aggregateProduct(ctx, sp, props, req)
	if err != nil {
		return nil, err
	}
	res, err := pricing.Apply(sp.structure(props), agg, pricing.ApplyOptions{})
	if err != nil {
		return nil, fmt.Errorf("price segment %s: %w", seg.ID, err)
	}
	var fs []*invoice.Fee
	for _, gr := range res.GroupResults() {
		amounts, err := pricing.ComputeAmounts(pricing.AmountsInput{Currency: sp.cur.fiat, Result: &gr, PricingUnit: sp.cur.applied})
		if err != nil {
			return nil, fmt.Errorf("amounts of segment %s: %w", seg.ID, err)
		}
		if gr.Units.IsNegative() || gr.Amount.IsNegative() {
			gr.Units, gr.FullUnits = money.Zero, nil
		}
		if sp.CurrentUsage && selected != nil && gr.Units.IsZero() {
			// source: app/services/fees/charge_service.rb:225-227
			continue
		}
		units := gr.Units
		switch {
		case sp.CurrentUsage && (req.PayInAdvance || sp.RateCard.Proration):
			// source: app/services/fees/charge_service.rb:311-312
			units = deref(firstNonNil(gr.CurrentUsageUnits, &gr.Units))
		case sp.RateCard.Proration:
			units = deref(firstNonNil(gr.FullUnits, &gr.Units))
		}
		f := s.newProductFee(sp, inv)
		if selected != nil {
			f.ProductFilterID = selected.ID
			f.Properties.ProductFilterValues = ProductFilterValues(selected)
		}
		setAmount(f, amounts.Amount, sp.cur.pricingUnit)
		f.Units = units
		f.TotalAggregatedUnits = deref(firstNonNil(gr.TotalAggregatedUnits, &units))
		f.EventsCount = gr.Count
		f.GroupedBy = gr.GroupedBy
		if f.AmountDetails, err = details(gr.Details); err != nil {
			return nil, err
		}
		fs = append(fs, f)
	}
	if sp.CurrentUsage {
		// source: app/services/fees/charge_service.rb:47
		return fs, nil
	}
	if fs, err = s.addProductTrueUp(sp, fs); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(fs, func(f *invoice.Fee) bool { return !keepProductFee(f, fs) }), nil
}

// aggregateProduct aggregates the segment's usage for pricing, with the
// per-event values the model needs.
func (s *Service) aggregateProduct(ctx context.Context, sp *segmentPricing, props pricing.Properties, req metering.Request) (pricing.AggregationResult, error) {
	m, err := metering.Aggregate(ctx, s.d.Events, req)
	if err != nil {
		return pricing.AggregationResult{}, fmt.Errorf("aggregate segment %s: %w", sp.Segment.ID, err)
	}
	agg := aggregationOf(m)
	perEvent := false
	switch p := props.(type) {
	case pricing.PercentageProperties:
		perEvent = p.PerTransactionMinAmount != nil || p.PerTransactionMaxAmount != nil
	case pricing.GraduatedProperties:
		perEvent = sp.RateCard.Proration
	}
	if perEvent {
		if agg.PerEvent, err = s.perEvent(ctx, req, nil); err != nil {
			return pricing.AggregationResult{}, err
		}
	}
	if len(req.GroupBy) > 0 {
		agg.Groups = make([]pricing.AggregationResult, 0, len(m.Grouped))
		for _, g := range m.Grouped {
			ga := aggregationOf(g)
			if perEvent {
				if ga.PerEvent, err = s.perEvent(ctx, req, g.Groups); err != nil {
					return pricing.AggregationResult{}, err
				}
			}
			agg.Groups = append(agg.Groups, ga)
		}
	}
	return agg, nil
}

// addProductTrueUp appends the true-up of the segment's minimum to fs,
// cloned from the fee of the rate card's filter (lago
// Fees::ChargeService#init_true_up_fee).
//
// source: app/services/fees/charge_service.rb:368-391
func (s *Service) addProductTrueUp(sp *segmentPricing, fs []*invoice.Fee) ([]*invoice.Fee, error) {
	i := slices.IndexFunc(fs, func(f *invoice.Fee) bool { return f.ProductFilterID == sp.RateCard.ProductFilterID })
	if i < 0 {
		return fs, nil
	}
	used, precise := money.Zero, money.Zero
	for _, f := range fs {
		if sp.cur.applied != nil {
			if f.PricingUnitUsage != nil {
				used = used.Add(f.PricingUnitUsage.Amount)
				precise = precise.Add(f.PricingUnitUsage.PreciseAmount)
			}
			continue
		}
		used = used.Add(kernel.Cents(f.Amount))
		precise = precise.Add(f.PreciseAmount)
	}
	t, err := s.productTrueUp(sp, fs[i], used, precise)
	if err != nil || t == nil {
		return fs, err
	}
	return append(fs, t), nil
}

// keepProductFee reports whether a metered product fee is stored: it has
// units, an amount or events, is a true-up or has one (lago
// Fees::ChargeService#should_persist_fee?).
//
// source: app/services/fees/charge_service.rb:342-350
func keepProductFee(f *invoice.Fee, all []*invoice.Fee) bool {
	if !f.Units.IsZero() || f.Amount != 0 || f.EventsCount != 0 || !f.TrueUpParentFeeID.IsZero() {
		return true
	}
	return slices.ContainsFunc(all, func(o *invoice.Fee) bool { return o.TrueUpParentFeeID == f.ID })
}

// billedSegmentFees returns the fees inv already holds for the segment's
// card and period (lago Fees::ChargeService#already_billed_segment? and
// Fee.matching_contract_period).
//
// source: app/services/fees/charge_service.rb:407-426
func billedSegmentFees(ctx context.Context, r port.Repos, inv *invoice.Invoice, seg *subscription.BillingSegment) ([]*invoice.Fee, error) {
	fs, err := r.Fees.ListByInvoice(ctx, inv.OrganizationID, inv.ID)
	if err != nil {
		return nil, fmt.Errorf("list fees of invoice %s: %w", inv.ID, err)
	}
	return slices.DeleteFunc(fs, func(f *invoice.Fee) bool {
		return f.SubscriptionRateCardID != seg.RateCardID ||
			!f.Properties.ChargesFrom.Equal(seg.StartedAt) || !f.Properties.ChargesTo.Equal(seg.EndedAt)
	}), nil
}

// ProductFilterScope returns the events a rate card of a metered product
// bills: those matching the values of its filter (every value of a
// metric filter for a value left open; no constraint for a card pricing
// the whole product), less those of every overlapping filter of the
// product that takes precedence over it, which bills them (lago
// Events::BillingPeriodFilters::MatchingAndIgnoredService over a billing
// segment target). Precedence is the charge filters'
// ([metering.ComparePrecedence]) after a first rule: a filter priced names one the
// segment's contract prices (see [PricedProductFilters]), which goes
// before one it does not; the default bucket comes after every filter.
//
// source: app/services/events/billing_period_filters/matching_and_ignored_service.rb, app/services/events/billing_period_filters/sources/billing_segment.rb, app/models/concerns/filter_precedence.rb
func ProductFilterScope(filters []*catalog.ProductFilter, metric []metering.MetricFilter, selected *catalog.ProductFilter, priced map[core.ProductFilterID]bool) metering.Filter {
	target := metering.ChargeFilter{Rank: 1}
	if selected != nil {
		target = rankedFilter(selected, metric, priced)
	}
	return metering.FilterScope(rankedFilters(filters, metric, priced), metric, target)
}

// rankedFilters returns filters as charge filters ranked for a contract
// pricing priced.
func rankedFilters(filters []*catalog.ProductFilter, metric []metering.MetricFilter, priced map[core.ProductFilterID]bool) []metering.ChargeFilter {
	out := make([]metering.ChargeFilter, 0, len(filters))
	for _, f := range filters {
		out = append(out, rankedFilter(f, metric, priced))
	}
	return out
}

// rankedFilter returns f as a charge filter with its values expanded,
// ranked first when priced holds it.
//
// source: app/services/events/billing_period_filters/sources/billing_segment.rb:17-21
func rankedFilter(f *catalog.ProductFilter, metric []metering.MetricFilter, priced map[core.ProductFilterID]bool) metering.ChargeFilter {
	rank := 1
	if priced[f.ID] {
		rank = 0
	}
	return metering.ChargeFilter{ID: f.ID.String(), Values: filterValues(f, metric), CreatedAt: f.CreatedAt, Rank: rank}
}

// emptyFilter reports whether f constrains no key: it matches no event
// and has no bucket to bill.
//
// source: app/services/events/billing_period_filters/sources/filter_source.rb:14-15
func emptyFilter(f *catalog.ProductFilter) bool { return len(f.Values) == 0 }

// PricedProductFilters returns the filters of the segment's product its
// contract prices: those of the rate cards of the contract's kept cards
// effective on a day of the segment, in the customer's time zone (lago
// BillingSegment#priced_product_filter_ids).
//
// source: app/models/billing_segment.rb:85-99
func PricedProductFilters(ctx context.Context, r port.Repos, ps ProductSegment) (map[core.ProductFilterID]bool, error) {
	org := ps.Segment.OrganizationID
	cards, err := r.ContractRateCards.ListBySubscription(ctx, org, ps.Contract.ID)
	if err != nil {
		return nil, fmt.Errorf("list rate cards of contract %s: %w", ps.Contract.ID, err)
	}
	from := core.DateOf(ps.Segment.StartedAt, ps.Location)
	to := core.DateOf(kernel.MeteringTo(ps.Segment.EndedAt), ps.Location)
	out := map[core.ProductFilterID]bool{}
	for _, c := range cards {
		if c.EffectiveDate.Before(from) || c.EffectiveDate.After(to) {
			continue
		}
		rc, err := r.RateCards.Get(ctx, org, c.RateCardID)
		if err != nil {
			return nil, fmt.Errorf("load rate card %s: %w", c.RateCardID, err)
		}
		if rc.ProductID == ps.Product.ID && !rc.ProductFilterID.IsZero() {
			out[rc.ProductFilterID] = true
		}
	}
	return out, nil
}

// filterValues returns the values of f by key, a value left open standing
// for every value of the metric filter (lago
// ProductFilter#to_h_with_all_values).
//
// source: app/models/product_filter.rb:44-51
func filterValues(f *catalog.ProductFilter, metric []metering.MetricFilter) map[string][]string {
	out := map[string][]string{}
	for _, v := range f.Values {
		if v.Value != nil {
			out[v.Key] = append(out[v.Key], *v.Value)
			continue
		}
		for _, m := range metric {
			if m.Key == v.Key {
				out[v.Key] = append(out[v.Key], m.Values...)
				break
			}
		}
		if _, ok := out[v.Key]; !ok {
			out[v.Key] = nil
		}
	}
	return out
}

// ProductFilterValues returns the values of f by metric filter key, a nil
// value standing for every value of the key (lago ProductFilter#to_h): what
// a fee billed on f stores; nil without a filter.
//
// source: app/models/product_filter.rb:38-42
func ProductFilterValues(f *catalog.ProductFilter) map[string][]*string {
	if f == nil {
		return nil
	}
	out := map[string][]*string{}
	for _, v := range f.Values {
		var value *string
		if v.Value != nil {
			value = new(*v.Value)
		}
		out[v.Key] = append(out[v.Key], value)
	}
	return out
}
