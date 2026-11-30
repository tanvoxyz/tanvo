package contracts_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/contracts"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/tax"
)

// feb returns an instant of February 2027 in UTC.
func feb(day int, hm ...int) time.Time { return billingtest.Date(2027, time.February, day, hm...) }

// usageFixture is lago's current usage setup: an active contract started
// on 1 January 2027 with an arrears card of a metered product of a count
// metric at 2 per unit from 1 January, monthly from that day, and events
// on 10 January and 5 February.
type usageFixture struct {
	*advanceFixture
	prod    *catalog.Product
	rc      *catalog.RateCard
	applied *subscription.RateCard
}

// usageSetup changes [newUsageFixture].
type usageSetup struct {
	// loc is the customer's time zone; UTC when nil.
	loc *time.Location
	// status is the contract's; active when empty.
	status subscription.Status
	// effective is the card's effective date; 1 January when zero.
	effective core.Date
	// fixed prices a fixed product of 3 units at 10 instead.
	fixed bool
	// contract changes the contract before the card is applied.
	contract func(*subscription.Subscription)
}

// newUsageFixture returns the fixture of the setup.
func newUsageFixture(t *testing.T, c usageSetup) *usageFixture {
	t.Helper()
	loc := c.loc
	if loc == nil {
		loc = time.UTC
	}
	status := c.status
	if status == "" {
		status = subscription.StatusActive
	}
	f := &usageFixture{advanceFixture: newAdvanceFixture(t, loc, status)}
	if c.contract != nil {
		c.contract(f.ct)
		f.h.Do(func(ctx context.Context, r port.Repos) error { return r.Subscriptions.Update(ctx, f.ct) })
	}
	day := c.effective
	if day.IsZero() {
		day = core.DateOf(jan(1), time.UTC)
	}
	if c.fixed {
		f.prod = f.fixedProduct(t, "seats")
		f.rc = f.card(t, "seats-card", f.prod, nil, catalog.BillingTimingArrears, rate{"seats-rate", jan(1), "10"})
		f.applied = f.attachUnits(f.rc, day, money.NewFromInt(3))
	} else {
		f.prod = f.product(t, "calls-product", f.metric)
		f.rc = f.card(t, "calls-card", f.prod, nil, catalog.BillingTimingArrears, rate{"calls-rate", jan(1), "2"})
		f.applied = f.attach(f.rc, day)
	}
	for _, ts := range []time.Time{jan(10), feb(5)} {
		f.h.Event(f.ct, f.metric.Code, ts)
	}
	return f
}

// fixedProduct creates a fixed product.
func (f *usageFixture) fixedProduct(t *testing.T, code string) *catalog.Product {
	t.Helper()
	p, err := f.cards.CreateProduct(t.Context(), f.h.OrgID(), products.ProductInput{Code: code, Name: code, ProductType: catalog.ProductTypeFixed})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}
	return p
}

// attachUnits applies the card to the contract from the day with the
// units.
func (f *usageFixture) attachUnits(c *catalog.RateCard, day core.Date, units money.Decimal) *subscription.RateCard {
	return f.h.ContractRateCard(f.ct, c, func(rc *subscription.RateCard) {
		rc.EffectiveDate, rc.BillingAnchorDate, rc.Units = day, day, &units
	})
}

// usage returns the contract's usage at ts.
func (f *usageFixture) usage(t *testing.T, ts time.Time, in contracts.UsageInput) *contracts.Usage {
	t.Helper()
	u, err := f.usageErr(t, ts, in)
	if err != nil {
		t.Fatalf("Usage() error = %v", err)
	}
	return u
}

// usageErr returns the contract's usage at ts, or its failure.
func (f *usageFixture) usageErr(t *testing.T, ts time.Time, in contracts.UsageInput) (*contracts.Usage, error) {
	t.Helper()
	in.Timestamp = ts
	return f.svc.Usage(t.Context(), f.h.OrgID(), f.ct.ExternalID, in)
}

// describeUsage returns each card's usage as
// "code:from..to:units:amount", in the usage's order.
func describeUsage(u *contracts.Usage) []string {
	out := []string{}
	for _, c := range u.RateCards {
		out = append(out, fmt.Sprintf("%s:%s..%s:%s:%d", c.RateCard.Code,
			c.Segment.StartedAt.UTC().Format("01-02T15"), c.Segment.EndedAt.UTC().Format("01-02T15"), c.Units(), c.Amount()))
	}
	return out
}

