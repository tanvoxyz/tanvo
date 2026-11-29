package documents

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/creditnote"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// Ports of spec/views/helpers/credit_note_product_catalog_helper_spec.rb,
// the product cases of spec/views/helpers/credit_note_details_helper_spec.rb
// and spec/views/app/views/templates/credit_notes/product_catalog/credit_note.slim_spec.rb.

const (
	creditCatalogHelperSpec  = "spec/views/helpers/credit_note_product_catalog_helper_spec.rb:"
	creditDetailsHelperSpec  = "spec/views/helpers/credit_note_details_helper_spec.rb:"
	creditCatalogTemplateSpc = "spec/views/app/views/templates/credit_notes/product_catalog/credit_note.slim_spec.rb:"
)

// credited is an amount a credit note credits of a fee.
type credited struct {
	fee    core.FeeID
	amount int64
}

// creditNote is a credit note of f's invoice crediting cs, in order.
func (f *catalogFix) creditNote(number string, cs ...credited) *CreditNote {
	cn := creditnote.CreditNote{
		Number: number, IssuingDate: day("2026-10-05"), Currency: f.inv.Currency,
		PreciseCouponsAdjustmentAmount: money.Zero, PreciseTaxesAmount: money.Zero,
	}
	for _, c := range cs {
		cn.Items = append(cn.Items, creditnote.Item{FeeID: c.fee, Amount: c.amount, PreciseAmount: money.NewFromInt(c.amount)})
		cn.TotalAmount += c.amount
	}
	cn.CreditAmount, cn.SubTotalExcludingTaxesAmount = cn.TotalAmount, cn.TotalAmount
	return &CreditNote{Party: staticParty(), CreditNote: cn, Invoice: f.inv, Fees: f.core.Fees(f.fees)}
}

func creditWriter(t *testing.T, d *CreditNote) *writer {
	return newWriter(testCatalog(t), &d.Party, "", d.CreditNote.Currency)
}

// creditContracts are the details pages of d's credited product fees.
func creditContracts(w *writer, d *CreditNote) ([]catalogContract, map[core.FeeID]int64) {
	items, _ := w.creditNoteItems(d)
	amounts := map[core.FeeID]int64{}
	for _, it := range items {
		amounts[it.fee.Fee.ID] = it.item.Amount
	}
	return w.catalogContracts(creditEntries(items)), amounts
}

// newCreditFix is the helper spec's invoice INV-001: the contract
// Platform (PO-42) and Compute (Infrastructure) with its filter Compute EU.
func newCreditFix(t *testing.T) *catalogFix {
	f := newCatalogFix(t, invoice.TypeContract)
	f.fees = nil
	return f
}

// source: spec/views/helpers/credit_note_product_catalog_helper_spec.rb:41-54
func TestCreditCatalogSummary(t *testing.T) {
	f := newCreditFix(t)
	fee := f.fee(f.compute, 1000, nil).ID
	f.fee(f.compute, 800, nil)
	d := f.creditNote("CN-001", credited{fee, 250})
	w := creditWriter(t, d)
	items, _ := w.creditNoteItems(d)
	got := w.catalogSummary(creditEntries(items))
	if diff := cmp.Diff([]summaryLine{{"Infrastructure", 250}}, got, cmp.AllowUnexported(summaryLine{})); diff != "" {
		t.Errorf("summary (-want +got):\n%s", diff)
	}
}

