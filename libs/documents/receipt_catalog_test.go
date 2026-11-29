package documents

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// Ports of spec/views/helpers/product_catalog_receipt_helper_spec.rb and
// spec/views/app/views/templates/payment_receipts/product_catalog.slim_spec.rb.

const (
	receiptHelperSpec   = "spec/views/helpers/product_catalog_receipt_helper_spec.rb:"
	receiptTemplateSpec = "spec/views/app/views/templates/payment_receipts/product_catalog.slim_spec.rb:"
)

// addContract adds a contract named name to f.
func (f *catalogFix) addContract(name string) subscription.Subscription {
	s := subscription.Subscription{ID: f.g.sub(), PlanID: f.plan.ID, Contract: true, Name: ptr(name)}
	f.core.Subscriptions[s.ID] = s
	return s
}

// addProduct adds a product to f.
func (f *catalogFix) addProduct(name string, typ catalog.ProductType) catalog.Product {
	p := catalog.Product{ID: f.g.product(), Name: name, Code: strings.ToLower(name), ProductType: typ}
	f.core.Products[p.ID] = p
	return p
}

func (f *catalogFix) viewFees() []*Fee {
	d := f.document()
	var out []*Fee
	for i := range d.Fees {
		out = append(out, &d.Fees[i])
	}
	return out
}

func feeNames(fees []*Fee) []string {
	var out []string
	for _, f := range fees {
		out = append(out, f.Product.Name)
	}
	return out
}

// source: spec/views/helpers/product_catalog_receipt_helper_spec.rb:37-48
func TestReceiptContracts(t *testing.T) {
	f := newCatalogFix(t, invoice.TypeContract)
	f.fees = nil
	platform := f.contract
	*platform.Name = "Platform"
	analytics := f.addContract("Analytics")
	compute := f.addProduct("Compute", catalog.ProductTypeMetered)
	storage := f.addProduct("Storage", catalog.ProductTypeMetered)
	f.fee(compute, 1000, nil)
	f.fee(storage, 1000, func(fee *invoice.Fee) { fee.SubscriptionID = analytics.ID })
	type got struct {
		Contract string
		Products []string
	}
	var gs []got
	for _, c := range receiptContracts(f.viewFees()) {
		gs = append(gs, got{contractName(c.contract), feeNames(c.fees)})
	}
	want := []got{{"Analytics", []string{"Storage"}}, {"Platform", []string{"Compute"}}}
	if diff := cmp.Diff(want, gs); diff != "" {
		t.Errorf("contracts (-want +got):\n%s", diff)
	}
}

// source: spec/views/helpers/product_catalog_receipt_helper_spec.rb:50-68
func TestReceiptPeriods(t *testing.T) {
	f := newCatalogFix(t, invoice.TypeContract)
	f.fees = nil
	seats := f.addProduct("Seats", catalog.ProductTypeFixed)
	storage := f.addProduct("Storage", catalog.ProductTypeMetered)
	compute := f.addProduct("Compute", catalog.ProductTypeMetered)
	f.fee(storage, 1000, nil)
	parent := f.fee(compute, 1000, nil).ID
	f.fee(compute, 1000, func(fee *invoice.Fee) { fee.TrueUpParentFeeID = parent })
	f.fee(seats, 1000, nil)
	fees := f.viewFees()
	ps := f.writer().receiptPeriods(fees)
	if len(ps) != 1 {
		t.Fatalf("periods: got = %d, want = 1", len(ps))
	}
	var order []string
	for _, fee := range ps[0].fees {
		order = append(order, fee.Fee.ID.String())
	}
	want := []string{fees[3].Fee.ID.String(), fees[1].Fee.ID.String(), fees[2].Fee.ID.String(), fees[0].Fee.ID.String()}
	if diff := cmp.Diff(want, order); diff != "" {
		t.Errorf("fees (-want +got):\n%s", diff)
	}
	if got, want := ps[0].period.from, at("2026-10-01 00:00:00"); !got.Equal(want) {
		t.Errorf("from: got = %v, want = %v", got, want)
	}
}

// source: spec/views/helpers/product_catalog_receipt_helper_spec.rb:107-113
func TestContractTotal(t *testing.T) {
	fees := []*Fee{{Fee: invoice.Fee{Amount: 1000, TaxesAmount: 200}}, {Fee: invoice.Fee{Amount: 500, TaxesAmount: 100}}}
	if got := contractTotal(fees); got != 1800 {
		t.Errorf("contract total: got = %d, want = 1800", got)
	}
}

// catalogReceipt is the template spec's receipt RCT-001, paid on
// 2 Nov 2026, of the invoice of catalogTemplateFix.
func catalogReceipt(t *testing.T, typ invoice.Type, mod func(f *catalogFix)) *PaymentReceipt {
	doc := catalogTemplateFix(t, typ, func(f *catalogFix) {
		f.fees[0].SucceededAt = ptr(at("2026-10-15 10:00:00"))
		if mod != nil {
			mod(f)
		}
	})
	var total int64
	for _, fee := range doc.Fees {
		total += fee.Fee.Amount
	}
	inv := &doc.Invoice
	inv.FeesAmount, inv.SubTotalExcludingTaxesAmount, inv.SubTotalIncludingTaxesAmount = total, total, total
	inv.TotalAmount, inv.TotalPaidAmount = total, total
	return &PaymentReceipt{
		Party:   doc.Party,
		Receipt: payment.Receipt{Number: "RCT-001"},
		Payment: payment.Payment{Amount: 2800, Currency: eur(), CreatedAt: at("2026-11-02 10:00:00")},
		Invoice: doc,
	}
}

