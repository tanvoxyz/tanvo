package billing_test

import (
	"context"
	"slices"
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
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// contractScenario is a scenario with a customer, a plan of rate cards
// and the catalog service.
type contractScenario struct {
	*scenario
	cards *products.Service
	cust  *customer.Customer
	plan  *catalog.Plan
}

// newContractScenario returns the scenario at now with a USD customer in
// the time zone.
func newContractScenario(t *testing.T, now time.Time, loc *time.Location) *contractScenario {
	t.Helper()
	s := newScenario(t, now)
	cards, err := products.New(s.Deps)
	if err != nil {
		t.Fatalf("products.New() error = %v", err)
	}
	return &contractScenario{
		scenario: s, cards: cards,
		cust: s.Customer(func(c *customer.Customer) { c.Timezone, c.Currency = loc, billingtest.USD }),
		plan: s.Plan(period.Monthly, 0),
	}
}

// product creates a product of the type, of the metric when metered.
func (s *contractScenario) product(code string, typ catalog.ProductType, m *catalog.BillableMetric) *catalog.Product {
	s.T.Helper()
	in := products.ProductInput{Code: code, Name: code, ProductType: typ}
	if m != nil {
		in.Metric = refs.ByID(m.ID)
	}
	p, err := s.cards.CreateProduct(s.Ctx, s.OrgID(), in)
	s.must(err)
	return p
}

// addRateCard creates a USD rate card of the product with a monthly
// standard rate of the amount from the instant, and applies it to the
// plan, with the taxes of the codes.
func (s *contractScenario) addRateCard(code, product string, timing catalog.BillingTiming, proration bool, from time.Time, amount string, taxes ...string) {
	s.T.Helper()
	var taxRefs []refs.Ref
	for _, t := range taxes {
		taxRefs = append(taxRefs, refs.ByCode(t))
	}
	s.addRateCardWith(code, product, timing, proration, from, amount, func(in *products.RateCardInput) { in.Taxes = taxRefs })
}

// addRateCardWith is [contractScenario.addRateCard] with the input
// changed by opts.
func (s *contractScenario) addRateCardWith(code, product string, timing catalog.BillingTiming, proration bool, from time.Time, amount string, opts ...func(*products.RateCardInput)) {
	s.T.Helper()
	in := products.RateCardInput{
		Product: refs.ByCode(product), Code: code, Name: code, Currency: billingtest.USD, BillingTiming: timing, Proration: &proration,
		Rates: []products.RateInput{{
			Code: code + "-rate", EffectiveFrom: from, RateModel: catalog.ChargeModelStandard,
			Properties: catalog.MustProperties(`{"amount":"` + amount + `"}`), BillingIntervalUnit: catalog.IntervalUnitMonth,
		}},
	}
	for _, o := range opts {
		o(&in)
	}
	c, err := s.cards.CreateRateCard(s.Ctx, s.OrgID(), in)
	s.must(err)
	_, err = s.cards.CreatePlanRateCard(s.Ctx, s.OrgID(), refs.ByID(s.plan.ID), products.PlanRateCardInput{RateCard: refs.ByID(c.ID), Units: ptrTo(money.NewFromInt(1))})
	s.must(err)
}

// createContract creates the contract of the customer on the plan from
// start, planned to end at end when not zero, then drains.
func (s *contractScenario) createContract(externalID string, start, end time.Time) *subscription.Subscription {
	s.T.Helper()
	in := contracts.CreateInput{ExternalCustomerID: s.cust.ExternalID, ExternalID: externalID, PlanCode: s.plan.Code, StartedAt: &start}
	if !end.IsZero() {
		in.EndedAt = &end
	}
	v, err := s.E.Contracts.Create(s.Ctx, s.OrgID(), in)
	s.must(err)
	s.drain()
	return v.Contract
}

// contract returns the stored contract.
func (s *contractScenario) contract(c *subscription.Subscription) *subscription.Subscription {
	return billingtest.Read(s.Harness, func(ctx context.Context, r port.Repos) (*subscription.Subscription, error) {
		return r.Subscriptions.Get(ctx, s.OrgID(), c.ID)
	})
}

// contractClock runs the contract clock jobs at the current instant.
func (s *contractScenario) contractClock(kinds ...string) {
	s.T.Helper()
	for _, k := range kinds {
		s.run(k, kernel.InstantArgs{At: s.Now()})
	}
}

// feesByRateCard returns the invoice's fees as "rate card code:amount",
// sorted.
func (s *contractScenario) feesByRateCard(inv *invoice.Invoice) []string {
	s.T.Helper()
	var out []string
	for _, f := range s.Fees(inv.ID) {
		code := billingtest.Read(s.Harness, func(ctx context.Context, r port.Repos) (string, error) {
			card, err := r.ContractRateCards.Get(ctx, s.OrgID(), f.SubscriptionRateCardID)
			if err != nil {
				return "", err
			}
			rc, err := r.RateCards.Get(ctx, s.OrgID(), card.RateCardID)
			if err != nil {
				return "", err
			}
			return rc.Code, nil
		})
		out = append(out, code+":"+money.NewFromInt(f.Amount).String())
	}
	slices.Sort(out)
	return out
}

func ptrTo[T any](v T) *T { return &v }

// A contract created with an end terminates on its own once the end
// passes, through the same close-out as a manual termination: 21 August
// at 14:00 in Tokyo bills a prorating card 21 of August's 31 days.
func TestScenarioContractEndsAtPlannedEnd(t *testing.T) {
	t.Parallel()
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, tokyo)
	for _, c := range []struct {
		name, line string
		ended      time.Time
		proration  bool
		want       int64
	}{
		{name: "terminates at the end and bills the days served", line: "70-73", ended: time.Date(2026, time.August, 21, 14, 0, 0, 0, tokyo), proration: true, want: 6_774},
		{name: "a card that does not prorate bills the whole period", line: "75-82", ended: time.Date(2026, time.August, 21, 14, 0, 0, 0, tokyo), want: 10_000},
		{name: "an end on a period boundary bills the whole period", line: "84-91", ended: time.Date(2026, time.September, 1, 0, 0, 0, 0, tokyo), proration: true, want: 10_000},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/scenarios/billing_segments/contract_ends_at_planned_end_spec.rb:%s", c.line)
			s := newContractScenario(t, started.AddDate(0, 0, -1), tokyo)
			s.product("platform", catalog.ProductTypeFixed, nil)
			s.addRateCard("platform-arrears", "platform", catalog.BillingTimingArrears, c.proration, started, "100")
			s.travelTo(started.Add(5 * time.Minute))
			ct := s.createContract("ending-contract", started, c.ended)
			s.travelTo(c.ended.Add(5 * time.Minute))
			s.contractClock(kernel.JobTerminateEndedContracts, kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)
			got := s.contract(ct)
			if got.Status != subscription.StatusTerminated || got.TerminatedAt == nil || !got.TerminatedAt.Equal(c.ended) {
				t.Errorf("contract: got = %s at %v, want = terminated at %s", got.Status, got.TerminatedAt, c.ended)
			}
			invs := s.Invoices(s.cust.ID)
			if len(invs) != 1 {
				t.Fatalf("invoices: got = %d, want = 1", len(invs))
			}
			if invs[0].TotalAmount != c.want {
				t.Errorf("total: got = %d, want = %d", invs[0].TotalAmount, c.want)
			}
		})
	}
}

