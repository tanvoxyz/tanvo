package documents

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/documents/internal/i18n"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// Row styles of product catalog detail tables.
const (
	rowGroup   = "group"   // a category or product heading with its amount
	rowFilter  = "filter"  // a product filter heading
	rowSegment = "segment" // a billing period of a fee
	rowTier    = "tier"    // a conversion or tier line under a segment (muted)
)

// catalogEntry is a product fee in the product catalog hierarchy
// (ProductCatalogHierarchyHelper::Entry).
type catalogEntry struct {
	fee *Fee
	// productKey, categoryKey, filterKey and contractKey group the entries;
	// zero when there is none.
	productKey  core.ProductID
	categoryKey core.ProductCategoryID
	filterKey   core.ProductFilterID
	contractKey core.SubscriptionID
	// amt is the amount the entry counts for: the fee's, or the amount a
	// credit note credits of it.
	amt int64
}

func (e *catalogEntry) amount() int64 { return e.amt }

// productName is the product's invoice name, else the fee's.
func (w *writer) productName(f *Fee) string {
	if f.Product != nil {
		return f.Product.InvoiceName()
	}
	return w.invoiceName(f)
}

func categoryName(f *Fee) string {
	if f.ProductCategory == nil {
		return ""
	}
	return f.ProductCategory.InvoiceName()
}

func filterName(f *Fee) string {
	if f.ProductFilter == nil {
		return ""
	}
	return f.ProductFilter.InvoiceName()
}

// contractName is the name of a contract on invoices: its name, else its
// plan's invoice name (ProductCatalogInvoiceHelper.contract_name).
func contractName(s *Subscription) string {
	if s == nil {
		return ""
	}
	return s.InvoiceName()
}

func catalogEntries(fees []*Fee) []*catalogEntry {
	var out []*catalogEntry
	for _, f := range fees {
		if f.Fee.Type != core.FeeTypeProduct {
			continue
		}
		e := &catalogEntry{fee: f, productKey: f.Fee.ProductID, amt: f.Fee.Amount}
		if f.ProductCategory != nil {
			e.categoryKey = f.ProductCategory.ID
		}
		if f.ProductFilter != nil {
			e.filterKey = f.ProductFilter.ID
		}
		if f.Contract != nil {
			e.contractKey = f.Contract.Subscription.ID
		}
		out = append(out, e)
	}
	return out
}

func total(es []*catalogEntry) int64 {
	var n int64
	for _, e := range es {
		n += e.amount()
	}
	return n
}

// groupBy splits es by key in first-appearance order, as Ruby's group_by.
func groupBy[K comparable](es []*catalogEntry, key func(*catalogEntry) K) [][]*catalogEntry {
	idx := map[K]int{}
	var out [][]*catalogEntry
	for _, e := range es {
		k := key(e)
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], e)
	}
	return out
}

func byLowerName[T any](xs []T, name func(T) string) {
	slices.SortStableFunc(xs, func(a, b T) int { return cmp.Compare(strings.ToLower(name(a)), strings.ToLower(name(b))) })
}

// summaryLine is a line of a product catalog invoice's summary.
type summaryLine struct {
	name   string
	amount int64
}

// catalogSummary is ProductCatalogHierarchyHelper.summary_groups: one line
// per category, then one per standalone product, each by name.
//
// source: app/views/helpers/product_catalog_hierarchy_helper.rb:11-23
func (w *writer) catalogSummary(es []*catalogEntry) []summaryLine {
	var categorized, standalone []*catalogEntry
	for _, e := range es {
		if e.categoryKey.IsZero() {
			standalone = append(standalone, e)
		} else {
			categorized = append(categorized, e)
		}
	}
	var cats, prods []summaryLine
	for _, g := range groupBy(categorized, func(e *catalogEntry) core.ProductCategoryID { return e.categoryKey }) {
		cats = append(cats, summaryLine{name: categoryName(g[0].fee), amount: total(g)})
	}
	for _, g := range groupBy(standalone, func(e *catalogEntry) core.ProductID { return e.productKey }) {
		prods = append(prods, summaryLine{name: w.productName(g[0].fee), amount: total(g)})
	}
	name := func(l summaryLine) string { return l.name }
	byLowerName(cats, name)
	byLowerName(prods, name)
	return append(cats, prods...)
}