func TestCreditCatalogContracts(t *testing.T) {
	// The spec's credit note credits 300 of the filtered parent and 50 of
	// its true-up, and nothing of a third fee of 900.
	build := func(t *testing.T, parent, trueUp bool, mod func(f *catalogFix) []credited) (*writer, *CreditNote) {
		f := newCreditFix(t)
		p := f.fee(f.compute, 1000, func(fee *invoice.Fee) { fee.ProductFilterID = f.eu.ID }).ID
		u := f.fee(f.compute, 200, func(fee *invoice.Fee) { fee.TrueUpParentFeeID = p }).ID
		f.fee(f.compute, 900, nil)
		var cs []credited
		if parent {
			cs = append(cs, credited{p, 300})
		}
		if trueUp {
			cs = append(cs, credited{u, 50})
		}
		if mod != nil {
			cs = append(cs, mod(f)...)
		}
		d := f.creditNote("CN-001", cs...)
		return creditWriter(t, d), d
	}
	t.Run("credited totals by category, product and the parent's filter", func(t *testing.T) {
		t.Logf("source: %s68-76", creditCatalogHelperSpec)
		w, d := build(t, true, true, nil)
		cs, _ := creditContracts(w, d)
		if len(cs) != 1 || len(cs[0].sections) != 1 || len(cs[0].sections[0].products) != 1 {
			t.Fatalf("contracts: got = %+v, want = one contract, section and product", cs)
		}
		if got, want := w.creditContractTitle(d, cs[0].contract), "Platform - Credit note CN-001 - PO-42"; got != want {
			t.Errorf("title: got = %q, want = %q", got, want)
		}
		s := cs[0].sections[0]
		p := s.products[0]
		if s.name != "Infrastructure" || s.amount != 350 || p.amount != 350 {
			t.Errorf("section: got = %q %d, product %d, want = Infrastructure 350, product 350", s.name, s.amount, p.amount)
		}
		if len(p.filters) != 1 || p.filters[0].name != "Compute EU" {
			t.Fatalf("filters: got = %+v, want = Compute EU", p.filters)
		}
	})
	t.Run("only credited segment amounts", func(t *testing.T) {
		t.Logf("source: %s78-86", creditCatalogHelperSpec)
		w, d := build(t, true, true, nil)
		cs, amounts := creditContracts(w, d)
		rows := w.creditDetailRows(cs[0].sections[0], amounts)
		want := []rowShape{{rowGroup, 0, ""}, {rowGroup, 1, ""}, {rowFilter, 2, ""}, {rowSegment, 3, ""}, {rowSegment, 3, ""}}
		if diff := cmp.Diff(want, shapes(rows, false)); diff != "" {
			t.Errorf("rows (-want +got):\n%s", diff)
		}
		var got []string
		for _, r := range rows[3:] {
			if len(r.Cells) != 2 {
				t.Errorf("cells: got = %d, want = 2 (no units or unit price)", len(r.Cells))
			}
			got = append(got, r.Cells[1].Text[0])
		}
		if diff := cmp.Diff([]string{"€3.00", "€0.50"}, got); diff != "" {
			t.Errorf("amounts (-want +got):\n%s", diff)
		}
	})
	t.Run("the fee's name without a period", func(t *testing.T) {
		t.Logf("source: %s88-94", creditCatalogHelperSpec)
		f := newCreditFix(t)
		p := f.fee(f.compute, 1000, func(fee *invoice.Fee) { fee.Properties = invoice.FeeProperties{} }).ID
		d := f.creditNote("CN-001", credited{p, 300})
		w := creditWriter(t, d)
		cs, amounts := creditContracts(w, d)
		rows := w.creditDetailRows(cs[0].sections[0], amounts)
		if got := rows[len(rows)-1].Cells[0].Text[0]; got != "Compute" {
			t.Errorf("segment label: got = %q, want = %q", got, "Compute")
		}
	})
	t.Run("only the true-up credited", func(t *testing.T) {
		t.Logf("source: %s96-106", creditCatalogHelperSpec)
		w, d := build(t, false, true, nil)
		cs, _ := creditContracts(w, d)
		s := cs[0].sections[0]
		p := s.products[0]
		if s.name != "Infrastructure" || len(p.filters) != 1 || p.filters[0].name != "Compute EU" {
			t.Fatalf("section: got = %q, filters %+v, want = Infrastructure, Compute EU", s.name, p.filters)
		}
		if got := feeAmounts(p.filters[0].fees); len(got) != 1 || got[0] != 200 {
			t.Errorf("filter fees: got = %v, want = the true-up", got)
		}
	})
	t.Run("an uncategorized product", func(t *testing.T) {
		t.Logf("source: %s108-119", creditCatalogHelperSpec)
		w, d := build(t, true, true, func(f *catalogFix) []credited {
			return []credited{{f.fee(f.transfer, 125, nil).ID, 75}}
		})
		cs, _ := creditContracts(w, d)
		s := cs[0].sections[len(cs[0].sections)-1]
		if s.name != "" || s.amount != 75 || s.products[0].amount != 75 {
			t.Errorf("last section: got = %q %d (%d), want = uncategorized 75 (75)", s.name, s.amount, s.products[0].amount)
		}
	})
	t.Run("several contracts", func(t *testing.T) {
		t.Logf("source: %s121-136", creditCatalogHelperSpec)
		w, d := build(t, true, true, func(f *catalogFix) []credited {
			annual := f.addContract("Annual")
			return []credited{{f.fee(f.compute, 200, func(fee *invoice.Fee) { fee.SubscriptionID = annual.ID }).ID, 125}}
		})
		cs, _ := creditContracts(w, d)
		var titles []string
		var sums []int64
		for _, c := range cs {
			titles = append(titles, w.creditContractTitle(d, c.contract))
			var n int64
			for _, s := range c.sections {
				n += s.amount
			}
			sums = append(sums, n)
		}
		if diff := cmp.Diff([]string{"Annual - Credit note CN-001", "Platform - Credit note CN-001 - PO-42"}, titles); diff != "" {
			t.Errorf("titles (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]int64{125, 350}, sums); diff != "" {
			t.Errorf("totals (-want +got):\n%s", diff)
		}
	})
}

// creditDetailsFix is the details helper spec's contract product fee:
// "Usage" on a contract rate card, filtered by "Region" unless unfiltered.
type creditDetailsFix struct {
	*catalogFix
	card   core.SubscriptionRateCardID
	region catalog.ProductFilter
}

func newCreditDetailsFix(t *testing.T) *creditDetailsFix {
	f := &creditDetailsFix{catalogFix: newCreditFix(t)}
	f.card = core.MustParseID[core.SubscriptionRateCardID](f.g.uuid())
	f.region = catalog.ProductFilter{ID: core.MustParseID[core.ProductFilterID](f.g.uuid()), ProductID: f.compute.ID, Name: "region", InvoiceDisplayName: ptr("Region")}
	f.core.ProductFilters[f.region.ID] = f.region
	return f
}

// usage adds a product fee named name on card, filtered by filter unless
// zero, topping up parent unless zero.
func (f *creditDetailsFix) usage(name string, amount int64, card core.SubscriptionRateCardID, filter core.ProductFilterID, parent core.FeeID) core.FeeID {
	return f.fee(f.compute, amount, func(fee *invoice.Fee) {
		fee.InvoiceDisplayName, fee.SubscriptionRateCardID, fee.ProductFilterID, fee.TrueUpParentFeeID = ptr(name), card, filter, parent
	}).ID
}

func TestContractRows(t *testing.T) {
	trueUp := func(metric string) string { return metric + " - True-up" }
	for _, c := range []struct {
		name, line string
		build      func(f *creditDetailsFix) []credited
		want       [][2]string
	}{
		{
			"a billed product row for only the credited amount", "46-53",
			func(f *creditDetailsFix) []credited {
				return []credited{{f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{}), 500}}
			},
			[][2]string{{"Usage • Region", "€5.00"}},
		},
		{
			"the credited parent, then its credited child", "79-84",
			func(f *creditDetailsFix) []credited {
				p := f.usage("Usage", 3000, f.card, f.region.ID, core.FeeID{})
				return []credited{{p, 3000}, {f.usage("Usage true-up", 7000, f.card, core.ProductFilterID{}, p), 7000}}
			},
			[][2]string{{"Usage • Region", "€30.00"}, {trueUp("Usage true-up"), "€70.00"}},
		},
		{
			"an unfiltered parent, then its credited child", "86-97",
			func(f *creditDetailsFix) []credited {
				p := f.usage("Usage", 6000, f.card, core.ProductFilterID{}, core.FeeID{})
				return []credited{{p, 6000}, {f.usage("Usage true-up", 4000, f.card, core.ProductFilterID{}, p), 4000}}
			},
			[][2]string{{"Usage", "€60.00"}, {trueUp("Usage true-up"), "€40.00"}},
		},
		{
			"an uncredited child", "99-105",
			func(f *creditDetailsFix) []credited {
				p := f.usage("Usage", 3000, f.card, f.region.ID, core.FeeID{})
				f.usage("Usage true-up", 7000, f.card, core.ProductFilterID{}, p)
				return []credited{{p, 3000}}
			},
			[][2]string{{"Usage • Region", "€30.00"}},
		},
		{
			"only the true-up credited, standing alone", "108-124",
			func(f *creditDetailsFix) []credited {
				p := f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{})
				return []credited{{f.usage("Standalone true-up", 400, f.card, core.ProductFilterID{}, p), 400}}
			},
			[][2]string{{"Standalone true-up", "€4.00"}},
		},
		{
			"a standalone true-up on the card of another credited fee", "126-149",
			func(f *creditDetailsFix) []credited {
				u := f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{})
				p := f.usage("Uncredited parent", 300, f.card, core.ProductFilterID{}, core.FeeID{})
				return []credited{{u, 500}, {f.usage("Standalone child", 200, f.card, core.ProductFilterID{}, p), 200}}
			},
			[][2]string{{"Usage • Region", "€5.00"}, {"Standalone child", "€2.00"}},
		},
		{
			"unfiltered fees of a card, each on its row", "177-189",
			func(f *creditDetailsFix) []credited {
				return []credited{
					{f.usage("Usage", 1250, f.card, core.ProductFilterID{}, core.FeeID{}), 500},
					{f.usage("Second usage", 1000, f.card, core.ProductFilterID{}, core.FeeID{}), 300},
				}
			},
			[][2]string{{"Usage", "€5.00"}, {"Second usage", "€3.00"}},
		},
		{
			"the fees of a card, then their credited true-ups", "191-236",
			func(f *creditDetailsFix) []credited {
				a := f.usage("Usage", 8000, f.card, core.ProductFilterID{}, core.FeeID{})
				b := f.usage("Second usage", 10_500, f.card, core.ProductFilterID{}, core.FeeID{})
				return []credited{
					{a, 8000},
					{b, 10_500},
					{f.usage("Usage true-up", 8000, f.card, core.ProductFilterID{}, a), 8000},
					{f.usage("Second usage true-up", 3500, f.card, core.ProductFilterID{}, b), 3500},
				}
			},
			[][2]string{{"Usage", "€80.00"}, {"Second usage", "€105.00"}, {trueUp("Usage true-up"), "€80.00"}, {trueUp("Second usage true-up"), "€35.00"}},
		},
		{
			"a product on two rate cards", "239-261",
			func(f *creditDetailsFix) []credited {
				other := core.MustParseID[core.SubscriptionRateCardID](f.g.uuid())
				return []credited{
					{f.usage("Usage", 1250, f.card, core.ProductFilterID{}, core.FeeID{}), 500},
					{f.usage("Second usage", 1000, other, core.ProductFilterID{}, core.FeeID{}), 300},
				}
			},
			[][2]string{{"Usage", "€5.00"}, {"Second usage", "€3.00"}},
		},
		{
			"every fee filtered, each named with its filter", "277-287",
			func(f *creditDetailsFix) []credited {
				eu := catalog.ProductFilter{ID: core.MustParseID[core.ProductFilterID](f.g.uuid()), Name: "eu", InvoiceDisplayName: ptr("EU")}
				f.core.ProductFilters[eu.ID] = eu
				return []credited{
					{f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{}), 500},
					{f.usage("Second usage", 1000, f.card, eu.ID, core.FeeID{}), 300},
				}
			},
			[][2]string{{"Usage • Region", "€5.00"}, {"Second usage • EU", "€3.00"}},
		},
		{
			"fees sharing a filter, in first-seen order", "289-301",
			func(f *creditDetailsFix) []credited {
				return []credited{
					{f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{}), 500},
					{f.usage("Second usage", 1000, f.card, f.region.ID, core.FeeID{}), 300},
				}
			},
			[][2]string{{"Usage • Region", "€5.00"}, {"Second usage • Region", "€3.00"}},
		},
		{
			"a single filtered fee, no filter suffixes", "303-315",
			func(f *creditDetailsFix) []credited {
				return []credited{
					{f.usage("Usage", 1250, f.card, f.region.ID, core.FeeID{}), 500},
					{f.usage("Second usage", 1000, f.card, core.ProductFilterID{}, core.FeeID{}), 300},
				}
			},
			[][2]string{{"Usage", "€5.00"}, {"Second usage", "€3.00"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", creditDetailsHelperSpec, c.line)
			f := newCreditDetailsFix(t)
			d := f.creditNote("CN-001", c.build(f)...)
			var got [][2]string
			for _, r := range creditWriter(t, d).creditNoteRows(d) {
				got = append(got, [2]string{r.Cells[0].Text[0], r.Cells[2].Text[0]})
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("rows (-want +got):\n%s", diff)
			}
		})
	}
}

