package documents

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// Ports of spec/views/helpers/product_catalog_invoice_helper_spec.rb and
// spec/views/app/views/templates/invoices/product_catalog/contract.slim_spec.rb.

const (
	catalogHelperSpec   = "spec/views/helpers/product_catalog_invoice_helper_spec.rb:"
	catalogTemplateSpec = "spec/views/app/views/templates/invoices/product_catalog/contract.slim_spec.rb:"
)

// catalogFix is the helper spec's invoice: a contract "Platform" (PO-42)
// billing Compute (1000, and 500 on its filter Compute EU) and Analytics
// (300) of the category Infrastructure, and the standalone Data transfer
// (700, graduated percentage).
type catalogFix struct {
	t        *testing.T
	g        *ids
	inv      invoice.Invoice
	contract subscription.Subscription
	plan     catalog.Plan
	core     FromCore
	fees     []invoice.Fee

	infra                        catalog.ProductCategory
	compute, analytics, transfer catalog.Product
	eu                           catalog.ProductFilter
}

func (g *ids) product() core.ProductID { return core.MustParseID[core.ProductID](g.uuid()) }

func newCatalogFix(t *testing.T, typ invoice.Type) *catalogFix {
	g := &ids{}
	f := &catalogFix{t: t, g: g}
	f.inv = newInvoice(g, typ, "INV-001", func(inv *invoice.Invoice) { inv.Currency = eur() })
	f.plan = newPlan(g, "growth", nil)
	f.contract = subscription.Subscription{ID: g.sub(), PlanID: f.plan.ID, Contract: true, Name: ptr("Platform"), PurchaseOrderNumber: ptr("PO-42")}
	f.infra = catalog.ProductCategory{ID: core.MustParseID[core.ProductCategoryID](g.uuid()), Name: "Infrastructure"}
	f.compute = catalog.Product{ID: g.product(), ProductCategoryID: f.infra.ID, Name: "Compute", Code: "compute"}
	f.analytics = catalog.Product{ID: g.product(), ProductCategoryID: f.infra.ID, Name: "Analytics", Code: "analytics"}
	f.transfer = catalog.Product{ID: g.product(), Name: "Data transfer", Code: "transfer"}
	f.eu = catalog.ProductFilter{ID: core.MustParseID[core.ProductFilterID](g.uuid()), ProductID: f.compute.ID, Name: "eu", InvoiceDisplayName: ptr("Compute EU")}
	f.core = FromCore{
		Plans:             map[core.PlanID]catalog.Plan{f.plan.ID: f.plan},
		Subscriptions:     map[core.SubscriptionID]subscription.Subscription{f.contract.ID: f.contract},
		Products:          map[core.ProductID]catalog.Product{},
		ProductCategories: map[core.ProductCategoryID]catalog.ProductCategory{f.infra.ID: f.infra},
		ProductFilters:    map[core.ProductFilterID]catalog.ProductFilter{f.eu.ID: f.eu},
		Rates:             map[core.RateCardRateID]catalog.Rate{},
		RatePhases:        map[core.RatePhaseID]catalog.RatePhase{},
	}
	for _, p := range []catalog.Product{f.compute, f.analytics, f.transfer} {
		f.core.Products[p.ID] = p
	}
	f.fee(f.compute, 1000, nil)
	f.fee(f.compute, 500, func(fee *invoice.Fee) { fee.ProductFilterID = f.eu.ID })
	f.fee(f.analytics, 300, nil)
	f.fee(f.transfer, 700, func(fee *invoice.Fee) {
		fee.AmountDetails = detailsJSON(t, map[string]any{"graduated_percentage_ranges": []map[string]any{
			{"from_value": 0, "to_value": 100, "rate": "2.0", "units": "100.0", "flat_unit_amount": "1.0", "per_unit_total_amount": "2.0"},
			{"from_value": 100, "to_value": nil, "rate": "1.0", "units": "50.0", "flat_unit_amount": "0.0", "per_unit_total_amount": "0.5"},
		}})
	})
	return f
}