// stored returns the number of stored segments and fees of the contract.
func (f *usageFixture) stored() (int, int) {
	segs := billingtest.Read(f.h, func(ctx context.Context, r port.Repos) (int, error) {
		segs, err := r.BillingSegments.ListBySubscription(ctx, f.h.OrgID(), f.ct.ID)
		return len(segs), err
	})
	fees := billingtest.Read(f.h, func(ctx context.Context, r port.Repos) (int, error) {
		fs, err := kernel.All(func(p core.PageRequest) (core.Page[*invoice.Fee], error) {
			return r.Fees.List(ctx, f.h.OrgID(), invoice.FeeFilter{SubscriptionID: f.ct.ID}, p)
		})
		return len(fs), err
	})
	return segs, fees
}

// The open window of each card effective at the timestamp, priced as it
// will be invoiced, and nothing stored.
func TestUsageWindows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		name   string
		setup  usageSetup
		at     time.Time
		in     contracts.UsageInput
		want   []string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:38",
			name:   "prices the window open at the timestamp",
			at:     feb(10, 12), want: []string{"calls-card:02-01T00..03-01T00:1:200"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:56",
			name:   "prices the window open at an earlier timestamp",
			at:     billingtest.Date(2027, time.January, 20, 12), want: []string{"calls-card:01-01T00..02-01T00:1:200"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:67",
			name:   "returns no window for a card not effective yet",
			setup:  usageSetup{effective: core.DateOf(feb(15), time.UTC)},
			at:     feb(10, 12), want: []string{},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:170",
			name:   "returns no window for a pending contract",
			setup:  usageSetup{status: subscription.StatusPending},
			at:     feb(10, 12), want: []string{},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:310",
			name:   "returns no window for a card starting after the contract's end",
			setup: usageSetup{
				effective: core.DateOf(feb(5), time.UTC),
				contract:  func(c *subscription.Subscription) { end := feb(1); c.EndingAt = &end },
			},
			at: feb(10, 12), want: []string{},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:438",
			name:   "prices a fixed card's units for the window",
			setup:  usageSetup{fixed: true},
			at:     feb(10, 12), want: []string{"seats-card:02-01T00..03-01T00:3:3000"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:248",
			name:   "returns no window for a product type no card has",
			in:     contracts.UsageInput{Filters: contracts.UsageFilters{ProductType: catalog.ProductTypeFixed}},
			at:     feb(10, 12), want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, tt.setup)
			segs, fees := f.stored()
			u := f.usage(t, tt.at, tt.in)
			if got := describeUsage(u); !slices.Equal(got, tt.want) {
				t.Errorf("%s: usage got = %v, want = %v", tt.source, got, tt.want)
			}
			var amount int64
			for _, c := range u.RateCards {
				amount += c.Amount()
			}
			if u.Contract.ID != f.ct.ID || u.Amount != amount || u.TaxesAmount != 0 || u.TotalAmount != amount {
				t.Errorf("%s: totals got = %s %d %d %d, want = %s %d 0 %d", tt.source, u.Contract.ID, u.Amount, u.TaxesAmount, u.TotalAmount, f.ct.ID, amount, amount)
			}
			// source: spec/services/contracts/current_usage_service_spec.rb:52
			if s, fs := f.stored(); s != segs || fs != fees {
				t.Errorf("%s: stored segments, fees got = %d, %d, want = %d, %d", tt.source, s, fs, segs, fees)
			}
		})
	}
}

// A newer version of a card supersedes the older one from its effective
// date, also for the filters.
func TestUsageCardVersions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		name   string
		in     contracts.UsageInput
		want   []string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:88",
			name:   "prices the version effective at the timestamp only",
			want:   []string{"calls-card-v2:02-01T00..03-01T00:1:500"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:96",
			name:   "filters on the superseded version",
			in:     contracts.UsageInput{Filters: contracts.UsageFilters{RateCardCode: "calls-card"}},
			want:   []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			v2 := f.card(t, "calls-card-v2", f.prod, nil, catalog.BillingTimingArrears, rate{"calls-v2-rate", feb(1), "5"})
			f.attach(v2, core.DateOf(feb(1), time.UTC))
			if got := describeUsage(f.usage(t, feb(10, 12), tt.in)); !slices.Equal(got, tt.want) {
				t.Errorf("%s: usage got = %v, want = %v", tt.source, got, tt.want)
			}
		})
	}
}

