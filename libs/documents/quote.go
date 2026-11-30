package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/quote"
	"github.com/tanvoxyz/tanvo/libs/documents/internal/i18n"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// Quote is the data of a quote version's PDF, or of its order form's when
// OrderForm is set. lago-api renders neither: its quotes are read in the
// application and its order forms are signed outside it. Tanvo addition.
type Quote struct {
	Party
	// Quote is the quote.
	Quote quote.Quote
	// Version is the rendered version.
	Version quote.Version
	// OrderForm is the version's order form; nil renders the quote.
	OrderForm *quote.OrderForm
	// MentionVariables are the raw values of the content's placeholders:
	// those frozen at approval, or those of the moment for a draft.
	MentionVariables json.RawMessage
	// PlanNames are the names of the quoted plans by code; a missing plan
	// is shown by its code.
	PlanNames map[string]string
}

// QuotePDF renders a quote version, or its order form when d.OrderForm is
// set: the version's text with its mentions replaced, then the quoted
// items, and on an order form the signature fields.
func (r *Renderer) QuotePDF(ctx context.Context, d *Quote, locale string) ([]byte, error) {
	w := newWriter(r.cat, &d.Party, locale, d.Version.Currency)
	vars, err := (&MentionLocalizer{cat: r.cat}).Localize(d.MentionVariables, w.l.Tag())
	if err != nil {
		return nil, err
	}
	var values map[string]any
	if err := json.Unmarshal(vars, &values); err != nil {
		return nil, fmt.Errorf("documents: decode mention variables: %w", err)
	}
	l, err := w.quoteLayout(d, values)
	if err != nil {
		return nil, fmt.Errorf("documents: quote %s: %w", d.Quote.Number, err)
	}
	return r.compile(ctx, l, &d.Party, nil, "")
}

func (w *writer) quoteLayout(d *Quote, vars map[string]any) (*layout, error) {
	v := &d.Version
	title, number := w.l.T("quote.document_name"), d.Quote.Number
	if d.OrderForm != nil {
		title, number = w.l.T("quote.order_form_name"), d.OrderForm.Number
	}
	l := w.newLayout(title, &d.Party, true)
	if f := d.OrderForm; f != nil {
		l.Info = append(l.Info,
			[2]string{w.l.T("quote.order_form_number"), f.Number},
			[2]string{w.l.T("invoice.issue_date"), w.date(w.localDate(f.CreatedAt))})
		if f.ExpiresAt != nil {
			l.Info = append(l.Info, [2]string{w.l.T("quote.expires_at"), w.date(w.localDate(*f.ExpiresAt))})
		}
	}
	l.Info = append(l.Info,
		[2]string{w.l.T("quote.quote_number"), d.Quote.Number},
		[2]string{w.l.T("quote.version"), fmt.Sprint(v.Version)})
	if d.OrderForm == nil {
		l.Info = append(l.Info, [2]string{w.l.T("invoice.issue_date"), w.date(w.localDate(v.CreatedAt))})
	}
	l.Meta = append(l.Meta, metadataRows(&d.Customer)...)
	l.Parties = []party{
		{Title: w.l.T("invoice.bill_from"), Lines: w.billingEntityLines(&d.BillingEntity)},
		{Title: w.l.T("invoice.bill_to"), Lines: w.customerLines(&d.Customer, true, false)},
	}
	if v.Content != nil {
		l.Blocks = append(l.Blocks, markdownBlocks(*v.Content, vars)...)
	}
	items, err := w.quoteItems(d)
	if err != nil {
		return nil, err
	}
	if len(items) > 0 {
		rows := append([]row{{Style: rowHead, Cells: []cell{txt(w.l.T("invoice.item")), txt(w.l.T("invoice.amount"))}}}, items...)
		l.Blocks = append(l.Blocks,
			block{Kind: blockHeading, Text: w.l.T("quote.billing_items"), Gap: true},
			block{Kind: blockTable, Style: "resume", Columns: twoColumns(), Rows: rows})
	}
	if f := d.OrderForm; f != nil {
		l.Blocks = append(l.Blocks, w.signature(f))
	}
	w.footer(l, number, nil)
	return l, nil
}