// catalogFilter is a product filter's fees in a details table.
type catalogFilter struct {
	name string
	fees []*Fee
}

// catalogProduct is a product's fees in a details table.
type catalogProduct struct {
	name    string
	amount  int64
	fees    []*Fee
	filters []catalogFilter
}

// catalogSection is a category's products (no name for the standalone
// products) in a details table.
type catalogSection struct {
	name     string
	amount   int64
	products []catalogProduct
}

// catalogContract is a details page: a contract's sections.
type catalogContract struct {
	contract *Subscription
	sections []catalogSection
}

// catalogContracts is ProductCatalogHierarchyHelper.contract_groups with
// its sections: the contracts by name, each with its categories by name
// and then its standalone products.
//
// source: app/views/helpers/product_catalog_hierarchy_helper.rb:25-53
func (w *writer) catalogContracts(es []*catalogEntry) []catalogContract {
	var out []catalogContract
	for _, g := range groupBy(es, func(e *catalogEntry) core.SubscriptionID { return e.contractKey }) {
		out = append(out, catalogContract{contract: g[0].fee.Contract, sections: w.catalogSections(g)})
	}
	byLowerName(out, func(c catalogContract) string { return contractName(c.contract) })
	return out
}

func (w *writer) catalogSections(es []*catalogEntry) []catalogSection {
	var categorized, uncategorized []*catalogEntry
	for _, e := range es {
		if e.categoryKey.IsZero() {
			uncategorized = append(uncategorized, e)
		} else {
			categorized = append(categorized, e)
		}
	}
	var out []catalogSection
	for _, g := range groupBy(categorized, func(e *catalogEntry) core.ProductCategoryID { return e.categoryKey }) {
		out = append(out, catalogSection{name: categoryName(g[0].fee), amount: total(g), products: w.catalogProducts(g)})
	}
	byLowerName(out, func(s catalogSection) string { return s.name })
	if len(uncategorized) > 0 {
		out = append(out, catalogSection{amount: total(uncategorized), products: w.catalogProducts(uncategorized)})
	}
	return out
}

func (w *writer) catalogProducts(es []*catalogEntry) []catalogProduct {
	var out []catalogProduct
	for _, g := range groupBy(es, func(e *catalogEntry) core.ProductID { return e.productKey }) {
		var plain, filtered []*catalogEntry
		for _, e := range g {
			if e.filterKey.IsZero() {
				plain = append(plain, e)
			} else {
				filtered = append(filtered, e)
			}
		}
		p := catalogProduct{name: w.productName(g[0].fee), amount: total(g), fees: byPeriod(plain)}
		for _, fg := range groupBy(filtered, func(e *catalogEntry) core.ProductFilterID { return e.filterKey }) {
			p.filters = append(p.filters, catalogFilter{name: filterName(fg[0].fee), fees: byPeriod(fg)})
		}
		byLowerName(p.filters, func(f catalogFilter) string { return f.name })
		out = append(out, p)
	}
	byLowerName(out, func(p catalogProduct) string { return p.name })
	return out
}

// byPeriod orders fees by their (parent's) period start, then by parent,
// each true-up after the fee it tops up.
//
// source: app/views/helpers/product_catalog_hierarchy_helper.rb:59-65
func byPeriod(es []*catalogEntry) []*Fee {
	fees := make([]*Fee, 0, len(es))
	for _, e := range es {
		fees = append(fees, e.fee)
	}
	parent := func(f *Fee) *invoice.Fee {
		if f.TrueUpParent != nil {
			return f.TrueUpParent
		}
		return &f.Fee
	}
	slices.SortStableFunc(fees, func(a, b *Fee) int {
		pa, pb := parent(a), parent(b)
		return cmp.Or(
			pa.Properties.From.Compare(pb.Properties.From),
			cmp.Compare(pa.ID.String(), pb.ID.String()),
			cmp.Compare(trueUpRank(a), trueUpRank(b)),
		)
	})
	return fees
}