// A phase overriding the rate prices the windows of its cycles.
func TestUsagePhaseOverride(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source     string
		name       string
		at         time.Time
		wantAmount int64
		wantPhase  string
		wantSource string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:113",
			name:   "prices the window with the phase override",
			at:     feb(10, 12), wantAmount: 100, wantPhase: "intro", wantSource: contracts.RateSourcePhaseOverride,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:122",
			name:   "prices the window after the phase with the card's rate",
			at:     billingtest.Date(2027, time.March, 10, 12), wantAmount: 0, wantPhase: "default", wantSource: contracts.RateSourceRate,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			two := 2
			name := "Intro"
			// Replace the card with one of an intro phase of two cycles at
			// 1 per unit, then the default phase.
			f.h.Do(func(ctx context.Context, r port.Repos) error {
				if err := r.ContractRateCards.Discard(ctx, f.h.OrgID(), f.applied.ID, f.h.Now()); err != nil {
					return err
				}
				day := core.DateOf(jan(1), time.UTC)
				next := jan(1)
				c := &subscription.RateCard{
					ID: core.NewID[core.SubscriptionRateCardID](f.h.IDs), OrganizationID: f.h.OrgID(), SubscriptionID: f.ct.ID,
					RateCardID: f.rc.ID, EffectiveDate: day, BillingAnchorDate: day, NextBillingAt: &next, CreatedAt: f.h.Now(), UpdatedAt: f.h.Now(),
				}
				phase := func(code string, pos int, cycles *int, o *catalog.RateOverride, name *string) *catalog.RatePhase {
					return &catalog.RatePhase{
						ID: core.NewID[core.RatePhaseID](f.h.IDs), OrganizationID: f.h.OrgID(), SubscriptionRateCardID: c.ID,
						Code: code, Position: pos, Name: name, BillingIntervalCycleCount: cycles, Override: o, CreatedAt: f.h.Now(), UpdatedAt: f.h.Now(),
					}
				}
				return r.ContractRateCards.Create(ctx, c, []*catalog.RatePhase{
					phase("intro", 1, &two, &catalog.RateOverride{RateModel: catalog.ChargeModelStandard, Properties: catalog.MustProperties(`{"amount":"1"}`)}, &name),
					phase("default", 2, nil, nil, nil),
				})
			})
			u := f.usage(t, tt.at, contracts.UsageInput{})
			if len(u.RateCards) != 1 {
				t.Fatalf("%s: cards got = %v, want = one", tt.source, describeUsage(u))
			}
			c := u.RateCards[0]
			phase := ""
			if c.Phase != nil {
				phase = c.Phase.Code
			}
			if c.Amount() != tt.wantAmount || phase != tt.wantPhase || c.RateSource() != tt.wantSource {
				t.Errorf("%s: amount, phase, source got = %d, %q, %s, want = %d, %q, %s",
					tt.source, c.Amount(), phase, c.RateSource(), tt.wantAmount, tt.wantPhase, tt.wantSource)
			}
		})
	}
}

// The cards and windows are the customer's local ones: in Buenos Aires,
// 1 February 02:00 UTC is still 31 January.
func TestUsageCustomerTimezone(t *testing.T) {
	t.Parallel()
	ba, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		source string
		name   string
		at     time.Time
		want   []string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:146",
			name:   "prices the customer's local window with the version of the customer's date",
			at:     feb(1, 2), want: []string{"calls-card:01-01T03..02-01T03:2:400"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:161",
			name:   "prices the next local window with the new version once the day turns",
			at:     billingtest.Date(2027, time.February, 1, 3, 30), want: []string{"calls-card-v2:02-01T03..03-01T03:1:200"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{loc: ba})
			v2 := f.card(t, "calls-card-v2", f.prod, nil, catalog.BillingTimingArrears, rate{"calls-v2-rate", feb(1), "2"})
			f.attach(v2, core.DateOf(feb(1), time.UTC))
			f.h.Event(f.ct, f.metric.Code, feb(1, 1))
			if got := describeUsage(f.usage(t, tt.at, contracts.UsageInput{})); !slices.Equal(got, tt.want) {
				t.Errorf("%s: usage got = %v, want = %v", tt.source, got, tt.want)
			}
		})
	}
}

