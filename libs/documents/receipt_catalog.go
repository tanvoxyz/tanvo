package documents

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/documents/internal/i18n"
)

// receiptContract is a contract of a product catalog invoice and its
// product fees, as a receipt lists them.
type receiptContract struct {
	contract *Subscription
	fees     []*Fee
}

// receiptContracts is ProductCatalogReceiptHelper.contracts: the product
// fees by contract, sorted by contract name.
func receiptContracts(fees []*Fee) []receiptContract {
	var out []receiptContract
	index := map[core.SubscriptionID]int{}
	for _, f := range fees {
		if f.Fee.Type != core.FeeTypeProduct {
			continue
		}
		id := f.Fee.SubscriptionID
		i, ok := index[id]
		if !ok {
			i = len(out)
			index[id] = i
			out = append(out, receiptContract{contract: f.Contract})
		}
		out[i].fees = append(out[i].fees, f)
	}
	slices.SortStableFunc(out, func(a, b receiptContract) int {
		return strings.Compare(strings.ToLower(contractName(a.contract)), strings.ToLower(contractName(b.contract)))
	})
	return out
}

// receiptPeriod is ProductCatalogReceiptHelper::Period.
type receiptPeriod struct {
	period billingPeriod
	fees   []*Fee
}

// receiptPeriods is ProductCatalogReceiptHelper.periods: the fees by
// billing period, fixed products first, then metered ones, each by title,
// and every true-up right after the fee it tops up.
func (w *writer) receiptPeriods(fees []*Fee) []receiptPeriod {
	var trueUps, billed []*Fee
	for _, f := range fees {
		if f.Fee.TrueUpParentFeeID.IsZero() {
			billed = append(billed, f)
		} else {
			trueUps = append(trueUps, f)
		}
	}
	var out []receiptPeriod
	for _, f := range billed {
		p := billingPeriod{f.Fee.Properties.From, f.Fee.Properties.To}
		i := slices.IndexFunc(out, func(rp receiptPeriod) bool { return rp.period == p })
		if i < 0 {
			i = len(out)
			out = append(out, receiptPeriod{period: p})
		}
		out[i].fees = append(out[i].fees, f)
	}
	slices.SortStableFunc(out, func(a, b receiptPeriod) int { return a.period.from.Compare(b.period.from) })
	fixed := func(f *Fee) int {
		if f.Product != nil && f.Product.ProductType == catalog.ProductTypeFixed {
			return 0
		}
		return 1
	}
	for i := range out {
		ordered := slices.Clone(out[i].fees)
		slices.SortStableFunc(ordered, func(a, b *Fee) int {
			return cmp.Or(cmp.Compare(fixed(a), fixed(b)), strings.Compare(strings.ToLower(w.feeTitle(a)), strings.ToLower(w.feeTitle(b))))
		})
		var fs []*Fee
		for _, f := range ordered {
			fs = append(fs, f)
			for _, t := range trueUps {
				if t.Fee.TrueUpParentFeeID == f.Fee.ID {
					fs = append(fs, t)
				}
			}
		}
		out[i].fees = fs
	}
	return out
}

// receiptDetailed is ProductCatalogReceiptHelper.detailed?: a fee with an
// amount and details, priced by a rate model with a v1 detail partial
// (the others render as a single line).
func receiptDetailed(f *Fee) bool {
	if f.Fee.Amount == 0 || details(&f.Fee) == nil {
		return false
	}
	switch f.RateModel {
	case catalog.ChargeModelGraduated, catalog.ChargeModelGraduatedPercentage, catalog.ChargeModelPercentage,
		catalog.ChargeModelVolume, catalog.ChargeModelPackage:
		return true
	}
	return false
}

// ratePercentage is ProductCatalogReceiptHelper.percentage?.
func ratePercentage(f *Fee) bool {
	return f.RateModel == catalog.ChargeModelPercentage || f.RateModel == catalog.ChargeModelGraduatedPercentage
}

// contractTotal is ProductCatalogReceiptHelper.contract_total: the fees'
// amounts with their taxes.
func contractTotal(fees []*Fee) int64 {
	var n int64
	for _, f := range fees {
		n += f.Fee.Amount + f.Fee.TaxesAmount
	}
	return n
}