func trueUpRank(f *Fee) int {
	if f.Fee.TrueUpParentFeeID.IsZero() {
		return 0
	}
	return 1
}

// --- detail rows --------------------------------------------------------------

// unbreakable keeps a value on one line (ProductCatalogInvoiceHelper.unbreakable).
func unbreakable(s string) string { return strings.ReplaceAll(s, " ", " ") }

func catalogRow(style string, indent int, label, units, price, amount string) row {
	return row{Style: style, Indent: indent, Cells: []cell{txt(label), txt(units), txt(unbreakable(price)), txt(unbreakable(amount))}}
}

func groupRow(indent int, label, amount string) row {
	return row{Style: rowGroup, Indent: indent, Cells: []cell{bold(label), {}, {}, bold(amount)}}
}

// catalogDetailRows is ProductCatalogInvoiceHelper.detail_rows: the
// category, then each product with its fees, then each of its filters
// with theirs.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:193-208
func (w *writer) catalogDetailRows(s catalogSection) []row {
	depth := 0
	var rows []row
	if s.name != "" {
		depth = 1
		rows = append(rows, groupRow(0, s.name, w.money(s.amount)))
	}
	for _, p := range s.products {
		rows = append(rows, groupRow(depth, p.name, w.money(p.amount)))
		rows = append(rows, w.catalogFeeRows(p.fees, depth+1)...)
		for _, f := range p.filters {
			rows = append(rows, row{Style: rowFilter, Indent: depth + 1, Cells: []cell{bold(f.name), {}, {}, {}}})
			rows = append(rows, w.catalogFeeRows(f.fees, depth+2)...)
		}
	}
	return rows
}

// catalogFeeRows are a billing period row per fee, with its conversion and
// tier rows.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:210-249
func (w *writer) catalogFeeRows(fees []*Fee, indent int) []row {
	var rows []row
	for _, f := range fees {
		fee := &f.Fee
		rows = append(rows, catalogRow(rowSegment, indent, w.periodLabel(f), units(fee.Units), w.preciseUnitAmount(fee), w.feeAmount(fee)))
		detail := indent + 1
		if u := fee.PricingUnitUsage; u != nil {
			rate := w.l.MoneyPrecise(i18n.NormalizePrecision(u.ConversionRate), currencyOr(fee.Currency, w.cur))
			rows = append(rows, catalogRow(rowTier, indent+1, w.l.T("invoice.conversion_rate")+": 1 "+u.ShortName+" = "+rate,
				"", "", w.l.Money(fee.Amount, currencyOr(fee.Currency, w.cur))))
			detail = indent + 2
		}
		for _, t := range w.tiers(f) {
			rows = append(rows, catalogRow(rowTier, detail, t.label, t.units, t.price, t.amount))
		}
	}
	return rows
}

// periodLabel is ProductCatalogInvoiceHelper.period_label: a true-up's
// metric, else the fee's period in the customer's time zone.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:63-77
func (w *writer) periodLabel(f *Fee) string {
	if p := f.TrueUpParent; p != nil {
		parent := *f
		parent.Fee = *p
		return w.l.T("invoice.true_up_metric", i18n.A("metric", w.invoiceName(&parent)))
	}
	from, to := f.Fee.Properties.From, f.Fee.Properties.To
	if from.IsZero() || to.IsZero() {
		return ""
	}
	return w.l.T("invoice.from_to_date",
		i18n.A("from_date", w.l.Strftime(w.localDate(from), "%-d %b")),
		i18n.A("to_date", w.l.Strftime(w.endDate(to), "%-d %b %Y")))
}

// tier is a line breaking down a fee's amount.
type tier struct{ label, units, price, amount string }