func TestPaymentReceiptProductCatalog(t *testing.T) {
	space := regexp.MustCompile(`\s+`)
	filter := func(f *catalogFix) { f.fees[0].ProductFilterID = f.eu.ID }
	eu := func(f *catalogFix) {
		f.eu.InvoiceDisplayName = nil
		f.eu.Name = "EU"
		f.core.ProductFilters[f.eu.ID] = f.eu
		filter(f)
	}
	trueUp := func(f *catalogFix) {
		eu(f)
		f.fee(f.compute, 200, func(fee *invoice.Fee) { fee.TrueUpParentFeeID = f.fees[0].ID })
	}
	for _, c := range []struct {
		name, line string
		typ        invoice.Type
		mod        func(f *catalogFix)
		want       []string
		match      []string
		absent     []string
	}{
		{
			name: "receipt, invoice and payment date", line: "82-84",
			want: []string{"Receipt Receipt number RCT-001 Invoice Number INV-001 Paid on Nov 02, 2026"},
		},
		{
			name: "from the billing entity to the customer, then the amount paid", line: "86-90",
			match: []string{`From Hooli.*Bill to Pied Piper`},
			want:  []string{"€28.00 Paid on Nov 02, 2026 (Remaining to pay: €0.00)", "Hooli footer"},
		},
		{
			name: "the contract's fees per billing period", line: "92-94",
			want: []string{"Platform details Fees from Oct 01, 2026 to Oct 31, 2026 Units Unit price Tax rate Amount Compute 280 €0.10 0.0% €28.00"},
		},
		{
			name: "the v1 totals", line: "96-99",
			want:   []string{"Subtotal (excl. tax) €28.00 Tax (0%) €0.00 Subtotal (incl. tax) €28.00 Total €28.00"},
			absent: []string{"Amount due"},
		},
		{name: "a fee on a product filter", line: "101-107", mod: eu, want: []string{"Compute • EU 280 €0.10 0.0% €28.00"}},
		{
			name: "product, filter and true-up names", line: "109-122", mod: trueUp,
			want: []string{"Compute • EU 280 €0.10 0.0% €28.00", "Compute - True-up"},
		},
		{
			name: "fees paid in advance keep the product and filter", line: "124-131", typ: invoice.TypeAdvanceCharges, mod: trueUp,
			want: []string{"Compute • EU", "Already paid"},
		},
		{
			name: "graduated tiers with a subtotal", line: "134-156",
			mod: func(f *catalogFix) {
				r := catalog.Rate{ID: core.MustParseID[core.RateCardRateID](f.g.uuid()), RateModel: catalog.ChargeModelGraduated}
				f.core.Rates[r.ID] = r
				f.fees[0].RateCardRateID = r.ID
				f.fees[0].AmountDetails = detailsJSON(t, map[string]any{"graduated_ranges": []map[string]any{
					{"from_value": 0, "to_value": 100, "units": "100.0", "per_unit_amount": "0.1", "per_unit_total_amount": "10.0", "flat_unit_amount": "0.0"},
					{"from_value": 100, "to_value": nil, "units": "180.0", "per_unit_amount": "0.1", "per_unit_total_amount": "18.0", "flat_unit_amount": "0.0"},
				}})
			},
			want: []string{"Compute Fee per unit for the first 100 100 €0.10 0.0% €10.00 Fee per unit for 100 and above 180 €0.10 0.0% €18.00 Subtotal €28.00"},
		},
		{
			name: "fees paid in advance with their payment date", line: "158-165", typ: invoice.TypeAdvanceCharges,
			want: []string{
				"Item Units Unit price Tax rate Amount Compute Oct 15, 2026 280 €0.10 0.0% €28.00",
				"Subtotal (incl. tax) €28.00 Already paid €28.00",
			},
		},
		{
			name: "several contracts summed up front, then detailed", line: "167-178",
			mod: func(f *catalogFix) {
				other := f.addContract("Analytics")
				f.fee(f.compute, 1200, func(fee *invoice.Fee) {
					fee.SubscriptionID, fee.Units, fee.PreciseUnitAmount = other.ID, d("280"), d("0.1")
				})
			},
			want: []string{
				"Item Amount Analytics €12.00 Platform €28.00",
				"Analytics details Fees from Oct 01, 2026 to Oct 31, 2026",
				"Platform details Fees from Oct 01, 2026 to Oct 31, 2026",
				"Total €12.00",
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", receiptTemplateSpec, c.line)
			typ := c.typ
			if typ == "" {
				typ = invoice.TypeContract
			}
			r := catalogReceipt(t, typ, c.mod)
			got := space.ReplaceAllString(strings.ReplaceAll(strings.ReplaceAll(receiptText(t, r), "\n", " "), " ", " "), " ")
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("text: got = no %q, want = present in\n%s", w, got)
				}
			}
			for _, m := range c.match {
				if !regexp.MustCompile(m).MatchString(got) {
					t.Errorf("text: got = no match for %q, want = a match in\n%s", m, got)
				}
			}
			for _, a := range c.absent {
				if strings.Contains(got, a) {
					t.Errorf("text: got = %q, want = absent in\n%s", a, got)
				}
			}
		})
	}
}
