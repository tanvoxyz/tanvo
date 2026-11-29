package documents

import (
	"slices"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/documents/internal/i18n"
)

// productCatalog reports whether the credited invoice is a product catalog
// invoice: a contract invoice, or one holding a product fee.
func (d *CreditNote) productCatalog() bool {
	if d.Invoice.Type == invoice.TypeContract {
		return true
	}
	return slices.ContainsFunc(d.Fees, func(f Fee) bool { return f.Fee.Type == core.FeeTypeProduct })
}

// contractRows is CreditNoteDetailsHelper#metered_rows over the credited
// product fees (ContractRows): a row per fee of each contract rate card,
// suffixed with its filter when every fee of the card is filtered, then
// the credited true-ups of those fees. A true-up whose parent is not
// credited stands alone under its own name.
//
// source: app/views/helpers/credit_note_details_helper.rb:94-133
func (w *writer) contractRows(items []creditItem) []row {
	credited := map[core.FeeID]bool{}
	for _, it := range items {
		credited[it.fee.Fee.ID] = true
	}
	var parents []creditItem
	for _, it := range items {
		if p := it.fee.Fee.TrueUpParentFeeID; p.IsZero() || !credited[p] {
			parents = append(parents, it)
		}
	}
	// CreditNoteDetailsHelper.credit_note_metered_group_key: a standalone
	// true-up is its own group; other fees group by contract rate card.
	key := func(it creditItem) string {
		f := &it.fee.Fee
		if !f.TrueUpParentFeeID.IsZero() || f.SubscriptionRateCardID.IsZero() {
			return "fee:" + f.ID.String()
		}
		return "card:" + f.SubscriptionRateCardID.String()
	}
	var groups [][]creditItem
	index := map[string]int{}
	for _, it := range parents {
		k := key(it)
		i, ok := index[k]
		if !ok {
			i = len(groups)
			index[k] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], it)
	}
	var rows []row
	add := func(label string, it creditItem) {
		rows = append(rows, row{Style: rowFee, Cells: []cell{bold(label), feeTaxes(&it.fee.Fee), txt(w.money(it.item.Amount))}})
	}
	shown := map[core.FeeID]bool{}
	for _, g := range groups {
		filtered := !slices.ContainsFunc(g, func(it creditItem) bool { return it.fee.Fee.ProductFilterID.IsZero() })
		for _, it := range g {
			label := w.invoiceName(it.fee)
			if filtered {
				if name := filterDisplay(it.fee, " • "); name != "" {
					label += " • " + name
				}
			}
			add(label, it)
		}
		for _, parent := range g {
			for _, child := range items {
				if child.fee.Fee.TrueUpParentFeeID != parent.fee.Fee.ID || shown[child.fee.Fee.ID] {
					continue
				}
				shown[child.fee.Fee.ID] = true
				add(w.l.T("invoice.true_up_metric", i18n.A("metric", w.invoiceName(child.fee))), child)
			}
		}
	}
	return rows
}

// creditEntries are the credited product fees in the product catalog
// hierarchy, each for its credited amount.
func creditEntries(items []creditItem) []*catalogEntry {
	var fees []*Fee
	amounts := map[core.FeeID]int64{}
	for _, it := range items {
		fees = append(fees, it.fee)
		amounts[it.fee.Fee.ID] = it.item.Amount
	}
	es := catalogEntries(fees)
	for _, e := range es {
		e.amt = amounts[e.fee.Fee.ID]
	}
	return es
}