// tiers is ProductCatalogInvoiceHelper.tiers: graduated ranges, else the
// lines of the fee's rate model; none for a true-up or blank details.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:79-191
func (w *writer) tiers(f *Fee) []tier {
	fee := &f.Fee
	d := details(fee)
	if !fee.TrueUpParentFeeID.IsZero() || d == nil {
		return nil
	}
	if d.GraduatedRanges != nil {
		return w.graduatedTiers(fee, d.GraduatedRanges, false)
	}
	if d.GraduatedPercentageRanges != nil {
		return w.graduatedTiers(fee, d.GraduatedPercentageRanges, true)
	}
	switch f.RateModel {
	case catalog.ChargeModelVolume:
		return w.volumeTiers(fee, d)
	case catalog.ChargeModelPackage:
		return w.packageTiers(fee, d)
	case catalog.ChargeModelPercentage:
		return w.percentageTiers(fee, d)
	}
	return nil
}

func rangeLabelKey(flat bool, rg *rangeDetails) string {
	prefix := "invoice.tiers.fee_for_"
	if flat {
		prefix = "invoice.tiers.flat_fee_for_"
	}
	switch {
	case rg.To == nil:
		return prefix + "remaining"
	case rg.From.IsZero():
		return prefix + "first"
	}
	return prefix + "next"
}

func (w *writer) rangeLabel(flat bool, rg *rangeDetails) string {
	upTo := ""
	if rg.To != nil {
		upTo = plain(*rg.To)
	}
	return w.l.T(rangeLabelKey(flat, rg), i18n.A("up_to", upTo))
}

func (w *writer) graduatedTiers(fee *invoice.Fee, ranges []rangeDetails, percentage bool) []tier {
	var out, flat []tier
	for i := range ranges {
		rg := &ranges[i]
		price := w.withPrecision(fee, rg.PerUnitAmount)
		if percentage {
			price = rg.Rate.String()
		}
		out = append(out, tier{w.rangeLabel(false, rg), units(rg.Units), price, w.asCurrency(fee, rg.PerUnitTotalAmount)})
		if rg.FlatUnitAmount.IsPositive() {
			v := w.asCurrency(fee, rg.FlatUnitAmount)
			flat = append(flat, tier{w.rangeLabel(true, rg), "1", v, v})
		}
	}
	return append(out, flat...)
}

// volumeTiers are empty without a flat fee: the per-unit line would repeat
// the period line.
func (w *writer) volumeTiers(fee *invoice.Fee, d *amountDetails) []tier {
	flat := dec(d.FlatUnitAmount)
	if !flat.IsPositive() {
		return nil
	}
	v := w.asCurrency(fee, flat)
	return []tier{
		{w.l.T("invoice.volume.fee_per_unit"), units(fee.Units), w.withPrecision(fee, dec(d.PerUnitAmount)), w.asCurrency(fee, dec(d.PerUnitTotalAmount))},
		{w.l.T("invoice.volume.flat_fee_for_all_units"), "1", v, v},
	}
}

func (w *writer) freeTier(fee *invoice.Fee, label, u string) tier {
	zero := w.asCurrency(fee, money.Zero)
	return tier{label, u, zero, zero}
}

func (w *writer) packageTiers(fee *invoice.Fee, d *amountDetails) []tier {
	var out []tier
	if free := dec(d.FreeUnits); free.IsPositive() {
		u := units(free)
		out = append(out, w.freeTier(fee, w.l.T("invoice.package.free_units_for_the_first", i18n.A("count", u)), u))
	}
	price := w.l.T("invoice.package.fee_per_package_unit_price",
		i18n.A("amount", w.withPrecision(fee, dec(d.PerPackageUnitAmount))), i18n.A("package_size", plain(dec(d.PerPackageSize))))
	return append(out, tier{w.l.T("invoice.package.fee_per_package"), units(dec(d.PaidUnits)), price, w.feeAmount(fee)})
}