// Terminating on 21 August at 22:00 in New York, already 22 August in
// UTC: the termination day is served and paid, so a prorating arrears
// card bills 21 of August's 31 days in the customer's time, one that does
// not prorate its whole month, and the advance card, paid on 1 August,
// owes nothing more.
func TestScenarioTerminateContractMidPeriod(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, ny)
	terminated := time.Date(2026, time.August, 21, 22, 0, 0, 0, ny)
	setup := func(t *testing.T, proration bool) (*contractScenario, *subscription.Subscription) {
		t.Helper()
		s := newContractScenario(t, started.AddDate(0, 0, -1), ny)
		m := s.Metric("api-calls", catalog.AggregationTypeSum, "quantity")
		s.product("platform", catalog.ProductTypeFixed, nil)
		s.product("support", catalog.ProductTypeFixed, nil)
		s.product("api-calls", catalog.ProductTypeMetered, m)
		s.addRateCard("platform-arrears", "platform", catalog.BillingTimingArrears, proration, started, "100")
		s.addRateCard("support-advance", "support", catalog.BillingTimingAdvance, false, started, "15")
		s.addRateCard("api-calls-arrears", "api-calls", catalog.BillingTimingArrears, false, started, "0.01")
		s.travelTo(started.Add(5 * time.Minute))
		ct := s.createContract("terminated-contract", started, time.Time{})
		for _, u := range []struct {
			at  time.Time
			qty string
		}{{time.Date(2026, time.August, 10, 12, 0, 0, 0, ny), "50000"}, {terminated.Add(-time.Hour), "500"}} {
			s.travelTo(u.at)
			s.Event(ct, "api-calls", u.at, "quantity", u.qty)
		}
		s.travelTo(terminated)
		_, err := s.E.Contracts.Terminate(s.Ctx, s.OrgID(), ct.ExternalID)
		s.must(err)
		s.drain()
		return s, ct
	}
	// source: spec/scenarios/billing_segments/terminate_contract_mid_period_spec.rb:104-110
	t.Run("issues one closing invoice with the arrears slices and the usage up to the termination", func(t *testing.T) {
		t.Parallel()
		s, _ := setup(t, true)
		invs := s.Invoices(s.cust.ID)
		if len(invs) != 2 {
			t.Fatalf("invoices: got = %d, want = 2", len(invs))
		}
		opening, closing := invs[0], invs[1]
		if got, want := s.feesByRateCard(opening), []string{"support-advance:1500"}; !slices.Equal(got, want) {
			t.Errorf("opening fees: got = %v, want = %v", got, want)
		}
		if got, want := s.feesByRateCard(closing), []string{"api-calls-arrears:50500", "platform-arrears:6774"}; !slices.Equal(got, want) {
			t.Errorf("closing fees: got = %v, want = %v", got, want)
		}
		if closing.Status != invoice.StatusFinalized || closing.TotalAmount != 57_274 {
			t.Errorf("closing: got = %s %d, want = finalized 57274", closing.Status, closing.TotalAmount)
		}
	})
	// source: spec/scenarios/billing_segments/terminate_contract_mid_period_spec.rb:112-120
	t.Run("a card that does not prorate bills its whole month on the closing invoice", func(t *testing.T) {
		t.Parallel()
		s, _ := setup(t, false)
		invs := s.Invoices(s.cust.ID)
		closing := invs[len(invs)-1]
		if got, want := s.feesByRateCard(closing), []string{"api-calls-arrears:50500", "platform-arrears:10000"}; !slices.Equal(got, want) {
			t.Errorf("closing fees: got = %v, want = %v", got, want)
		}
		if closing.Status != invoice.StatusFinalized || closing.TotalAmount != 60_500 {
			t.Errorf("closing: got = %s %d, want = finalized 60500", closing.Status, closing.TotalAmount)
		}
	})
	// source: spec/scenarios/billing_segments/terminate_contract_mid_period_spec.rb:122-133
	t.Run("bills nothing for usage or periods after the termination", func(t *testing.T) {
		t.Parallel()
		s, ct := setup(t, true)
		s.Event(ct, "api-calls", terminated.Add(time.Hour), "quantity", "200")
		s.travelTo(time.Date(2026, time.September, 1, 0, 12, 0, 0, ny))
		s.contractClock(kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)
		if got := len(s.Invoices(s.cust.ID)); got != 2 {
			t.Errorf("invoices: got = %d, want = 2", got)
		}
		if got := s.contract(ct); got.Status != subscription.StatusTerminated || !got.TerminatedAt.Equal(terminated) {
			t.Errorf("contract: got = %s at %v, want = terminated at %s", got.Status, got.TerminatedAt, terminated)
		}
	})
}