// receiptCatalog is the body of the receipt of a product catalog invoice
// (payment_receipts/product_catalog.slim), and the contract detail pages
// that follow its footer.
func (v *invoiceView) receiptCatalog() (body, pages []block) {
	contracts := receiptContracts(v.fees)
	switch {
	case v.inv.Type == invoice.TypeAdvanceCharges:
		body = v.receiptAdvanceFees(contracts)
	case len(contracts) == 1:
		body = v.receiptContract(contracts[0], false)
	default:
		r := &feeRows{w: v.writer}
		r.head(v.l.T("invoice.item"), v.l.T("invoice.amount"))
		for _, c := range contracts {
			r.add(rowFee, bold(contractName(c.contract)), txt(v.money(contractTotal(c.fees))))
		}
		body = []block{tableBlock(twoColumns(), r.rows, false), v.full(false, v.totalKey())}
		for _, c := range contracts {
			pages = append(pages, v.receiptContract(c, true)...)
		}
	}
	return body, pages
}

// receiptAdvanceFees is product_catalog/_advance_fees: every fee by
// payment date, then the totals.
func (v *invoiceView) receiptAdvanceFees(contracts []receiptContract) []block {
	var fees []*Fee
	for _, c := range contracts {
		fees = append(fees, c.fees...)
	}
	paid := func(f *Fee) time.Time {
		if f.Fee.SucceededAt != nil {
			return *f.Fee.SucceededAt
		}
		return f.Fee.CreatedAt
	}
	slices.SortStableFunc(fees, func(a, b *Fee) int {
		return cmp.Or(paid(a).Compare(paid(b)), a.Fee.CreatedAt.Compare(b.Fee.CreatedAt))
	})
	r := &feeRows{w: v.writer}
	r.fiveHead(v.l.T("invoice.item"))
	for _, f := range fees {
		var sub []string
		if t := f.Fee.SucceededAt; t != nil {
			sub = append(sub, v.date(v.localDate(*t)))
		}
		r.add(rowFee, bold(v.feeTitle(f), sub...), txt(units(f.Fee.Units)), txt(v.preciseUnitAmount(&f.Fee)),
			feeTaxes(&f.Fee), txt(v.feeAmount(&f.Fee)))
	}
	return []block{tableBlock(fiveColumns(), r.rows, false), v.full(false, v.totalKey())}
}

// receiptContract is product_catalog/_contract: the contract's fees per
// billing period, then its total (several) or the receipt's totals.
func (v *invoiceView) receiptContract(c receiptContract, several bool) []block {
	out := []block{{Kind: blockHeading, Text: v.l.T("invoice.details", i18n.A("resource", contractName(c.contract))), Break: several}}
	for i, p := range v.receiptPeriods(c.fees) {
		r := &feeRows{w: v.writer}
		if p.period.from.IsZero() || p.period.to.IsZero() {
			r.fiveHead("")
		} else {
			v.periodHeader(r, p.period)
		}
		for _, f := range p.fees {
			v.receiptFee(r, f)
		}
		out = append(out, tableBlock(fiveColumns(), r.rows, i > 0))
	}
	if several {
		t := &totals{v: v}
		t.strong(v.l.T("invoice.total"), v.money(contractTotal(c.fees)))
		return append(out, t.block())
	}
	return append(out, v.full(false, v.totalKey()))
}

// receiptFee is product_catalog/_fee.
func (v *invoiceView) receiptFee(r *feeRows, f *Fee) {
	fee := &f.Fee
	var sub []string
	if ratePercentage(f) {
		sub = append(sub, v.l.T("invoice.total_events", i18n.A("count", strconv.FormatInt(fee.EventsCount, 10))))
	}
	switch {
	case f.TrueUpParent != nil:
		parent := *f
		parent.Fee = *f.TrueUpParent
		var details []string
		if m := f.TrueUpMinAmount; m != nil {
			details = append(details, v.l.T("invoice.true_up_details", i18n.A("min_amount", v.l.Money(*m, currencyOr(fee.Currency, v.cur)))))
		}
		amount := v.feeAmount(fee)
		r.add(rowFee, bold(v.l.T("invoice.true_up_metric", i18n.A("metric", v.invoiceName(&parent))), details...),
			txt("1"), txt(amount), feeTaxes(fee), txt(amount))
	case receiptDetailed(f):
		r.nameRow(f, v.feeTitle(f), sub)
		r.modelDetails(f, string(f.RateModel), details(fee))
	default:
		r.add(rowFee, bold(v.feeTitle(f), sub...), txt(units(fee.Units)), txt(v.preciseUnitAmount(fee)),
			feeTaxes(fee), txt(v.feeAmount(fee)))
	}
	if u := fee.PricingUnitUsage; u != nil {
		cur := currencyOr(fee.Currency, v.cur)
		fiat := v.l.MoneyPrecise(i18n.NormalizePrecision(u.ConversionRate), cur)
		r.add(rowSubtotal, txt(v.l.T("invoice.conversion_rate")+": 1 "+u.ShortName+" = "+fiat),
			cell{}, cell{}, cell{}, txt(v.l.Money(fee.Amount, cur)))
	}
}