func (w *writer) percentageTiers(fee *invoice.Fee, d *amountDetails) []tier {
	var out []tier
	if free := dec(d.FreeUnits); free.IsPositive() {
		n, _ := dec(d.FreeEvents).Int64()
		out = append(out, w.freeTier(fee, w.l.Plural("invoice.percentage.free_units_per_transaction", n), units(free)))
	}
	out = append(out, tier{
		w.l.T("invoice.percentage.percentage_rate_on_amount"), units(dec(d.PaidUnits)), d.Rate.String(),
		w.asCurrency(fee, dec(d.PerUnitTotalAmount)),
	})
	if fixed := dec(d.FixedFeeUnitAmount); fixed.IsPositive() {
		n, _ := dec(d.PaidEvents).Int64()
		out = append(out, tier{
			w.l.T("invoice.percentage.fee_per_transaction"), strconv.FormatInt(n, 10), w.asCurrency(fee, fixed),
			w.asCurrency(fee, dec(d.FixedFeeTotalAmount)),
		})
	}
	if adj := dec(d.MinMaxAdjustmentTotalAmount); !adj.IsZero() {
		v := w.asCurrency(fee, adj)
		out = append(out, tier{w.l.T("invoice.percentage.adjustment_per_transaction"), "1", v, v})
	}
	return out
}

// --- invoice --------------------------------------------------------------------

// catalogColumns are a details table's description, quantity, unit price
// and amount columns.
func catalogColumns() []column {
	return []column{{52, "left"}, {14, "right"}, {20, "right"}, {14, "right"}}
}

func (w *writer) catalogDetailsTable(s catalogSection, gap bool) block {
	l := w.l
	rows := []row{{Style: rowHead, Cells: []cell{
		txt(l.T("invoice.description")), txt(l.T("invoice.quantity")), txt(l.T("invoice.unit_price")), txt(l.T("invoice.amount")),
	}}}
	rows = append(rows, w.catalogDetailRows(s)...)
	return block{Kind: blockTable, Style: "catalog", Columns: catalogColumns(), Rows: rows, Gap: gap}
}

// singleEventFee reports whether the invoice was billed on the reception of
// an event: it holds a single pay-in-advance product fee.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:279-282
func (v *invoiceView) singleEventFee(es []*catalogEntry) bool {
	return v.inv.Type != invoice.TypeAdvanceCharges && len(es) == 1 && es[0].fee.Fee.PayInAdvanceEventTransactionID != ""
}

// catalogInvoiceLayout is invoices/product_catalog/contract.slim: the
// header, a summary line per category and standalone product (or, for an
// invoice billed on an event, its details), the totals, notices, sections
// and footer, then a details page per contract.
//
// source: app/views/templates/invoices/product_catalog/contract.slim:1-106
func (v *invoiceView) catalogInvoiceLayout() *layout {
	w, d := v.writer, v.d
	self := v.inv.SelfBilled
	l := w.newLayout(v.documentName(), &d.Party, !self)
	l.Info = append(l.Info, [2]string{w.l.T("invoice.invoice_number"), v.inv.Number})
	if po := present(v.inv.PurchaseOrderNumber); po != "" {
		l.Info = append(l.Info, [2]string{w.l.T("invoice.purchase_order_number"), po})
	}
	l.Info = append(l.Info,
		[2]string{w.l.T("invoice.issue_date"), w.date(v.inv.IssuingDate)},
		[2]string{w.l.T("invoice.payment_term"), w.paymentTermText(d)})
	advance := v.inv.Type == invoice.TypeAdvanceCharges
	if !advance {
		l.Info = append(l.Info, [2]string{w.l.T("invoice.payment_due_date"), w.date(v.inv.PaymentDueDate)})
	}
	l.Meta = append(l.Meta, metadataRows(&d.Customer)...)
	from := party{Title: w.l.T("invoice.bill_from"), Lines: w.billingEntityLines(&d.BillingEntity)}
	to := party{Title: w.l.T("invoice.bill_to"), Lines: w.customerLines(&d.Customer, true, false)}
	if self {
		from.Lines, to.Lines = to.Lines, from.Lines
	}
	l.Parties = []party{from, to}

	es := catalogEntries(v.fees)
	contracts := w.catalogContracts(es)
	single := v.singleEventFee(es)
	if single {
		for _, c := range contracts {
			for _, s := range c.sections {
				l.Blocks = append(l.Blocks, w.catalogDetailsTable(s, false))
			}
		}
	} else {
		rows := []row{{Style: rowHead, Cells: []cell{txt(w.l.T("invoice.description")), txt(w.l.T("invoice.amount"))}}}
		for _, s := range w.catalogSummary(es) {
			rows = append(rows, row{Style: rowFee, Cells: []cell{txt(s.name), txt(w.money(s.amount))}})
		}
		l.Blocks = append(l.Blocks, tableBlock(twoColumns(), rows, false))
	}
	l.Blocks = append(l.Blocks, v.catalogTotals(advance))
	v.euNotice(l)
	v.customSections(l)
	footerText := breakLines(present(d.BillingEntity.InvoiceFooter))
	if self {
		footerText = breakLines(w.l.T("invoice.self_billed.footer"))
	}
	w.footer(l, v.inv.Number, footerText)
	if !single {
		for _, c := range contracts {
			l.Blocks = append(l.Blocks,
				block{Kind: blockHeading, Text: w.l.T("invoice.details_title"), Break: true},
				block{Kind: blockText, Style: "body3", Lines: []string{v.contractTitle(c.contract)}})
			for _, s := range c.sections {
				l.Blocks = append(l.Blocks, w.catalogDetailsTable(s, true))
			}
		}
	}
	return l
}

