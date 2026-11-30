package documents

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/quote"
	"github.com/tanvoxyz/tanvo/libs/documents/internal/i18n"
)

// Quote and order form PDFs are a Tanvo addition: lago-api renders
// neither. The text follows the console's preview (apps/web
// quotes/-content.tsx).

func testQuote(t *testing.T, orderForm bool) *Quote {
	t.Helper()
	inv := prepaidCreditsInvoice(300, 200)(t, &ids{})
	content := "# Proposal for {{customer_name}}\n\n" +
		"Dear **{{customer_name}}**, here is [our offer](https://example.com).\n" +
		"It starts on {{commercial_terms_start_date}}. ![logo](image:abc)\n\n" +
		"- Support by _email_\n- Uptime `99.9%`\n\n" +
		"---\n\n" +
		"> Payment terms: {{commercial_terms_payment_terms}}\n"
	d := &Quote{
		Party: inv.Party,
		Quote: quote.Quote{Number: "QT-2025-0001", OrderType: quote.OrderTypeSubscriptionCreation, CreatedAt: at("2025-09-01 10:00:00")},
		Version: quote.Version{
			Version: 2, Status: quote.VersionStatusApproved, Currency: usd(), CreatedAt: at("2025-09-02 10:00:00"),
			Content: &content,
			BillingItems: json.RawMessage(`{
				"plans": [{"id": "p1", "type": "plan",
					"payload": {"code": "premium", "subscriptionName": "Main", "startDate": "2025-10-01"},
					"overrides": {"amountCents": 90000, "amountCurrency": "USD", "trialPeriod": 14,
						"minimumCommitment": {"amountCents": 50000},
						"charges": [{"billableMetricCode": "calls", "invoiceDisplayName": "API calls"}],
						"fixedCharges": [{"addOnCode": "seats"}]}}],
				"coupons": [
					{"id": "c1", "localId": "l1", "type": "coupon", "payload": {"code": "welcome", "name": "Welcome", "type": "percentage", "percentageRate": 10, "frequency": "recurring", "frequencyDuration": 3}},
					{"id": "c2", "localId": "l2", "type": "coupon", "payload": {"code": "flat", "type": "fixed_amount", "amountCents": 2500, "currency": "USD", "frequency": "once"}}],
				"walletCredits": [{"localId": "w1", "type": "wallet_credit",
					"payload": {"name": "Prepaid", "paidCredits": "100", "grantedCredits": "20", "rateAmount": "1.5", "expirationAt": "2026-09-30T23:59:59Z",
						"recurringTransactionRules": [{"trigger": "interval", "interval": "monthly"}]}}]
			}`),
		},
		MentionVariables: json.RawMessage(`{"customer_name": "John Doe", "commercial_terms_start_date": "2025-10-01", "commercial_terms_payment_terms": 30}`),
		PlanNames:        map[string]string{"premium": "Premium"},
	}
	if orderForm {
		d.OrderForm = &quote.OrderForm{Number: "OF-2025-0001", CreatedAt: at("2025-09-03 10:00:00"), ExpiresAt: new(at("2025-10-03 10:00:00"))}
	}
	return d
}

func TestMarkdownBlocks(t *testing.T) {
	vars := map[string]any{"customer_name": "Jane", "billing_entity_address": "1 Main St\nParis", "organization_logo": "https://x/logo.png"}
	tests := []struct {
		name, text string
		want       []block
	}{
		{"heading and paragraph", "## Hello {{customer_name}}\nline one\nline two", []block{
			{Kind: blockHeading, Text: "Hello Jane"},
			{Kind: blockText, Style: "body", Lines: []string{"line one", "line two"}},
		}},
		{"inline markup", "**bold** *it* _it_ `code` [link](https://a.b) ![img](image:1){{organization_logo}}", []block{
			{Kind: blockText, Style: "body", Lines: []string{"bold it it code link "}},
		}},
		{"multi-line and unknown mentions", "{{billing_entity_address}} {{quote_number}}.", []block{
			{Kind: blockText, Style: "body", Lines: []string{"1 Main St, Paris ."}},
		}},
		{"lists", "- a\n* b\n\n1. x\n2. y", []block{
			{Kind: blockText, Style: "body", Lines: []string{"• a", "• b"}},
			{Kind: blockText, Style: "body", Lines: []string{"1. x", "2. y"}},
		}},
		{"rule and quote", "a\n\n---\n> q1\n> q2", []block{
			{Kind: blockText, Style: "body", Lines: []string{"a"}},
			{Kind: blockText, Style: "body3", Lines: []string{"q1 q2"}, Gap: true},
		}},
		{"image only", "![x](image:1)", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := markdownBlocks(tt.text, vars); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("markdownBlocks(%q) got = %+v, want = %+v", tt.text, got, tt.want)
			}
		})
	}
}

func TestQuoteItems(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	d := testQuote(t, false)
	w := newWriter(cat, &d.Party, "en", usd())
	rows, err := w.quoteItems(d)
	if err != nil {
		t.Fatalf("quoteItems() error got = %v, want = nil", err)
	}
	want := []row{
		{Style: rowFee, Cells: []cell{bold("Premium", "Main", "Starts Oct 01, 2025", "Trial period: 14 days", "Minimum commitment: $500.00", "Negotiated prices: API calls, seats"), txt("$900.00")}},
		{Style: rowFee, Cells: []cell{bold("Coupon - Welcome", "10% off", "Applied for 3 billing periods"), txt()}},
		{Style: rowFee, Cells: []cell{bold("Coupon - flat", "$25.00 off", "Applied once"), txt()}},
		{Style: rowFee, Cells: []cell{bold("Prepaid", "Paid credits: 100", "Free credits: 20", "1 credit = $1.50", "Expires Sep 30, 2026", "Recurring top-up rules: 1"), txt("$150.00")}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("quoteItems() got = %+v, want = %+v", rows, want)
	}

	d.Version.BillingItems = json.RawMessage(`{"addOns": [{"id": "a1", "localId": "l", "type": "add_on",
		"payload": {"code": "setup", "name": "Setup", "units": 2, "unitAmountCents": 5000, "totalAmountCents": 10000, "description": "Onboarding"},
		"overrides": {"units": 3, "totalAmountCents": 15000, "fromDatetime": "2025-10-01T00:00:00Z", "toDatetime": "2025-10-31T23:59:59Z"}}]}`)
	rows, err = w.quoteItems(d)
	if err != nil {
		t.Fatalf("quoteItems(add-ons) error got = %v, want = nil", err)
	}
	want = []row{{Style: rowFee, Cells: []cell{bold("Setup", "Onboarding", "3 × $50.00", "From Oct 01, 2025 to Oct 31, 2025"), txt("$150.00")}}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("quoteItems(add-ons) got = %+v, want = %+v", rows, want)
	}

	d.Version.BillingItems = json.RawMessage(`[1]`)
	if _, err := w.quoteItems(d); err == nil {
		t.Errorf("quoteItems(array) error got = nil, want = an error")
	}
}