// signature is the order form's signature fields, or its signing date once
// signed.
func (w *writer) signature(f *quote.OrderForm) block {
	if f.SignedAt != nil {
		return block{Kind: blockText, Style: "body1", Gap: true, Lines: []string{
			w.l.T("quote.signed_on", i18n.A("date", w.date(w.localDate(*f.SignedAt)))),
		}}
	}
	return block{Kind: blockSections, Gap: true, Sections: []section{
		{Title: w.l.T("quote.signature"), Lines: []string{" "}},
		{Title: w.l.T("quote.signatory"), Lines: []string{" "}},
		{Title: w.l.T("quote.signature_date"), Lines: []string{" "}},
	}}
}

// item is a billing item of the version's JSON (camelCase keys, as the
// console writes them): its payload and its negotiated overrides.
type item struct {
	Payload   map[string]any `json:"payload"`
	Overrides map[string]any `json:"overrides"`
}

// field is the item's negotiated value of key, else its payload's (lago
// effective_value).
func (it *item) field(key string) any {
	if v, ok := it.Overrides[key]; ok && v != nil && v != false {
		return v
	}
	return it.Payload[key]
}

func (it *item) text(key string) string {
	s, _ := it.field(key).(string)
	return strings.TrimSpace(s)
}

func (it *item) number(key string) (money.Decimal, bool) {
	switch x := it.field(key).(type) {
	case json.Number:
		d, err := money.Parse(x.String())
		return d, err == nil
	case string:
		d, err := money.Parse(strings.TrimSpace(x))
		return d, err == nil
	}
	return money.Decimal{}, false
}

func (it *item) minor(key string) (int64, bool) {
	d, ok := it.number(key)
	if !ok {
		return 0, false
	}
	return d.Int64()
}