// contractTitle is the subtitle of a contract's details page: the
// contract's name, the invoice's name and number, and the purchase order
// number of the invoice, else of the contract.
//
// source: app/views/helpers/product_catalog_invoice_helper.rb:346-349
func (v *invoiceView) contractTitle(c *Subscription) string {
	po := present(v.inv.PurchaseOrderNumber)
	if po == "" && c != nil {
		po = present(c.Subscription.PurchaseOrderNumber)
	}
	return strings.Join(nonEmpty([]string{contractName(c), v.documentName() + " " + v.inv.Number, po}), " - ")
}

// catalogTotals are the totals of a product catalog invoice: coupons, sub
// total, taxes, credit notes, prepaid credits, total and amount due.
//
// source: app/views/templates/invoices/product_catalog/contract.slim:33-76
func (v *invoiceView) catalogTotals(advance bool) block {
	t := &totals{v: v}
	t.coupons()
	t.add(v.l.T("invoice.sub_total_without_tax"), v.money(v.inv.SubTotalExcludingTaxesAmount))
	taxes := slices.Clone(v.d.AppliedTaxes)
	slices.SortStableFunc(taxes, func(a, b invoice.AppliedTax) int { return b.TaxRate.Cmp(a.TaxRate) })
	for _, at := range taxes {
		if slices.Contains(wholeInvoiceTaxCodes, at.TaxCode) {
			t.add(v.l.T("invoice.tax_name_only."+at.TaxCode), "")
			continue
		}
		t.add(v.l.T("invoice.tax_name", i18n.A("name", at.TaxName), i18n.A("rate", i18n.RubyFloat(at.TaxRate)),
			i18n.A("amount", v.money(at.TaxableAmount()))), v.money(at.Amount))
	}
	t.creditNotes()
	inv := v.inv
	switch {
	case inv.PrepaidGrantedCreditAmount > 0 || inv.PrepaidPurchasedCreditAmount > 0:
		if inv.PrepaidGrantedCreditAmount > 0 {
			t.neg(v.l.T("invoice.free_credits"), inv.PrepaidGrantedCreditAmount)
		}
		if inv.PrepaidPurchasedCreditAmount > 0 {
			t.neg(v.l.T("invoice.prepaid_credits"), inv.PrepaidPurchasedCreditAmount)
		}
	case inv.PrepaidCreditAmount > 0:
		t.neg(v.l.T("invoice.prepaid_credits"), inv.PrepaidCreditAmount)
	}
	if advance {
		t.strong(v.l.T("invoice.already_paid"), v.money(inv.TotalAmount))
	} else {
		t.strong(v.l.T("invoice.total"), v.money(inv.TotalAmount))
		t.strong(v.l.T("invoice.total_due_amount"), v.money(inv.TotalDueAmount()))
	}
	return t.block()
}