// fee adds a product fee of p billing October 2026 (product_fee).
func (f *catalogFix) fee(p catalog.Product, amount int64, mod func(fee *invoice.Fee)) *invoice.Fee {
	fee := newFee(f.g, core.FeeTypeProduct, func(fee *invoice.Fee) {
		fee.InvoiceID, fee.SubscriptionID, fee.ProductID = f.inv.ID, f.contract.ID, p.ID
		fee.Amount, fee.Currency = amount, eur()
		fee.Properties.From, fee.Properties.To = at("2026-10-01 00:00:00"), at("2026-11-01 00:00:00")
		if mod != nil {
			mod(fee)
		}
	})
	f.fees = append(f.fees, fee)
	return &f.fees[len(f.fees)-1]
}

// trueUp adds a true-up of the fee of amount parent.
func (f *catalogFix) trueUp(p catalog.Product, amount, parent int64) *invoice.Fee {
	var id core.FeeID
	for _, fee := range f.fees {
		if fee.Amount == parent {
			id = fee.ID
		}
	}
	return f.fee(p, amount, func(fee *invoice.Fee) { fee.TrueUpParentFeeID = id })
}

func (f *catalogFix) document() *Invoice {
	return &Invoice{Party: staticParty(), Invoice: f.inv, Fees: f.core.Fees(f.fees)}
}

func (f *catalogFix) writer() *writer {
	d := f.document()
	return newWriter(testCatalog(f.t), &d.Party, "", eur())
}

func (f *catalogFix) entries() (*writer, []*catalogEntry) {
	d := f.document()
	w := newWriter(testCatalog(f.t), &d.Party, "", eur())
	var fees []*Fee
	for i := range d.Fees {
		fees = append(fees, &d.Fees[i])
	}
	return w, catalogEntries(fees)
}

func (f *catalogFix) contracts() []catalogContract {
	w, es := f.entries()
	return w.catalogContracts(es)
}

func feeAmounts(fees []*Fee) []int64 {
	var out []int64
	for _, f := range fees {
		out = append(out, f.Fee.Amount)
	}
	return out
}

func TestCatalogSummary(t *testing.T) {
	for _, c := range []struct {
		name, line string
		mod        func(f *catalogFix)
		want       []summaryLine
	}{
		{"categories first, then standalone products", "75-77", nil, []summaryLine{{"Infrastructure", 1800}, {"Data transfer", 700}}},
		{
			"a paid-in-advance fee regrouped on the invoice", "109-115",
			func(f *catalogFix) { f.fee(f.transfer, 250, func(fee *invoice.Fee) { fee.PayInAdvance = true }) },
			[]summaryLine{{"Infrastructure", 1800}, {"Data transfer", 950}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogHelperSpec, c.line)
			f := newCatalogFix(t, invoice.TypeContract)
			if c.mod != nil {
				c.mod(f)
			}
			w, es := f.entries()
			if diff := cmp.Diff(c.want, w.catalogSummary(es), cmp.AllowUnexported(summaryLine{})); diff != "" {
				t.Errorf("summary (-want +got):\n%s", diff)
			}
		})
	}
}

// source: spec/views/helpers/product_catalog_invoice_helper_spec.rb:83-87
func TestContractName(t *testing.T) {
	display := "Growth plan"
	for _, c := range []struct {
		name string
		sub  subscription.Subscription
		plan catalog.Plan
		want string
	}{
		{"the contract's name", subscription.Subscription{Name: ptr("Platform")}, catalog.Plan{Name: "Growth", InvoiceDisplayName: &display}, "Platform"},
		{"the plan's invoice display name", subscription.Subscription{}, catalog.Plan{Name: "Growth", InvoiceDisplayName: &display}, "Growth plan"},
		{"the plan's name", subscription.Subscription{}, catalog.Plan{Name: "Growth"}, "Growth"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := contractName(&Subscription{Subscription: c.sub, Plan: c.plan}); got != c.want {
				t.Errorf("contract name: got = %q, want = %q", got, c.want)
			}
		})
	}
}