// catalogCreditTemplate is the template spec's credit note CN-001 of the
// invoice INV-001 (USD, PO-123, 999.99): the contract Platform billing
// Data Export (Infrastructure) as "Export Package" for 100.00, credited
// as cs builds it.
func catalogCreditTemplate(t *testing.T, number string, mod func(f *catalogFix, export core.FeeID) []credited) *CreditNote {
	f := newCreditFix(t)
	f.inv.Currency, f.inv.TotalAmount, f.inv.PurchaseOrderNumber = usd(), 99_999, ptr("PO-123")
	f.contract.PurchaseOrderNumber = nil
	f.core.Subscriptions[f.contract.ID] = f.contract
	export := f.addProduct("Data Export", catalog.ProductTypeMetered)
	export.ProductCategoryID = f.infra.ID
	f.core.Products[export.ID] = export
	usdFee := func(fee *invoice.Fee) { fee.Currency = usd() }
	fee := f.fee(export, 10_000, func(fee *invoice.Fee) { usdFee(fee); fee.InvoiceDisplayName = ptr("Export Package") }).ID
	cs := mod(f, fee)
	for i := range f.fees {
		f.fees[i].Currency = usd()
	}
	d := f.creditNote(number, cs...)
	d.Customer.Name, d.Customer.LegalName, d.Customer.Firstname, d.Customer.Lastname = ptr("Recipient Inc"), nil, nil, nil
	d.Customer.BillingAddress.Line1 = "2 Recipient Road"
	return d
}