// A product fee takes its rate card's taxes, else the contract plan's, the
// customer's, the billing entity's: a $100 month taxed at the first level
// that has any.
func TestScenarioProductFeeTaxes(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	ended := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name             string
		card, plan, cust bool
		wantTaxes        int64
	}{
		{name: "the rate card's taxes win", card: true, plan: true, cust: true, wantTaxes: 1_000},
		{name: "the plan's without rate card taxes", plan: true, cust: true, wantTaxes: 2_000},
		{name: "the customer's without plan taxes", cust: true, wantTaxes: 500},
		{name: "untaxed without any level", wantTaxes: 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source: spec/services/fees/apply_taxes_service_spec.rb:348-395")
			s := newContractScenario(t, started.AddDate(0, 0, -1), time.UTC)
			cardTax := s.Tax("card_vat", "10")
			planTax := s.Tax("plan_vat", "20")
			custTax := s.Tax("cust_vat", "5")
			s.Do(func(ctx context.Context, r port.Repos) error {
				if c.plan {
					s.plan.TaxIDs = []core.TaxID{planTax.ID}
					if err := r.Plans.Update(ctx, s.plan); err != nil {
						return err
					}
				}
				if c.cust {
					s.cust.TaxIDs = []core.TaxID{custTax.ID}
					return r.Customers.Update(ctx, s.cust)
				}
				return nil
			})
			s.product("platform", catalog.ProductTypeFixed, nil)
			var taxes []string
			if c.card {
				taxes = []string{cardTax.Code}
			}
			s.addRateCard("platform-arrears", "platform", catalog.BillingTimingArrears, true, started, "100", taxes...)
			s.travelTo(started.Add(5 * time.Minute))
			s.createContract("taxed-contract", started, ended)
			s.travelTo(ended.Add(5 * time.Minute))
			s.contractClock(kernel.JobTerminateEndedContracts, kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)
			invs := s.Invoices(s.cust.ID)
			if len(invs) != 1 {
				t.Fatalf("invoices: got = %d, want = 1", len(invs))
			}
			if got := invs[0].TaxesAmount; got != c.wantTaxes {
				t.Errorf("taxes: got = %d, want = %d", got, c.wantTaxes)
			}
			if got, want := invs[0].TotalAmount, 10_000+c.wantTaxes; got != want {
				t.Errorf("total: got = %d, want = %d", got, want)
			}
		})
	}
}