// quoteItems are the rows of the quoted plans, coupons, wallet credits and
// add-ons.
func (w *writer) quoteItems(d *Quote) ([]row, error) {
	raw := bytes.TrimSpace(d.Version.BillingItems)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var items struct {
		Plans         []item `json:"plans"`
		Coupons       []item `json:"coupons"`
		WalletCredits []item `json:"walletCredits"`
		AddOns        []item `json:"addOns"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&items); err != nil {
		return nil, fmt.Errorf("decode billing items: %w", err)
	}
	var rows []row
	for i := range items.Plans {
		rows = append(rows, w.planRow(&items.Plans[i], d.PlanNames))
	}
	for i := range items.Coupons {
		rows = append(rows, w.couponRow(&items.Coupons[i]))
	}
	for i := range items.WalletCredits {
		rows = append(rows, w.walletRow(&items.WalletCredits[i]))
	}
	for i := range items.AddOns {
		rows = append(rows, w.addOnRow(&items.AddOns[i]))
	}
	return rows, nil
}

// currencyOf is the item's currency field, else the version's.
func (w *writer) currencyOf(it *item, key string) money.Currency {
	if c, err := money.LookupCurrency(it.text(key)); err == nil {
		return c
	}
	return w.cur
}

// isoDay is the date of an ISO date or instant, empty when unset.
func (w *writer) isoDay(s string) string {
	if len(s) < 10 {
		return ""
	}
	t, err := time.Parse(time.DateOnly, s[:10])
	if err != nil {
		return ""
	}
	return w.date(core.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()})
}

// period is "From … to …", or the start alone.
func (w *writer) period(from, to string) string {
	from, to = w.isoDay(from), w.isoDay(to)
	switch {
	case from != "" && to != "":
		return w.l.T("invoice.from_to_date", i18n.A("from_date", from), i18n.A("to_date", to))
	case from != "":
		return w.l.T("quote.starts_on", i18n.A("date", from))
	}
	return ""
}

func (w *writer) planRow(it *item, names map[string]string) row {
	code := it.text("code")
	name := it.text("invoiceDisplayName")
	if name == "" {
		name = names[code]
	}
	if name == "" {
		name = code
	}
	cur := w.currencyOf(it, "amountCurrency")
	var sub []string
	if s := it.text("subscriptionName"); s != "" {
		sub = append(sub, s)
	}
	if p := w.period(it.text("startDate"), it.text("endDate")); p != "" {
		sub = append(sub, p)
	}
	if n, ok := it.number("trialPeriod"); ok && n.Sign() > 0 {
		days, _ := n.Round(0, money.Ceiling).Int64()
		sub = append(sub, w.l.T("quote.trial_period", i18n.A("duration", w.l.Count("quote_version.mention_variables.term_duration.days", days))))
	}
	if m, ok := it.Overrides["minimumCommitment"].(map[string]any); ok {
		c := item{Payload: m}
		if n, ok := c.minor("amountCents"); ok {
			sub = append(sub, w.l.T("quote.minimum_commitment", i18n.A("amount", w.l.Money(n, cur))))
		}
	}
	var negotiated []string
	for _, key := range []string{"charges", "fixedCharges"} {
		list, _ := it.Overrides[key].([]any)
		for _, o := range list {
			m, _ := o.(map[string]any)
			c := item{Payload: m}
			if s := c.text("invoiceDisplayName"); s != "" {
				negotiated = append(negotiated, s)
			} else if s := c.text("billableMetricCode"); s != "" {
				negotiated = append(negotiated, s)
			} else if s := c.text("addOnCode"); s != "" {
				negotiated = append(negotiated, s)
			}
		}
	}
	if len(negotiated) > 0 {
		sub = append(sub, w.l.T("quote.negotiated_prices", i18n.A("charges", strings.Join(negotiated, ", "))))
	}
	amount := ""
	if n, ok := (&item{Payload: it.Overrides}).minor("amountCents"); ok {
		amount = w.l.Money(n, cur)
	}
	return row{Style: rowFee, Cells: []cell{bold(name, sub...), txt(amount)}}
}

func (w *writer) couponRow(it *item) row {
	name := it.text("name")
	if name == "" {
		name = it.text("code")
	}
	var sub []string
	if it.text("type") == "percentage" {
		if n, ok := it.number("percentageRate"); ok {
			sub = append(sub, w.l.T("quote.percentage_off", i18n.A("rate", i18n.Percentage(n))))
		}
	} else if n, ok := it.minor("amountCents"); ok {
		cur := w.currencyOf(it, "amountCurrency")
		if it.text("amountCurrency") == "" {
			cur = w.currencyOf(it, "currency")
		}
		sub = append(sub, w.l.T("quote.amount_off", i18n.A("amount", w.l.Money(n, cur))))
	}
	switch it.text("frequency") {
	case "once":
		sub = append(sub, w.l.T("quote.frequency_once"))
	case "recurring":
		if n, ok := it.minor("frequencyDuration"); ok {
			sub = append(sub, w.l.T("quote.frequency_recurring", i18n.A("count", fmt.Sprint(n))))
		}
	case "forever":
		sub = append(sub, w.l.T("quote.frequency_forever"))
	}
	return row{Style: rowFee, Cells: []cell{bold(w.l.T("quote.coupon", i18n.A("name", name)), sub...), txt()}}
}

func (w *writer) walletRow(it *item) row {
	name := it.text("name")
	if name == "" {
		name = w.l.T("invoice.prepaid_credits")
	}
	cur := w.currencyOf(it, "currency")
	var sub []string
	paid, okPaid := it.number("paidCredits")
	rate, okRate := it.number("rateAmount")
	if okPaid && paid.Sign() > 0 {
		sub = append(sub, w.l.T("quote.paid_credits", i18n.A("credits", i18n.RoundDecimalPart(paid))))
	}
	if n, ok := it.number("grantedCredits"); ok && n.Sign() > 0 {
		sub = append(sub, w.l.T("quote.granted_credits", i18n.A("credits", i18n.RoundDecimalPart(n))))
	}
	if okRate {
		sub = append(sub, w.l.T("quote.credit_rate", i18n.A("amount", w.l.MoneyPrecise(rate, cur))))
	}
	if day := w.isoDay(it.text("expirationAt")); day != "" {
		sub = append(sub, w.l.T("quote.expires_on", i18n.A("date", day)))
	}
	if rules, _ := it.Payload["recurringTransactionRules"].([]any); len(rules) > 0 {
		sub = append(sub, w.l.T("quote.recurring_top_ups", i18n.A("count", fmt.Sprint(len(rules)))))
	}
	amount := ""
	if okPaid && okRate {
		amount = w.l.MoneyUnits(paid.Mul(rate), cur)
	}
	return row{Style: rowFee, Cells: []cell{bold(name, sub...), txt(amount)}}
}

func (w *writer) addOnRow(it *item) row {
	name := it.text("invoiceDisplayName")
	if name == "" {
		name = it.text("name")
	}
	if name == "" {
		name = it.text("code")
	}
	var sub []string
	if s := it.text("description"); s != "" {
		sub = append(sub, s)
	}
	units, okUnits := it.number("units")
	unit, okUnit := it.minor("unitAmountCents")
	if okUnits && okUnit {
		sub = append(sub, w.l.T("quote.units_at", i18n.A("units", i18n.RoundDecimalPart(units)), i18n.A("price", w.money(unit))))
	}
	if p := w.period(it.text("fromDatetime"), it.text("toDatetime")); p != "" {
		sub = append(sub, p)
	}
	amount := ""
	if n, ok := it.minor("totalAmountCents"); ok {
		amount = w.money(n)
	}
	return row{Style: rowFee, Cells: []cell{bold(name, sub...), txt(amount)}}
}

// Inline Markdown of a quote's text, as the console's preview reads it
// (apps/web quotes/-content.tsx): images, links, bold, italics, code and
// {{variable}} mentions.
var inlineMarkdown = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)\)|\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*|\*([^*]+)\*|_([^_]+)_|` + "`([^`]+)`" + `|\{\{\s*([a-z_]+)\s*\}\}`)

var (
	mdHeading = regexp.MustCompile(`^(#{1,3})\s+(.*)$`)
	mdRule    = regexp.MustCompile(`^(-{3,}|\*{3,})\s*$`)
	mdBullet  = regexp.MustCompile(`^[-*]\s+`)
	mdOrdered = regexp.MustCompile(`^\d+\.\s+`)
	mdQuote   = regexp.MustCompile(`^>\s?`)
	mdBreak   = regexp.MustCompile(`^(#{1,3}\s|[-*]\s|\d+\.\s|>|-{3,}\s*$)`)
)

// inlineText is s without its inline markup: images are dropped, links
// keep their text, and mentions are replaced by their values (a blank or
// unknown one by nothing, the organization's logo by nothing).
func inlineText(s string, vars map[string]any) string {
	return inlineMarkdown.ReplaceAllStringFunc(s, func(m string) string {
		g := inlineMarkdown.FindStringSubmatch(m)
		switch {
		case g[2] != "":
			return ""
		case g[4] != "":
			return g[3]
		case g[5] != "":
			return inlineText(g[5], vars)
		case g[6] != "" || g[7] != "":
			return inlineText(g[6]+g[7], vars)
		case g[8] != "":
			return g[8]
		case g[9] != "":
			if g[9] == "organization_logo" {
				return ""
			}
			switch v := vars[g[9]].(type) {
			case string:
				return strings.Join(strings.Fields(strings.ReplaceAll(v, "\n", ", ")), " ")
			case float64:
				return fmt.Sprint(v)
			}
			return ""
		}
		return m
	})
}

// markdownBlocks lays out a quote's text: headings, paragraphs, lists and
// quotes, the subset of Markdown the console's editor writes.
func markdownBlocks(text string, vars map[string]any) []block {
	var out []block
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	gap := false
	add := func(b block) {
		b.Gap = gap
		gap = false
		out = append(out, b)
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		switch {
		case strings.TrimSpace(line) == "":
			i++
		case mdHeading.MatchString(line):
			add(block{Kind: blockHeading, Text: inlineText(mdHeading.FindStringSubmatch(line)[2], vars)})
			i++
		case mdRule.MatchString(line):
			gap = true
			i++
		case mdBullet.MatchString(line), mdOrdered.MatchString(line):
			re, ordered := mdBullet, mdOrdered.MatchString(line)
			if ordered {
				re = mdOrdered
			}
			var items []string
			for n := 1; i < len(lines) && re.MatchString(lines[i]); n++ {
				marker := "•"
				if ordered {
					marker = fmt.Sprintf("%d.", n)
				}
				items = append(items, marker+" "+inlineText(re.ReplaceAllString(lines[i], ""), vars))
				i++
			}
			add(block{Kind: blockText, Style: "body", Lines: items})
		case mdQuote.MatchString(line):
			var quoted []string
			for i < len(lines) && mdQuote.MatchString(lines[i]) {
				quoted = append(quoted, mdQuote.ReplaceAllString(lines[i], ""))
				i++
			}
			add(block{Kind: blockText, Style: "body3", Lines: []string{inlineText(strings.Join(quoted, " "), vars)}})
		default:
			para := []string{inlineText(line, vars)}
			i++
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && !mdBreak.MatchString(lines[i]) {
				para = append(para, inlineText(lines[i], vars))
				i++
			}
			if para = nonEmpty(para); len(para) > 0 {
				add(block{Kind: blockText, Style: "body", Lines: para})
			}
		}
	}
	return out
}