// catalogCreditNote is the body of credit_notes/product_catalog/credit_note:
// the summary (a line per category and standalone product when only
// product fees are credited, else the rows of CreditNoteDetailsHelper) and
// the totals; and the details pages of the credited product fees, per
// contract, that follow the footer.
//
// source: app/views/templates/credit_notes/product_catalog/credit_note.slim:71-188
func (w *writer) catalogCreditNote(d *CreditNote) (body, pages []block) {
	cn := &d.CreditNote
	forCredit := d.Invoice.Type == invoice.TypeCredit
	rows := []row{{Style: rowHead, Cells: []cell{txt(w.l.T("invoice.description")), txt(w.l.T("invoice.amount"))}}}
	var products []creditItem
	if forCredit {
		rows = append(rows, row{Style: rowFee, Cells: []cell{
			txt(w.l.T("credit_note.prepaid_credits_for_wallet", i18n.A("wallet_name", d.WalletName))), txt(w.money(cn.RefundAmount)),
		}})
	} else {
		items, _ := w.creditNoteItems(d)
		others := false
		for _, it := range items {
			if it.fee.Fee.Type == core.FeeTypeProduct {
				products = append(products, it)
			} else {
				others = true
			}
		}
		if len(products) > 0 && !others {
			for _, s := range w.catalogSummary(creditEntries(products)) {
				rows = append(rows, row{Style: rowFee, Cells: []cell{txt(s.name), txt(w.money(s.amount))}})
			}
		} else {
			for _, r := range w.creditNoteRows(d) {
				rows = append(rows, row{Style: rowFee, Cells: []cell{txt(strings.Join(r.Cells[0].Text, " ")), r.Cells[2]}})
			}
		}
	}
	body = []block{tableBlock(twoColumns(), rows, false), w.creditNoteTotals(d)}
	if len(products) == 0 {
		return body, nil
	}
	amounts := map[core.FeeID]int64{}
	for _, it := range products {
		amounts[it.fee.Fee.ID] = it.item.Amount
	}
	for _, c := range w.catalogContracts(creditEntries(products)) {
		pages = append(pages,
			block{Kind: blockHeading, Text: w.l.T("invoice.details_title"), Break: true},
			block{Kind: blockText, Style: "body3", Lines: []string{w.creditContractTitle(d, c.contract)}})
		for _, s := range c.sections {
			rows := []row{{Style: rowHead, Cells: []cell{txt(w.l.T("invoice.description")), txt(w.l.T("invoice.amount"))}}}
			rows = append(rows, w.creditDetailRows(s, amounts)...)
			pages = append(pages, block{Kind: blockTable, Style: "catalog", Columns: twoColumns(), Rows: rows, Gap: true})
		}
	}
	return body, pages
}

// creditContractTitle is CreditNoteProductCatalogHelper#contract_title: the
// contract's name, the credit note's name and number, and the purchase
// order number of the invoice, else of the contract.
//
// source: app/views/helpers/credit_note_product_catalog_helper.rb:166-170
func (w *writer) creditContractTitle(d *CreditNote, c *Subscription) string {
	po := present(d.Invoice.PurchaseOrderNumber)
	if po == "" && c != nil {
		po = present(c.Subscription.PurchaseOrderNumber)
	}
	return strings.Join(nonEmpty([]string{contractName(c), w.l.T("credit_note.document_name") + " " + d.CreditNote.Number, po}), " - ")
}

// creditDetailRows is CreditNoteProductCatalogHelper.detail_rows: the
// category, then each product with its credited fees, then each of its
// filters with theirs, each fee for its credited amount under its period
// (else its name).
//
// source: app/views/helpers/credit_note_product_catalog_helper.rb:24-43,147-158
func (w *writer) creditDetailRows(s catalogSection, amounts map[core.FeeID]int64) []row {
	group := func(indent int, label string, amount int64) row {
		return row{Style: rowGroup, Indent: indent, Cells: []cell{bold(label), bold(unbreakable(w.money(amount)))}}
	}
	items := func(fees []*Fee, indent int) []row {
		var out []row
		for _, f := range fees {
			label := w.periodLabel(f)
			if label == "" {
				label = w.invoiceName(f)
			}
			out = append(out, row{Style: rowSegment, Indent: indent, Cells: []cell{txt(label), txt(unbreakable(w.money(amounts[f.Fee.ID])))}})
		}
		return out
	}
	depth := 0
	var rows []row
	if s.name != "" {
		depth = 1
		rows = append(rows, group(0, s.name, s.amount))
	}
	for _, p := range s.products {
		rows = append(rows, group(depth, p.name, p.amount))
		rows = append(rows, items(p.fees, depth+1)...)
		for _, f := range p.filters {
			rows = append(rows, row{Style: rowFilter, Indent: depth + 1, Cells: []cell{bold(f.name), {}}})
			rows = append(rows, items(f.fees, depth+2)...)
		}
	}
	return rows
}