// The filters narrow the cards: a card on a product filter prices the
// events of its filter, the product's other card the rest.
func TestUsageFilters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		name   string
		flt    contracts.UsageFilters
		want   []string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:219",
			name:   "prices each card on the events it targets",
			want:   []string{"calls-card:1", "eu-card:1", "other-card:2"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:226",
			name:   "prices the cards of a product",
			flt:    contracts.UsageFilters{ProductCode: "calls-product"},
			want:   []string{"calls-card:1", "eu-card:1"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:234",
			name:   "prices the card of a product filter",
			flt:    contracts.UsageFilters{ProductFilterCode: "eu"},
			want:   []string{"eu-card:1"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:242",
			name:   "prices no card when no card matches the filters together",
			flt:    contracts.UsageFilters{ProductCode: "other-product", ProductFilterCode: "eu"},
			want:   []string{},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:193",
			name:   "prices the cards of a product type",
			flt:    contracts.UsageFilters{ProductType: catalog.ProductTypeMetered, RateCardCode: "other-card"},
			want:   []string{"other-card:2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			eu := "eu"
			pf, err := f.cards.CreateFilter(t.Context(), f.h.OrgID(), f.prod.ID, products.FilterInput{
				Code: "eu", Name: "eu", Values: []products.FilterValueInput{{Key: "region", Value: &eu}},
			})
			if err != nil {
				t.Fatalf("CreateFilter() error = %v", err)
			}
			day := core.DateOf(jan(1), time.UTC)
			f.attach(f.card(t, "eu-card", f.prod, pf, catalog.BillingTimingArrears, rate{"eu-rate", jan(1), "1"}), day)
			other := f.product(t, "other-product", f.metric)
			f.attach(f.card(t, "other-card", other, nil, catalog.BillingTimingArrears, rate{"other-rate", jan(1), "1"}), day)
			f.h.Event(f.ct, f.metric.Code, feb(6), "region", "eu")
			u := f.usage(t, feb(10, 12), contracts.UsageInput{Filters: tt.flt})
			got := []string{}
			for _, c := range u.RateCards {
				got = append(got, fmt.Sprintf("%s:%s", c.RateCard.Code, c.Units()))
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s: cards got = %v, want = %v", tt.source, got, tt.want)
			}
		})
	}
}

// The windows are ordered by start, then by end.
func TestUsageOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		name   string
		at     time.Time
		want   []string
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:276",
			name:   "orders the windows by start",
			at:     feb(10, 12), want: []string{"b-mid-month", "calls-card", "c-weekly"},
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:283",
			name:   "puts the window closing first ahead on the same start",
			at:     feb(3, 12), want: []string{"b-mid-month", "c-weekly", "calls-card"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			for _, c := range []struct {
				code         string
				effective    time.Time
				anchor       core.Date
				intervalUnit catalog.IntervalUnit
			}{
				{"b-mid-month", jan(1), core.DateOf(jan(15), time.UTC), catalog.IntervalUnitMonth},
				{"c-weekly", feb(1), core.DateOf(feb(1), time.UTC), catalog.IntervalUnitWeek},
			} {
				p := f.product(t, c.code+"-product", f.metric)
				rc, err := f.cards.CreateRateCard(t.Context(), f.h.OrgID(), products.RateCardInput{
					Product: refs.ByID(p.ID), Code: c.code, Name: c.code, Currency: billingtest.USD, BillingTiming: catalog.BillingTimingArrears,
					Rates: []products.RateInput{{
						Code: c.code + "-rate", EffectiveFrom: c.effective, RateModel: catalog.ChargeModelStandard,
						Properties: catalog.MustProperties(`{"amount":"1"}`), BillingIntervalUnit: c.intervalUnit,
					}},
				})
				if err != nil {
					t.Fatalf("CreateRateCard() error = %v", err)
				}
				day := core.DateOf(c.effective, time.UTC)
				f.h.ContractRateCard(f.ct, rc, func(card *subscription.RateCard) { card.EffectiveDate, card.BillingAnchorDate = day, c.anchor })
			}
			u := f.usage(t, tt.at, contracts.UsageInput{})
			got := []string{}
			for _, c := range u.RateCards {
				got = append(got, c.RateCard.Code)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s: order got = %v (%v), want = %v", tt.source, got, describeUsage(u), tt.want)
			}
		})
	}
}