// A metered advance card not shown on invoices that regroups its paid
// fees: a 40-unit event on 15 January bills a $40 fee paid at once, left
// off any invoice while the period runs; once the contract terminates
// after the period ends, the ended segment regroups the fee on a finalized
// advance charges invoice.
func TestScenarioAdvanceUsageFeeUntilContractEnds(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/scenarios/billing_segments/advance_usage_fee_until_contract_ends_spec.rb:111-123")
	started := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	ended := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	eventAt := time.Date(2027, time.January, 15, 12, 0, 0, 0, time.UTC)
	s := newContractScenario(t, started.Add(-12*time.Hour), time.UTC)
	m := s.Metric("advance-period-usage", catalog.AggregationTypeSum, "quantity")
	s.product("advance-period-product", catalog.ProductTypeMetered, m)
	s.addRateCardWith("advance-period-card", "advance-period-product", catalog.BillingTimingAdvance, false, started, "1",
		func(in *products.RateCardInput) {
			in.DisplayOnInvoice, in.RegroupPaidFees = ptrTo(false), catalog.RegroupPaidFeesInvoice
		})
	s.travelTo(started.Add(5 * time.Minute))
	ct := s.createContract("advance-period-contract", started, time.Time{})
	s.contractClock(kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)

	s.travelTo(eventAt)
	s.ingest(ct, m.Code, "quantity", "40")
	fees := s.contractFees(ct)
	if len(fees) != 1 {
		t.Fatalf("fees: got = %d, want = 1", len(fees))
	}
	fee := fees[0]
	if fee.Amount != 4_000 || !fee.Units.Equal(money.NewFromInt(40)) || !fee.PayInAdvance || !fee.InvoiceID.IsZero() {
		t.Errorf("fee: got = %d %s in advance %t on %s, want = 4000 40 in advance on none", fee.Amount, fee.Units, fee.PayInAdvance, fee.InvoiceID)
	}
	s.Do(func(ctx context.Context, r port.Repos) error {
		at := s.Now()
		fee.PaymentStatus, fee.SucceededAt = invoice.FeePaymentStatusSucceeded, &at
		return r.Fees.Update(ctx, fee)
	})
	s.contractClock(kernel.JobProcessBillingSegmentsAll)
	if segs := s.segments(ct); len(segs) != 1 || segs[0].Status != subscription.SegmentPending || !segs[0].InvoiceID.IsZero() {
		t.Errorf("active period segments: got = %v, want = one pending without invoice", segs)
	}
	if got := len(s.Invoices(s.cust.ID)); got != 0 {
		t.Errorf("active period invoices: got = %d, want = 0", got)
	}

	s.travelTo(ended.Add(5 * time.Minute))
	_, err := s.E.Contracts.Terminate(s.Ctx, s.OrgID(), ct.ExternalID)
	s.must(err)
	s.drain()
	s.contractClock(kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)
	var seg *subscription.BillingSegment
	for _, x := range s.segments(ct) {
		if x.StartedAt.Equal(started) {
			seg = x
		}
	}
	if seg == nil {
		t.Fatalf("segment of %s: got = none, want = one", started)
	}
	invs := s.Invoices(s.cust.ID)
	if len(invs) != 1 {
		t.Fatalf("invoices: got = %d, want = 1", len(invs))
	}
	inv := invs[0]
	if seg.Status != subscription.SegmentDone || seg.InvoiceID != inv.ID {
		t.Errorf("segment: got = %s on %s, want = done on %s", seg.Status, seg.InvoiceID, inv.ID)
	}
	if inv.Status != invoice.StatusFinalized || inv.TotalAmount != 4_000 || !inv.CreatedAt.After(ended) {
		t.Errorf("invoice: got = %s %d created %s, want = finalized 4000 created after %s", inv.Status, inv.TotalAmount, inv.CreatedAt, ended)
	}
	if got := s.contractFees(ct)[0].InvoiceID; got != inv.ID {
		t.Errorf("fee invoice: got = %s, want = %s", got, inv.ID)
	}
}

// contractFees returns the product fees of the contract.
func (s *contractScenario) contractFees(ct *subscription.Subscription) []*invoice.Fee {
	s.T.Helper()
	return billingtest.Read(s.Harness, func(ctx context.Context, r port.Repos) ([]*invoice.Fee, error) {
		return kernel.All(func(p core.PageRequest) (core.Page[*invoice.Fee], error) {
			return r.Fees.List(ctx, s.OrgID(), invoice.FeeFilter{SubscriptionID: ct.ID, Types: []core.FeeType{core.FeeTypeProduct}}, p)
		})
	})
}

// segments returns the billing segments of the contract.
func (s *contractScenario) segments(ct *subscription.Subscription) []*subscription.BillingSegment {
	s.T.Helper()
	return billingtest.Read(s.Harness, func(ctx context.Context, r port.Repos) ([]*subscription.BillingSegment, error) {
		return r.BillingSegments.ListBySubscription(ctx, s.OrgID(), ct.ID)
	})
}