func TestCreditNoteProductCatalog(t *testing.T) {
	space := regexp.MustCompile(`\s+`)
	uncredited := func(f *catalogFix) {
		f.fee(f.core.Products[f.fees[0].ProductID], 20_000, func(fee *invoice.Fee) { fee.InvoiceDisplayName = ptr("Uncredited Package") })
	}
	for _, c := range []struct {
		name, line string
		build      func(t *testing.T) *CreditNote
		want       []string
		match      []string
		absent     []string
		details    []string
		notDetails []string
	}{
		{
			name: "grouped product summary and credited details", line: "48-71",
			build: func(t *testing.T) *CreditNote {
				d := catalogCreditTemplate(t, "CN-001", func(f *catalogFix, fee core.FeeID) []credited {
					uncredited(f)
					return []credited{{fee, 500}}
				})
				d.CreditNote.TotalAmount, d.CreditNote.TaxesAmount, d.CreditNote.CreditAmount = 550, 50, 550
				return d
			},
			want:       []string{"Description Amount Infrastructure $5.00", "Total $5.50"},
			absent:     []string{"Export Package $5.00"},
			details:    []string{"Details", "Platform - Credit note CN-001 - PO-123", "Data Export", "$5.00", "From 1 Oct to 31 Oct 2026"},
			notDetails: []string{"$100.00", "$200.00", "$999.99", "Uncredited Package"},
		},
		{
			name: "taxes", line: "73-88",
			build: func(t *testing.T) *CreditNote {
				d := catalogCreditTemplate(t, "CN-001", func(f *catalogFix, fee core.FeeID) []credited { return []credited{{fee, 500}} })
				d.CreditNote.TotalAmount, d.CreditNote.TaxesAmount = 550, 50
				d.CreditNote.AppliedTaxes = []creditnote.AppliedTax{cnTax("VAT", "vat", "10", 500, 50)}
				return d
			},
			want: []string{"VAT (10.0% on $5.00) $0.50", "Total $5.50"},
		},
		{
			name: "self billed", line: "90-105",
			build: func(t *testing.T) *CreditNote {
				d := catalogCreditTemplate(t, "CN-001", func(f *catalogFix, fee core.FeeID) []credited { return []credited{{fee, 500}} })
				d.Invoice.SelfBilled, d.Invoice.PurchaseOrderNumber = true, nil
				return d
			},
			match:  []string{`From Recipient Inc.*2 Recipient Road.*Credit to ACME Corporation`},
			want:   []string{"This credit note on a self-billing invoice was issued by the client on behalf of the partner"},
			absent: []string{"$999.99"},
		},
		{
			name: "purchase order number and customer metadata", line: "107-118",
			build: func(t *testing.T) *CreditNote {
				d := catalogCreditTemplate(t, "CN-001", func(f *catalogFix, fee core.FeeID) []credited { return []credited{{fee, 500}} })
				d.Customer.Metadata = core.Metadata{{Key: "Department", Value: "Research", DisplayInInvoice: true}}
				return d
			},
			want: []string{"Purchase order number PO-123", "Department Research"},
		},
		{
			name: "a product fee and a non-product fee credited together", line: "120-148",
			build: func(t *testing.T) *CreditNote {
				var addOn core.FeeID
				d := catalogCreditTemplate(t, "CN-MIXED", func(f *catalogFix, fee core.FeeID) []credited {
					uncredited(f)
					a := catalog.AddOn{ID: f.g.addOn(), Name: "Support", Code: "support"}
					f.fees = append(f.fees, newFee(f.g, core.FeeTypeAddOn, func(fee *invoice.Fee) {
						fee.InvoiceID, fee.AddOnID, fee.Amount, fee.InvoiceDisplayName = f.inv.ID, a.ID, 2000, ptr("Priority Support")
					}))
					f.core.AddOns = map[core.AddOnID]catalog.AddOn{a.ID: a}
					addOn = f.fees[len(f.fees)-1].ID
					return []credited{{fee, 500}, {addOn, 200}}
				})
				return d
			},
			want:       []string{"Description Amount Export Package $5.00 Priority Support $2.00"},
			details:    []string{"Data Export", "$5.00"},
			notDetails: []string{"Priority Support", "Uncredited Package", "$100.00", "$200.00"},
		},
		{
			name: "many credited product rows", line: "150-175",
			build: func(t *testing.T) *CreditNote {
				return catalogCreditTemplate(t, "CN-LONG", func(f *catalogFix, _ core.FeeID) []credited {
					var cs []credited
					for i := range 25 {
						p := f.addProduct(fmt.Sprintf("Product %d", i), catalog.ProductTypeMetered)
						p.ProductCategoryID = f.infra.ID
						f.core.Products[p.ID] = p
						cs = append(cs, credited{f.fee(p, 100, func(fee *invoice.Fee) { fee.InvoiceDisplayName = ptr(fmt.Sprintf("Credit row %d", i)) }).ID, 100})
					}
					return cs
				})
			},
			details: []string{"Product 0", "Product 24", strings.Repeat("From 1 Oct to 31 Oct 2026 $1.00 ", 1)},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("source: %s%s", creditCatalogTemplateSpc, c.line)
			d := c.build(t)
			l := creditWriter(t, d).creditNoteLayout(d)
			norm := func(ss []string) string {
				return space.ReplaceAllString(strings.ReplaceAll(strings.Join(ss, " "), " ", " "), " ")
			}
			got := norm(l.texts())
			var details []string
			inDetails := false
			for _, b := range l.Blocks {
				if b.Kind == blockHeading && b.Break {
					inDetails = true
				}
				if inDetails {
					details = append(details, (&layout{Blocks: []block{b}}).texts()...)
				}
			}
			detailText := norm(details)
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
			for _, w := range c.details {
				if !strings.Contains(detailText, w) {
					t.Errorf("details: got = no %q, want = present in\n%s", w, detailText)
				}
			}
			for _, a := range c.notDetails {
				if strings.Contains(detailText, a) {
					t.Errorf("details: got = %q, want = absent in\n%s", a, detailText)
				}
			}
		})
	}
	t.Run("many credited product rows, each its period and credited amount", func(t *testing.T) {
		t.Logf("source: %s165-174", creditCatalogTemplateSpc)
		d := catalogCreditTemplate(t, "CN-LONG", func(f *catalogFix, _ core.FeeID) []credited {
			var cs []credited
			for i := range 25 {
				p := f.addProduct(fmt.Sprintf("Product %d", i), catalog.ProductTypeMetered)
				p.ProductCategoryID = f.infra.ID
				f.core.Products[p.ID] = p
				cs = append(cs, credited{f.fee(p, 100, nil).ID, 100})
			}
			return cs
		})
		w := creditWriter(t, d)
		cs, amounts := creditContracts(w, d)
		var products, labels, values []string
		for _, r := range w.creditDetailRows(cs[0].sections[0], amounts) {
			switch {
			case r.Style == rowGroup && r.Indent == 1:
				products = append(products, r.Cells[0].Text[0])
			case r.Style == rowSegment:
				labels, values = append(labels, r.Cells[0].Text[0]), append(values, strings.ReplaceAll(r.Cells[1].Text[0], " ", " "))
			}
		}
		if len(products) != 25 {
			t.Errorf("products: got = %d, want = 25", len(products))
		}
		for i := range labels {
			if labels[i] != "From 1 Oct to 31 Oct 2026" || values[i] != "$1.00" {
				t.Errorf("segment %d: got = %q %q, want = the period and $1.00", i, labels[i], values[i])
			}
		}
		if len(labels) != 25 {
			t.Errorf("segments: got = %d, want = 25", len(labels))
		}
	})
}