// What the usage refuses or leaves out.
func TestUsageEdges(t *testing.T) {
	t.Parallel()
	t.Run("an unknown product type is invalid", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/services/contracts/current_usage_service_spec.rb:253")
		f := newUsageFixture(t, usageSetup{})
		_, err := f.usageErr(t, feb(10, 12), contracts.UsageInput{Filters: contracts.UsageFilters{ProductType: "usage"}})
		if fe := core.FieldErrors(err); len(fe) != 1 || fe[0].Field != "product_type" || fe[0].Code != contracts.CodeValueIsInvalid {
			t.Errorf("error got = %v, want = product_type value_is_invalid", err)
		}
	})
	t.Run("a card without rates has no window", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/services/contracts/current_usage_service_spec.rb:293")
		f := newUsageFixture(t, usageSetup{})
		f.h.Do(func(ctx context.Context, r port.Repos) error {
			rates, err := r.Rates.ListByRateCard(ctx, f.h.OrgID(), f.rc.ID)
			if err != nil {
				return err
			}
			for _, rt := range rates {
				if err := r.Rates.Discard(ctx, f.h.OrgID(), rt.ID, f.h.Now()); err != nil {
					return err
				}
			}
			return nil
		})
		if got := describeUsage(f.usage(t, feb(10, 12), contracts.UsageInput{})); len(got) != 0 {
			t.Errorf("usage got = %v, want = none", got)
		}
	})
	for _, c := range []struct {
		source, name, externalID string
		terminate                bool
	}{
		{source: "spec/requests/api/v2/contracts/usage_controller_spec.rb:292", name: "a terminated contract is not found", terminate: true},
		{source: "spec/requests/api/v2/contracts/usage_controller_spec.rb:305", name: "an unknown external ID is not found", externalID: "unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			if c.terminate {
				f.ct.Status, f.ct.TerminatedAt = subscription.StatusTerminated, new(feb(1))
				f.h.Do(func(ctx context.Context, r port.Repos) error { return r.Subscriptions.Update(ctx, f.ct) })
			}
			id := cmpOr(c.externalID, f.ct.ExternalID)
			_, err := f.svc.Usage(t.Context(), f.h.OrgID(), id, contracts.UsageInput{Timestamp: feb(10, 12)})
			if nf := (*core.NotFoundError)(nil); !errors.As(err, &nf) || nf.Resource != contracts.Resource {
				t.Errorf("%s: error got = %v, want = contract not found", c.source, err)
			}
		})
	}
}

// cmpOr returns a when not empty, else b.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// providerFailure is a tax provider adapter's failure of the kind, named
// after the provider, as the integrations taxes return it.
func providerFailure(kind integration.ErrorKind) error {
	pe := &integration.ProviderError{Provider: integration.ProviderAnrok, Kind: kind, Message: "Service failure"}
	var err error = &kernel.TaxProviderError{Code: string(kind), Message: pe.Message}
	if pe.Retryable() {
		err = fmt.Errorf("%w: %w", kernel.ErrTaxContention, pe)
	}
	return &kernel.TaxProviderFailure{Provider: "anrok", Err: err}
}