func TestCatalogContracts(t *testing.T) {
	t.Run("title", func(t *testing.T) {
		t.Logf("source: %s93-95", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		d := f.document()
		v := &invoiceView{writer: f.writer(), d: d, inv: &d.Invoice}
		cs := f.contracts()
		if len(cs) != 1 {
			t.Fatalf("contracts: got = %d, want = 1", len(cs))
		}
		if got, want := v.contractTitle(cs[0].contract), "Platform - Invoice INV-001 - PO-42"; got != want {
			t.Errorf("title: got = %q, want = %q", got, want)
		}
	})
	t.Run("grouped by category, product and filter, by name", func(t *testing.T) {
		t.Logf("source: %s97-107", catalogHelperSpec)
		s := newCatalogFix(t, invoice.TypeContract).contracts()[0].sections
		if len(s) != 2 {
			t.Fatalf("sections: got = %d, want = 2", len(s))
		}
		cat, standalone := s[0], s[1]
		var names, filters []string
		var amounts []int64
		for _, p := range cat.products {
			names, amounts = append(names, p.name), append(amounts, p.amount)
		}
		for _, fl := range cat.products[1].filters {
			filters = append(filters, fl.name)
		}
		if cat.name != "Infrastructure" || standalone.name != "" || standalone.amount != 700 {
			t.Errorf("sections: got = %q, %q (%d), want = Infrastructure, standalone (700)", cat.name, standalone.name, standalone.amount)
		}
		if diff := cmp.Diff([]string{"Analytics", "Compute"}, names); diff != "" {
			t.Errorf("products (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]int64{300, 1500}, amounts); diff != "" {
			t.Errorf("product amounts (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"Compute EU"}, filters); diff != "" {
			t.Errorf("filters (-want +got):\n%s", diff)
		}
		if got := standalone.products[0].name; got != "Data transfer" {
			t.Errorf("standalone product: got = %q, want = %q", got, "Data transfer")
		}
	})
	t.Run("a true-up on a filtered fee", func(t *testing.T) {
		t.Logf("source: %s118-127", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		f.trueUp(f.compute, 200, 500)
		compute := f.contracts()[0].sections[0].products[1]
		if diff := cmp.Diff([]int64{1000}, feeAmounts(compute.fees)); diff != "" {
			t.Errorf("unfiltered fees (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]int64{500, 200}, feeAmounts(compute.filters[0].fees)); diff != "" {
			t.Errorf("filter fees (-want +got):\n%s", diff)
		}
	})
	t.Run("true-ups on several fees of one product", func(t *testing.T) {
		t.Logf("source: %s129-144", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		f.fee(f.analytics, 400, nil)
		f.trueUp(f.analytics, 60, 400)
		f.trueUp(f.analytics, 30, 300)
		fees := f.contracts()[0].sections[0].products[0].fees
		if len(fees) != 4 {
			t.Fatalf("fees: got = %d, want = 4", len(fees))
		}
		for i, fee := range fees {
			if p := fee.Fee.TrueUpParentFeeID; !p.IsZero() && fees[i-1].Fee.ID != p {
				t.Errorf("fee %d: got = after %s, want = after its parent %s", i, fees[i-1].Fee.ID, p)
			}
		}
	})
}

type rowShape struct {
	Style  string
	Indent int
	Label  string
}

func shapes(rows []row, labels bool) []rowShape {
	var out []rowShape
	for _, r := range rows {
		s := rowShape{Style: r.Style, Indent: r.Indent}
		if labels && len(r.Cells[0].Text) > 0 {
			s.Label = r.Cells[0].Text[0]
		}
		out = append(out, s)
	}
	return out
}

func TestCatalogDetailRows(t *testing.T) {
	const period = "From 1 Oct to 31 Oct 2026"
	t.Run("a category section", func(t *testing.T) {
		t.Logf("source: %s153-169", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		w := f.writer()
		rows := w.catalogDetailRows(f.contracts()[0].sections[0])
		want := []rowShape{
			{rowGroup, 0, "Infrastructure"},
			{rowGroup, 1, "Analytics"},
			{rowSegment, 2, period},
			{rowGroup, 1, "Compute"},
			{rowSegment, 2, period},
			{rowFilter, 2, "Compute EU"},
			{rowSegment, 3, period},
		}
		if diff := cmp.Diff(want, shapes(rows, true)); diff != "" {
			t.Errorf("rows (-want +got):\n%s", diff)
		}
		if got := rows[0].Cells[3].Text[0]; got != "€18.00" {
			t.Errorf("category amount: got = %q, want = %q", got, "€18.00")
		}
		if got := rows[3].Cells[3].Text[0]; got != "€15.00" {
			t.Errorf("product amount: got = %q, want = %q", got, "€15.00")
		}
	})
	t.Run("standalone products", func(t *testing.T) {
		t.Logf("source: %s171-183", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		rows := f.writer().catalogDetailRows(f.contracts()[0].sections[1])
		want := []rowShape{{rowGroup, 0, ""}, {rowSegment, 1, ""}, {rowTier, 2, ""}, {rowTier, 2, ""}, {rowTier, 2, ""}}
		if diff := cmp.Diff(want, shapes(rows, false)); diff != "" {
			t.Errorf("rows (-want +got):\n%s", diff)
		}
	})
}

func TestCatalogFeeRows(t *testing.T) {
	for _, c := range []struct {
		name, line string
		pricing    bool
		want       []rowShape
	}{
		{"details one level under the period", "279-281", false, []rowShape{{rowSegment, 2, ""}, {rowTier, 3, ""}, {rowTier, 3, ""}}},
		{"conversion first, details one level deeper", "283-289", true, []rowShape{{rowSegment, 2, ""}, {rowTier, 3, ""}, {rowTier, 4, ""}, {rowTier, 4, ""}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogHelperSpec, c.line)
			f := newCatalogFix(t, invoice.TypeContract)
			fee := newFee(f.g, core.FeeTypeProduct, func(fee *invoice.Fee) {
				fee.Currency, fee.Units = eur(), d("3")
				fee.AmountDetails = detailsJSON(t, map[string]any{"per_unit_amount": "400.0", "flat_unit_amount": "100.0", "per_unit_total_amount": "1200.0"})
				fee.Properties.From, fee.Properties.To = at("2026-10-01 00:00:00"), at("2026-11-01 00:00:00")
				if c.pricing {
					fee.PricingUnitUsage = &invoice.PricingUnitUsage{ShortName: "CR", ConversionRate: d("0.5"), Amount: d0()}
				}
			})
			rows := f.writer().catalogFeeRows([]*Fee{{Fee: fee, RateModel: catalog.ChargeModelVolume}}, 2)
			if diff := cmp.Diff(c.want, shapes(rows, false)); diff != "" {
				t.Errorf("rows (-want +got):\n%s", diff)
			}
		})
	}
}

// source: spec/views/helpers/product_catalog_invoice_helper_spec.rb:324-340
func TestCatalogConversionRow(t *testing.T) {
	f := newCatalogFix(t, invoice.TypeContract)
	fee := newFee(f.g, core.FeeTypeProduct, func(fee *invoice.Fee) {
		fee.Currency, fee.Amount = eur(), 150_000
		fee.PricingUnitUsage = &invoice.PricingUnitUsage{ShortName: "CR", ConversionRate: d("0.5"), Amount: d("3000")}
	})
	rows := f.writer().catalogFeeRows([]*Fee{{Fee: fee}}, 2)
	if len(rows) != 2 {
		t.Fatalf("rows: got = %d, want = 2", len(rows))
	}
	r := rows[1]
	if got, want := r.Cells[0].Text[0], "Conversion rate: 1 CR = €0.50"; got != want {
		t.Errorf("label: got = %q, want = %q", got, want)
	}
	if got, want := r.Cells[3].Text[0], "€1,500.00"; got != want {
		t.Errorf("amount: got = %q, want = %q", got, want)
	}
}

func TestCatalogTiers(t *testing.T) {
	for _, c := range []struct {
		name, line string
		model      catalog.ChargeModel
		units      string
		amount     int64
		details    map[string]any
		want       []tier
	}{
		{
			"volume", "202-212", catalog.ChargeModelVolume, "3", 0,
			map[string]any{"per_unit_amount": "400.0", "flat_unit_amount": "100.0", "per_unit_total_amount": "1200.0"},
			[]tier{{"Fee per unit", "3", "€400.00", "€1,200.00"}, {"Flat fee for all units", "1", "€100.00", "€100.00"}},
		},
		{
			"volume without a flat fee", "214-218", catalog.ChargeModelVolume, "3", 0,
			map[string]any{"per_unit_amount": "400.0", "flat_unit_amount": "0.0", "per_unit_total_amount": "1200.0"},
			nil,
		},
		{
			"package", "221-232", catalog.ChargeModelPackage, "0", 18_000,
			map[string]any{"free_units": "500.0", "paid_units": "11845.0", "per_package_size": 1000, "per_package_unit_amount": "15.0"},
			[]tier{{"Free units for the first 500", "500", "€0.00", "€0.00"}, {"Fee per package", "11845", "€15.00 per 1000", "€180.00"}},
		},
		{
			"percentage", "234-252", catalog.ChargeModelPercentage, "0", 0,
			map[string]any{
				"rate": "2.9", "paid_units": "1250.0", "free_units": "100.0", "free_events": 2, "paid_events": 3,
				"fixed_fee_unit_amount": "0.3", "fixed_fee_total_amount": "0.9", "per_unit_total_amount": "36.25",
				"min_max_adjustment_total_amount": "1.5",
			},
			[]tier{
				{"Free units for 2 transactions", "100", "€0.00", "€0.00"},
				{"Rate on the amount", "1250", "2.9%", "€36.25"},
				{"Fixed fee per transaction", "3", "€0.30", "€0.90"},
				{"Adjustment for min/max per transaction", "1", "€1.50", "€1.50"},
			},
		},
		{"standard", "254-259", catalog.ChargeModelStandard, "0", 0, map[string]any{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogHelperSpec, c.line)
			f := newCatalogFix(t, invoice.TypeContract)
			fee := newFee(f.g, core.FeeTypeProduct, func(fee *invoice.Fee) {
				fee.Currency, fee.Units, fee.Amount = eur(), d(c.units), c.amount
				fee.AmountDetails = detailsJSON(t, c.details)
			})
			got := f.writer().tiers(&Fee{Fee: fee, RateModel: c.model})
			if diff := cmp.Diff(c.want, got, cmp.AllowUnexported(tier{})); diff != "" {
				t.Errorf("tiers (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("graduated percentage ranges", func(t *testing.T) {
		t.Logf("source: %s351-363", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		_, es := f.entries()
		var labels, prices []string
		for _, tr := range f.writer().tiers(es[3].fee) {
			labels, prices = append(labels, tr.label), append(prices, tr.price)
		}
		if diff := cmp.Diff([]string{"Fee for first 100 units", "Fee for remaining units", "Flat fee for first 100 units"}, labels); diff != "" {
			t.Errorf("labels (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"2%", "1%", "€1.00"}, prices); diff != "" {
			t.Errorf("unit prices (-want +got):\n%s", diff)
		}
	})
	t.Run("without graduated ranges", func(t *testing.T) {
		t.Logf("source: %s365-369", catalogHelperSpec)
		f := newCatalogFix(t, invoice.TypeContract)
		_, es := f.entries()
		if got := f.writer().tiers(es[2].fee); len(got) != 0 {
			t.Errorf("tiers: got = %v, want = none", got)
		}
	})
}

// source: spec/views/helpers/product_catalog_invoice_helper_spec.rb:342-349
func TestCatalogRangeLabel(t *testing.T) {
	w := newCatalogFix(t, invoice.TypeContract).writer()
	ten, fifty := d("10"), d("50")
	for _, c := range []struct {
		flat bool
		rg   rangeDetails
		want string
	}{
		{false, rangeDetails{From: d0(), To: &ten}, "Fee for first 10 units"},
		{false, rangeDetails{From: ten, To: &fifty}, "Fee for units up to 50"},
		{false, rangeDetails{From: fifty}, "Fee for remaining units"},
		{true, rangeDetails{From: ten, To: &fifty}, "Flat fee for units up to 50"},
	} {
		if got := w.rangeLabel(c.flat, &c.rg); got != c.want {
			t.Errorf("range label: got = %q, want = %q", got, c.want)
		}
	}
}

func TestCatalogPeriodLabel(t *testing.T) {
	for _, c := range []struct {
		name, line string
		fee        func(f *catalogFix) *invoice.Fee
		want       string
	}{
		{"the fee's period in the customer's time zone", "413-415", func(f *catalogFix) *invoice.Fee { return &f.fees[2] }, "From 1 Oct to 31 Oct 2026"},
		{"a true-up is named after its parent", "417-425", func(f *catalogFix) *invoice.Fee { return f.trueUp(f.analytics, 50, 300) }, "Analytics - True-up"},
		{"no billing period", "427-433", func(f *catalogFix) *invoice.Fee {
			f.fees[2].Properties = invoice.FeeProperties{}
			return &f.fees[2]
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogHelperSpec, c.line)
			f := newCatalogFix(t, invoice.TypeContract)
			id := c.fee(f).ID
			d := f.document()
			w := newWriter(testCatalog(t), &d.Party, "", eur())
			for i := range d.Fees {
				if d.Fees[i].Fee.ID == id {
					if got := w.periodLabel(&d.Fees[i]); got != c.want {
						t.Errorf("period label: got = %q, want = %q", got, c.want)
					}
				}
			}
		})
	}
}

func TestSingleEventFee(t *testing.T) {
	for _, c := range []struct {
		name, line  string
		typ         invoice.Type
		transaction string
		second      bool
		want        bool
	}{
		{"a fee billed on an event", "303", invoice.TypeContract, "evt-1", false, true},
		{"a fee billing its period in advance", "305-309", invoice.TypeContract, "", false, false},
		{"an invoice regrouping paid fees", "311-315", invoice.TypeAdvanceCharges, "evt-1", false, false},
		{"several fees", "317-321", invoice.TypeContract, "evt-1", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogHelperSpec, c.line)
			f := newCatalogFix(t, c.typ)
			f.fees = nil
			advance := func(tx string) func(fee *invoice.Fee) {
				return func(fee *invoice.Fee) { fee.PayInAdvance, fee.PayInAdvanceEventTransactionID = true, tx }
			}
			f.fee(f.compute, 400, advance(c.transaction))
			if c.second {
				f.fee(f.analytics, 100, advance("evt-2"))
			}
			d := f.document()
			v := &invoiceView{writer: f.writer(), d: d, inv: &d.Invoice}
			_, es := f.entries()
			if got := v.singleEventFee(es); got != c.want {
				t.Errorf("single event fee: got = %t, want = %t", got, c.want)
			}
		})
	}
}

// catalogTemplateFix is the template spec's invoice: a contract "Platform"
// billing 280 units of Compute (Infrastructure) for 28.00, from Hooli to
// Pied Piper.
func catalogTemplateFix(t *testing.T, typ invoice.Type, mod func(f *catalogFix)) *Invoice {
	f := newCatalogFix(t, typ)
	f.contract.PurchaseOrderNumber = nil
	f.core.Subscriptions[f.contract.ID] = f.contract
	f.fees = nil
	f.fee(f.compute, 2800, func(fee *invoice.Fee) {
		fee.Units, fee.PreciseUnitAmount = d("280"), d("0.1")
	})
	if mod != nil {
		mod(f)
	}
	doc := f.document()
	doc.BillingEntity.Name, doc.BillingEntity.LegalName, doc.BillingEntity.InvoiceFooter = "Hooli", nil, ptr("Hooli footer")
	doc.Customer.Name, doc.Customer.LegalName, doc.Customer.Firstname, doc.Customer.Lastname = ptr("Pied Piper"), nil, nil, nil
	return doc
}

func renderedText(t *testing.T, doc *Invoice) string {
	t.Helper()
	if got := doc.Template(); got != TemplateProductCatalog {
		t.Fatalf("template: got = %q, want = %q", got, TemplateProductCatalog)
	}
	w := newWriter(testCatalog(t), &doc.Party, "", eur())
	return strings.Join(w.invoiceLayout(doc).texts(), " ")
}

func TestInvoiceProductCatalog(t *testing.T) {
	space := regexp.MustCompile(`\s+`)
	for _, c := range []struct {
		name, line string
		typ        invoice.Type
		mod        func(f *catalogFix)
		doc        func(d *Invoice)
		want       []string
		match      []string
		absent     []string
	}{
		{name: "summary line per category", line: "53-55", want: []string{"Description Amount Infrastructure"}},
		{
			name: "details page per contract, down to the billing period", line: "57-60",
			want: []string{"Details Platform - Invoice INV-001", "Compute €28.00 From 1 Oct to 31 Oct 2026 280"},
		},
		{name: "from the billing entity to the customer", line: "62-64", match: []string{`From Hooli.*Bill to Pied Piper`}},
		{
			name: "payment due date", line: "66-70",
			doc:  func(doc *Invoice) { doc.Invoice.PaymentDueDate = day("2026-11-15") },
			want: []string{"Due date Nov 15, 2026"},
		},
		{
			name: "charges paid in advance", line: "72-80", typ: invoice.TypeAdvanceCharges,
			match: []string{`Already paid \S+`}, absent: []string{"Amount due", "Due date"},
		},
		{
			name: "prepaid credits", line: "82-88",
			doc:   func(doc *Invoice) { doc.Invoice.PrepaidCreditAmount = 500 },
			match: []string{`Prepaid credits -\S+5\.00`},
		},
		{
			name: "free and purchased prepaid credits", line: "90-96",
			doc: func(doc *Invoice) {
				doc.Invoice.PrepaidCreditAmount, doc.Invoice.PrepaidGrantedCreditAmount, doc.Invoice.PrepaidPurchasedCreditAmount = 500, 300, 200
			},
			match: []string{`Free credits -\S+3\.00 Prepaid credits -\S+2\.00`},
		},
		{
			name: "coupon", line: "98-109",
			doc: func(doc *Invoice) {
				doc.Invoice.CouponsAmount = 300
				doc.Coupons = []CouponCredit{{CouponName: "Launch", FixedAmount: 300, Currency: eur(), Amount: 300}}
			},
			match: []string{`Launch \(\S+3\.00\) -\S+3\.00 Subtotal`},
		},
		{
			name: "credit notes", line: "111-117",
			doc:   func(doc *Invoice) { doc.Invoice.CreditNotesAmount = 400 },
			match: []string{`Credit notes -\S+4\.00`},
		},
		{
			name: "tax on the whole invoice", line: "119-126",
			doc: func(doc *Invoice) {
				doc.AppliedTaxes = []invoice.AppliedTax{{TaxCode: "reverse_charge", TaxName: "VAT", TaxRate: d("20")}}
			},
			want:   []string{"Reverse charge - Tax liability shifted to customer"},
			absent: []string{"VAT (20"},
		},
		{
			name: "EU reverse charge mention", line: "128-137",
			doc: func(doc *Invoice) {
				doc.BillingEntity.EUTaxManagement = true
				doc.AppliedTaxes = []invoice.AppliedTax{{TaxCode: catalog.EUReverseChargeTaxCode, TaxName: "VAT", TaxRate: d0()}}
			},
			want: []string{"Reverse charge - Tax liability shifted to customer."},
		},
		{
			name: "a single fee for its period in advance", line: "139-146",
			mod:  func(f *catalogFix) { f.fees[0].PayInAdvance = true },
			want: []string{"Description Amount Infrastructure", "Details Platform"},
		},
		{
			name: "a single fee on event reception", line: "148-158",
			mod: func(f *catalogFix) {
				f.fees[0].PayInAdvance, f.fees[0].PayInAdvanceEventTransactionID = true, "evt-1"
			},
			want:   []string{"Description Quantity Unit price Amount Infrastructure"},
			match:  []string{`From 1 Oct to 31 Oct 2026 280 .*Subtotal`},
			absent: []string{"Description Amount Infrastructure", "Details Platform"},
		},
		{
			name: "self billed", line: "160-171",
			doc:    func(doc *Invoice) { doc.Invoice.SelfBilled = true },
			match:  []string{`From Pied Piper.*Bill to Hooli`},
			want:   []string{"This self-billing invoice was issued by the client on behalf of the partner"},
			absent: []string{"Hooli footer"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", catalogTemplateSpec, c.line)
			typ := c.typ
			if typ == "" {
				typ = invoice.TypeContract
			}
			doc := catalogTemplateFix(t, typ, c.mod)
			if c.doc != nil {
				c.doc(doc)
			}
			got := space.ReplaceAllString(strings.ReplaceAll(renderedText(t, doc), " ", " "), " ")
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