// The fees are taxed by the customer's taxes, or by its tax provider
// alone; a provider's failure fails the usage, named after the provider.
func TestUsageTaxes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source    string
		name      string
		provider  func(kernel.TaxRequest) ([]tax.ProviderTaxResult, error)
		skip      bool
		wantTaxes int64
		wantErr   error
		wantCalls int
	}{
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:328",
			name:   "applies the customer's taxes", wantTaxes: 40,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:356",
			name:   "takes the taxes from the provider instead of the local ones",
			provider: func(req kernel.TaxRequest) ([]tax.ProviderTaxResult, error) {
				out := make([]tax.ProviderTaxResult, len(req.Fees))
				for i, fe := range req.Fees {
					out[i] = tax.ProviderTaxResult{
						ItemID: fe.ID.String(), AmountCents: money.NewFromInt(fe.Amount),
						Breakdown: []tax.ProviderTax{{Name: "State", Type: "state", Rate: money.MustParse("0.085"), TaxAmount: money.NewFromInt(17)}},
					}
				}
				return out, nil
			},
			wantTaxes: 17, wantCalls: 1,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:370",
			name:   "fails when the provider cannot resolve the taxes",
			provider: func(kernel.TaxRequest) ([]tax.ProviderTaxResult, error) {
				return nil, providerFailure(integration.KindInvalidRequest)
			},
			wantErr: kernel.ErrTaxProvider, wantCalls: 1,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:398",
			name:   "fails when the provider's request limit is reached",
			provider: func(kernel.TaxRequest) ([]tax.ProviderTaxResult, error) {
				return nil, providerFailure(integration.KindRequestLimit)
			},
			wantErr: integration.ErrRequestLimit, wantCalls: 1,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:411",
			name:   "fails when the provider fails with a transient error",
			provider: func(kernel.TaxRequest) ([]tax.ProviderTaxResult, error) {
				return nil, providerFailure(integration.KindUnavailable)
			},
			wantErr: kernel.ErrTaxContention, wantCalls: 1,
		},
		{
			source: "spec/services/contracts/current_usage_service_spec.rb:431",
			name:   "does not call the provider when taxes are skipped",
			provider: func(kernel.TaxRequest) ([]tax.ProviderTaxResult, error) {
				return nil, providerFailure(integration.KindUnavailable)
			},
			skip: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newUsageFixture(t, usageSetup{})
			vat := f.h.Tax("vat", "20")
			f.h.UpdateCustomer(f.cust, func(c *customer.Customer) { c.TaxIDs = []core.TaxID{vat.ID} })
			if tt.provider != nil {
				f.h.Taxes.Customers = map[core.CustomerID]bool{f.cust.ID: true}
				f.h.Taxes.Compute = tt.provider
			}
			u, err := f.usageErr(t, feb(10, 12), contracts.UsageInput{SkipTaxes: tt.skip})
			if got := len(f.h.Taxes.Requests); got != tt.wantCalls {
				t.Errorf("%s: provider calls got = %d, want = %d", tt.source, got, tt.wantCalls)
			}
			if tt.wantErr != nil {
				tf, ok := errors.AsType[*kernel.TaxProviderFailure](err)
				if !ok || tf.Provider != "anrok" || !errors.Is(err, tt.wantErr) || u != nil {
					t.Errorf("%s: error got = %v, want = an anrok failure matching %v", tt.source, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: Usage() error = %v", tt.source, err)
			}
			if len(u.RateCards) != 1 || len(u.RateCards[0].Fees) != 1 || u.RateCards[0].Fees[0].TaxesAmount != tt.wantTaxes {
				t.Fatalf("%s: fee taxes got = %v, want = one fee taxed %d", tt.source, describeUsage(u), tt.wantTaxes)
			}
			if u.Amount != 200 || u.TaxesAmount != tt.wantTaxes || u.TotalAmount != 200+tt.wantTaxes {
				t.Errorf("%s: totals got = %d %d %d, want = 200 %d %d", tt.source, u.Amount, u.TaxesAmount, u.TotalAmount, tt.wantTaxes, 200+tt.wantTaxes)
			}
		})
	}
}

// The usage reports what the card, its product and its window are.
func TestUsageReport(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/requests/api/v2/contracts/usage_controller_spec.rb:38")
	f := newUsageFixture(t, usageSetup{})
	cat, err := f.cards.CreateCategory(t.Context(), f.h.OrgID(), products.CategoryInput{Code: "infra", Name: "Infra"})
	if err != nil {
		t.Fatalf("CreateCategory() error = %v", err)
	}
	f.h.Do(func(ctx context.Context, r port.Repos) error {
		f.prod.ProductCategoryID = cat.ID
		return r.Products.Update(ctx, f.prod)
	})
	u := f.usage(t, feb(10, 12), contracts.UsageInput{})
	if len(u.RateCards) != 1 {
		t.Fatalf("cards got = %v, want = one", describeUsage(u))
	}
	c := u.RateCards[0]
	got := strings.Join([]string{
		c.Category.Code, c.Metric.Code, c.InvoiceDisplayName(), c.RateSource(), u.Currency.Code(), u.Customer.ExternalID,
		fmt.Sprint(c.EventsCount()), string(c.Segment.RateModel),
	}, " ")
	want := strings.Join([]string{
		"infra", f.metric.Code, "calls-product", contracts.RateSourceRate, billingtest.USD.Code(), f.cust.ExternalID, "1", string(catalog.ChargeModelStandard),
	}, " ")
	if got != want {
		t.Errorf("report got = %q, want = %q", got, want)
	}
}
