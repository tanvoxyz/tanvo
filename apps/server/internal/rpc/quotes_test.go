package rpc_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/billing/quotes"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
)

type restQuoteVersion struct {
	ID           string         `json:"id"`
	QuoteID      string         `json:"quote_id"`
	Version      int            `json:"version"`
	Status       string         `json:"status"`
	VoidReason   string         `json:"void_reason"`
	Currency     string         `json:"currency"`
	BillingItems map[string]any `json:"billing_items"`
}

type restQuote struct {
	ID             string           `json:"id"`
	Number         string           `json:"number"`
	CustomerID     string           `json:"customer_id"`
	OrderType      string           `json:"order_type"`
	CurrentVersion restQuoteVersion `json:"current_version"`
}

type restOrderForm struct {
	ID             string `json:"id"`
	QuoteID        string `json:"quote_id"`
	QuoteVersionID string `json:"quote_version_id"`
	Status         string `json:"status"`
	VoidReason     string `json:"void_reason"`
	ExpiresAt      string `json:"expires_at"`
}

type restOrder struct {
	ID              string `json:"id"`
	OrderFormID     string `json:"order_form_id"`
	Status          string `json:"status"`
	OrderType       string `json:"order_type"`
	ExecutionMode   string `json:"execution_mode"`
	ExecuteAt       string `json:"execute_at"`
	ExecutionRecord struct {
		InvoiceID string   `json:"invoice_id"`
		Errors    []string `json:"errors"`
	} `json:"execution_record"`
}

// quoteFixture is a customer with an approved one-off quote of a 100.00
// add-on and its generated order form.
type quoteFixture struct {
	s     *rpctest.Server
	cust  *customer.Customer
	quote restQuote
	form  restOrderForm
}

func (f *quoteFixture) do(t *testing.T, method, path string, body any, want int) []byte {
	t.Helper()
	status, out := f.s.REST(t, f.s.APIKey, method, path, body)
	if status != want {
		t.Fatalf("%s %s: got status = %d (%s), want = %d", method, path, status, out, want)
	}
	return out
}

// createQuote creates a draft one-off quote of a new add-on.
func (f *quoteFixture) createQuote(t *testing.T) restQuote {
	t.Helper()
	a := f.s.Fixtures.AddOn(10_000)
	body := fmt.Sprintf(`{"customer_id":%q,"order_type":"ORDER_TYPE_ONE_OFF","current_version":{"billing_items":{"addOns":[`+
		`{"id":%q,"localId":"3d08b2df-4e4c-4d58-b415-a525c1663735","type":"add_on","payload":{"code":%q,"units":1,"unitAmountCents":10000,"totalAmountCents":10000}}]}}}`,
		f.cust.ID, a.ID, a.Code)
	return decode[struct {
		Quote restQuote `json:"quote"`
	}](t, f.do(t, http.MethodPost, "/v1/quotes", body, http.StatusOK)).Quote
}

func newQuoteFixture(t *testing.T, opts ...rpctest.Option) *quoteFixture {
	t.Helper()
	s := rpctest.New(t, opts...)
	f := &quoteFixture{s: s, cust: s.Fixtures.Customer()}
	f.quote = f.createQuote(t)
	out := decode[struct {
		Version   restQuoteVersion `json:"version"`
		OrderForm restOrderForm    `json:"order_form"`
	}](t, f.do(t, http.MethodPost, f.versionPath()+":approve", `{}`, http.StatusOK))
	if out.Version.Status != "QUOTE_VERSION_STATUS_APPROVED" {
		t.Fatalf("got version status = %s, want approved", out.Version.Status)
	}
	f.form = out.OrderForm
	return f
}

func (f *quoteFixture) versionPath() string {
	return "/v1/quotes/" + f.quote.ID + "/versions/" + f.quote.CurrentVersion.ID
}

func (f *quoteFixture) sign(t *testing.T, body string) restOrder {
	t.Helper()
	return decode[struct {
		Order restOrder `json:"order"`
	}](t, f.do(t, http.MethodPost, "/v1/order_forms/"+f.form.ID+":sign", body, http.StatusOK)).Order
}

func TestQuotesREST(t *testing.T) {
	t.Parallel()
	f := newQuoteFixture(t)
	t.Log("source: spec/requests/api/v1/quotes_controller_spec.rb:211")
	got := decode[struct {
		Quote restQuote `json:"quote"`
	}](t, f.do(t, http.MethodGet, "/v1/quotes/"+f.quote.ID, nil, http.StatusOK)).Quote
	if got.Number != f.quote.Number || got.CustomerID != f.cust.ID.String() || got.OrderType != "ORDER_TYPE_ONE_OFF" ||
		got.CurrentVersion.ID != f.quote.CurrentVersion.ID || got.CurrentVersion.Currency != "USD" || got.CurrentVersion.BillingItems["addOns"] == nil {
		t.Errorf("got quote = %+v, want the one-off quote with its current version", got)
	}
	t.Log("source: spec/requests/api/v1/quotes_controller_spec.rb:232")
	f.do(t, http.MethodGet, "/v1/quotes/"+core.NewID[core.QuoteID](core.UUIDv7Generator{}).String(), nil, http.StatusNotFound)

	other := f.createQuote(t)
	tests := []struct {
		name, source, filter, search string
		want                         []string
	}{
		{"all", "spec/requests/api/v1/quotes_controller_spec.rb:18", "", "", []string{other.ID, f.quote.ID}},
		{"by status", "spec/requests/api/v1/quotes_controller_spec.rb:90", "status = QUOTE_VERSION_STATUS_DRAFT", "", []string{other.ID}},
		{"by number", "spec/requests/api/v1/quotes_controller_spec.rb:118", fmt.Sprintf("number = %q", f.quote.Number), "", []string{f.quote.ID}},
		{"by external customer", "spec/requests/api/v1/quotes_controller_spec.rb:132", fmt.Sprintf("external_customer_id = %q", f.cust.ExternalID), "", []string{other.ID, f.quote.ID}},
		{"by unknown external customer", "spec/requests/api/v1/quotes_controller_spec.rb:144", `external_customer_id = "unknown"`, "", nil},
		{"by order type", "spec/requests/api/v1/quotes_controller_spec.rb:104", "order_type = ORDER_TYPE_SUBSCRIPTION_CREATION", "", nil},
		{"search by number", "Tanvo addition", "", strings.ToLower(f.quote.Number), []string{f.quote.ID}},
		{"search by customer", "Tanvo addition", "", f.cust.ExternalID, []string{other.ID, f.quote.ID}},
		{"search without match", "Tanvo addition", "", "nobody", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", tt.source)
			path := "/v1/quotes?" + url.Values{"filter": {tt.filter}, "search": {tt.search}}.Encode()
			list := decode[struct {
				Quotes []restQuote `json:"quotes"`
			}](t, f.do(t, http.MethodGet, path, nil, http.StatusOK)).Quotes
			ids := make([]string, len(list))
			for i, q := range list {
				ids[i] = q.ID
			}
			slices.Sort(ids)
			want := slices.Sorted(slices.Values(tt.want))
			if !slices.Equal(ids, want) {
				t.Errorf("got quotes = %v, want = %v", ids, want)
			}
		})
	}

	t.Log("source: spec/requests/api/v1/quotes/versions_controller_spec.rb:20")
	versions := decode[struct {
		Versions []restQuoteVersion `json:"versions"`
	}](t, f.do(t, http.MethodGet, "/v1/quotes/"+f.quote.ID+"/versions", nil, http.StatusOK)).Versions
	if len(versions) != 1 || versions[0].ID != f.quote.CurrentVersion.ID {
		t.Errorf("got versions = %+v, want the approved version", versions)
	}
	t.Log("source: spec/requests/api/v1/quotes/versions_controller_spec.rb:62")
	f.do(t, http.MethodGet, "/v1/quotes/"+core.NewID[core.QuoteID](core.UUIDv7Generator{}).String()+"/versions", nil, http.StatusNotFound)
}

func TestQuoteVersionsREST(t *testing.T) {
	t.Parallel()
	f := newQuoteFixture(t)
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:20")
	v := decode[struct {
		Version restQuoteVersion `json:"version"`
	}](t, f.do(t, http.MethodGet, f.versionPath(), nil, http.StatusOK)).Version
	if v.Status != "QUOTE_VERSION_STATUS_APPROVED" || v.Version != 1 || v.QuoteID != f.quote.ID {
		t.Errorf("got version = %+v, want approved version 1 of the quote", v)
	}
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:35")
	f.do(t, http.MethodGet, "/v1/quotes/"+f.quote.ID+"/versions/"+core.NewID[core.QuoteVersionID](core.UUIDv7Generator{}).String(), nil, http.StatusNotFound)
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:135")
	f.do(t, http.MethodPost, f.versionPath()+":approve", `{}`, http.StatusBadRequest)
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:192")
	f.do(t, http.MethodPost, f.versionPath()+":void", `{}`, http.StatusBadRequest)
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:270")
	f.do(t, http.MethodPost, f.versionPath()+":clone", `{}`, http.StatusBadRequest)

	q := f.createQuote(t)
	path := "/v1/quotes/" + q.ID + "/versions/" + q.CurrentVersion.ID
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:124")
	past := f.s.Clock.Now().Add(-time.Hour).Format(time.RFC3339)
	f.do(t, http.MethodPost, path+":approve", fmt.Sprintf(`{"expires_at":%q}`, past), http.StatusBadRequest)
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:238")
	clone := decode[struct {
		Version restQuoteVersion `json:"version"`
	}](t, f.do(t, http.MethodPost, path+":clone", `{}`, http.StatusOK)).Version
	if clone.Version != 2 || clone.Status != "QUOTE_VERSION_STATUS_DRAFT" {
		t.Errorf("got clone = %+v, want draft version 2", clone)
	}
	t.Log("source: spec/requests/api/v1/quote_versions_controller_spec.rb:181")
	voided := decode[struct {
		Version restQuoteVersion `json:"version"`
	}](t, f.do(t, http.MethodPost, "/v1/quotes/"+q.ID+"/versions/"+clone.ID+":void", `{}`, http.StatusOK)).Version
	if voided.Status != "QUOTE_VERSION_STATUS_VOIDED" || voided.VoidReason != "QUOTE_VERSION_VOID_REASON_MANUAL" {
		t.Errorf("got version = %+v, want voided manually", voided)
	}
}

func TestOrderFormsREST(t *testing.T) {
	t.Parallel()
	t.Run("get and list", func(t *testing.T) {
		t.Parallel()
		f := newQuoteFixture(t)
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:59")
		got := decode[struct {
			OrderForm restOrderForm `json:"order_form"`
		}](t, f.do(t, http.MethodGet, "/v1/order_forms/"+f.form.ID, nil, http.StatusOK)).OrderForm
		if got.Status != "ORDER_FORM_STATUS_GENERATED" || got.QuoteID != f.quote.ID || got.QuoteVersionID != f.quote.CurrentVersion.ID {
			t.Errorf("got order form = %+v, want the generated form of the quote", got)
		}
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:71")
		f.do(t, http.MethodGet, "/v1/order_forms/"+core.NewID[core.OrderFormID](core.UUIDv7Generator{}).String(), nil, http.StatusNotFound)
		for _, tt := range []struct {
			source, filter string
			want           int
		}{
			{"spec/requests/api/v1/order_forms_controller_spec.rb:21", "", 1},
			{"spec/requests/api/v1/order_forms_controller_spec.rb:31", "status = ORDER_FORM_STATUS_GENERATED", 1},
			{"spec/requests/api/v1/order_forms_controller_spec.rb:31", "status = ORDER_FORM_STATUS_SIGNED", 0},
		} {
			t.Logf("source: %s", tt.source)
			list := decode[struct {
				OrderForms []restOrderForm `json:"order_forms"`
			}](t, f.do(t, http.MethodGet, "/v1/order_forms?filter="+url.QueryEscape(tt.filter), nil, http.StatusOK)).OrderForms
			if len(list) != tt.want {
				t.Errorf("filter %q: got %d order forms, want = %d", tt.filter, len(list), tt.want)
			}
		}
	})
	t.Run("sign", func(t *testing.T) {
		t.Parallel()
		f := newQuoteFixture(t)
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:203")
		at := f.s.Clock.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		o := f.sign(t, fmt.Sprintf(`{"execution_mode":"EXECUTION_MODE_ORDER_ONLY","execute_at":%q}`, at))
		if o.Status != "ORDER_STATUS_CREATED" || o.OrderFormID != f.form.ID || o.ExecutionMode != "EXECUTION_MODE_ORDER_ONLY" || o.ExecuteAt != at {
			t.Errorf("got order = %+v, want a created order_only order at %s", o, at)
		}
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:114")
		f.do(t, http.MethodPost, "/v1/order_forms/"+f.form.ID+":sign", `{}`, http.StatusBadRequest)
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:131")
		f.do(t, http.MethodPost, "/v1/order_forms/"+core.NewID[core.OrderFormID](core.UUIDv7Generator{}).String()+":sign", `{}`, http.StatusNotFound)
	})
	tests := []struct {
		name, source, body string
	}{
		{"malformed signed document", "spec/requests/api/v1/order_forms_controller_spec.rb:186", `{"signed_document":"not a data uri"}`},
		{"execute_at without execution mode", "spec/requests/api/v1/order_forms_controller_spec.rb:237", `{"execute_at":"2099-01-01T00:00:00Z"}`},
		{"execute_at in the past", "spec/requests/api/v1/order_forms_controller_spec.rb:271", `{"execution_mode":"EXECUTION_MODE_EXECUTE","execute_at":"2000-01-01T00:00:00Z"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: %s", tt.source)
			f := newQuoteFixture(t)
			f.do(t, http.MethodPost, "/v1/order_forms/"+f.form.ID+":sign", tt.body, http.StatusBadRequest)
		})
	}
	t.Run("void", func(t *testing.T) {
		t.Parallel()
		f := newQuoteFixture(t)
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:287")
		got := decode[struct {
			OrderForm restOrderForm `json:"order_form"`
		}](t, f.do(t, http.MethodPost, "/v1/order_forms/"+f.form.ID+":void", `{}`, http.StatusOK)).OrderForm
		if got.Status != "ORDER_FORM_STATUS_VOIDED" || got.VoidReason != "ORDER_FORM_VOID_REASON_MANUAL" {
			t.Errorf("got order form = %+v, want voided manually", got)
		}
		t.Log("source: spec/requests/api/v1/order_forms_controller_spec.rb:307")
		f.do(t, http.MethodPost, "/v1/order_forms/"+f.form.ID+":void", `{}`, http.StatusBadRequest)
	})
}

func TestOrdersREST(t *testing.T) {
	t.Parallel()
	t.Run("get, list and execute", func(t *testing.T) {
		t.Parallel()
		f := newQuoteFixture(t)
		o := f.sign(t, `{}`)
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:73")
		got := decode[struct {
			Order restOrder `json:"order"`
		}](t, f.do(t, http.MethodGet, "/v1/orders/"+o.ID, nil, http.StatusOK)).Order
		if got.Status != "ORDER_STATUS_CREATED" || got.OrderType != "ORDER_TYPE_ONE_OFF" {
			t.Errorf("got order = %+v, want a created one-off order", got)
		}
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:86")
		f.do(t, http.MethodGet, "/v1/orders/"+core.NewID[core.OrderID](core.UUIDv7Generator{}).String(), nil, http.StatusNotFound)
		for _, tt := range []struct {
			source, filter string
			want           int
		}{
			{"spec/requests/api/v1/orders_controller_spec.rb:23", "", 1},
			{"spec/requests/api/v1/orders_controller_spec.rb:34", "status = ORDER_STATUS_EXECUTED", 0},
			{"spec/requests/api/v1/orders_controller_spec.rb:45", "order_type = ORDER_TYPE_ONE_OFF", 1},
		} {
			t.Logf("source: %s", tt.source)
			list := decode[struct {
				Orders []restOrder `json:"orders"`
			}](t, f.do(t, http.MethodGet, "/v1/orders?filter="+url.QueryEscape(tt.filter), nil, http.StatusOK)).Orders
			if len(list) != tt.want {
				t.Errorf("filter %q: got %d orders, want = %d", tt.filter, len(list), tt.want)
			}
		}
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:173")
		f.do(t, http.MethodPost, "/v1/orders/"+o.ID+":execute", `{}`, http.StatusBadRequest)
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:135")
		ex := decode[struct {
			Order restOrder `json:"order"`
		}](t, f.do(t, http.MethodPost, "/v1/orders/"+o.ID+":execute", `{"execution_mode":"EXECUTION_MODE_EXECUTE"}`, http.StatusOK)).Order
		if ex.Status != "ORDER_STATUS_EXECUTED" || ex.ExecutionMode != "EXECUTION_MODE_EXECUTE" || ex.ExecutionRecord.InvoiceID == "" {
			t.Errorf("got order = %+v, want executed with an invoice", ex)
		}
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:147")
		again := decode[struct {
			Order restOrder `json:"order"`
		}](t, f.do(t, http.MethodPost, "/v1/orders/"+o.ID+":execute", `{}`, http.StatusOK)).Order
		if again.ExecutionRecord.InvoiceID != ex.ExecutionRecord.InvoiceID {
			t.Errorf("got invoice = %s, want = %s", again.ExecutionRecord.InvoiceID, ex.ExecutionRecord.InvoiceID)
		}
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:208")
		f.do(t, http.MethodPost, "/v1/orders/"+o.ID+":execute", `{"execution_mode":"EXECUTION_MODE_ORDER_ONLY"}`, http.StatusBadRequest)
		t.Log("source: spec/requests/api/v1/orders_controller_spec.rb:250")
		f.do(t, http.MethodPost, "/v1/orders/"+core.NewID[core.OrderID](core.UUIDv7Generator{}).String()+":execute", `{}`, http.StatusNotFound)
	})
	t.Run("update", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/services/orders/update_service_spec.rb:86")
		f := newQuoteFixture(t)
		o := f.sign(t, `{}`)
		at := f.s.Clock.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		got := decode[struct {
			Order restOrder `json:"order"`
		}](t, f.do(t, http.MethodPatch, "/v1/orders/"+o.ID+"?update_mask=executionMode,executeAt",
			fmt.Sprintf(`{"execution_mode":"EXECUTION_MODE_ORDER_ONLY","execute_at":%q}`, at), http.StatusOK)).Order
		if got.ExecutionMode != "EXECUTION_MODE_ORDER_ONLY" || got.ExecuteAt != at {
			t.Errorf("got order = %+v, want order_only at %s", got, at)
		}
	})
}

// TestQuoteMentionVariables checks that a version's mention variables are
// localized in the customer's current document locale, whether frozen at
// approval or computed live on a draft (lago QuoteVersions::Object
// mention_variables).
func TestQuoteMentionVariables(t *testing.T) {
	t.Parallel()
	f := newQuoteFixture(t)
	get := func(t *testing.T, path string) map[string]any {
		t.Helper()
		return decode[struct {
			Version struct {
				MentionVariables map[string]any `json:"mention_variables"`
			} `json:"version"`
		}](t, f.do(t, http.MethodGet, path, nil, http.StatusOK)).Version.MentionVariables
	}
	now := f.s.Clock.Now().UTC()
	frMonths := []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juill.", "août", "sept.", "oct.", "nov.", "déc."}
	draft := f.createQuote(t)
	draftPath := "/v1/quotes/" + draft.ID + "/versions/" + draft.CurrentVersion.ID
	tests := []struct {
		name, path, locale, wantDate string
	}{
		{"approved in English", f.versionPath(), "", now.Format("Jan 02, 2006")},
		{"draft computed live", draftPath, "", now.Format("Jan 02, 2006")},
		{"re-rendered in the current locale", f.versionPath(), "fr", fmt.Sprintf("%d %s %d", now.Day(), frMonths[now.Month()-1], now.Year())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.locale != "" {
				f.s.Fixtures.UpdateCustomer(f.cust, func(c *customer.Customer) { c.DocumentLocale = &tt.locale })
			}
			m := get(t, tt.path)
			if m["quote_date"] != tt.wantDate || m["commercial_terms_payment_terms"] != "Net 0" ||
				m["quote_number"] == nil || m["customer_name"] == nil || m["commercial_terms_term_duration"] != nil {
				t.Errorf("got = %v, want = quote_date %q and Net 0 payment terms", m, tt.wantDate)
			}
		})
	}
}

// quoteFiles renders fake quote PDFs and records what it was given.
type quoteFiles struct {
	rpc.DocumentFiles

	mu   sync.Mutex
	docs []*quotes.Document
}

func (f *quoteFiles) QuotePDF(_ context.Context, _ core.OrganizationID, d *quotes.Document) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docs = append(f.docs, d)
	return []byte("%PDF-1.7 " + d.Quote.Number), nil
}

func (f *quoteFiles) last() *quotes.Document {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.docs[len(f.docs)-1]
}

// Tanvo addition: lago-api renders no quote or order form PDF.
func TestQuoteDownloads(t *testing.T) {
	t.Parallel()
	files := &quoteFiles{}
	f := newQuoteFixture(t, func(o *app.APIOptions) { o.Files = files })
	type download struct {
		PDF      []byte `json:"pdf"`
		FileName string `json:"file_name"`
	}
	tests := []struct {
		name, path   string
		wantName     string
		wantForm     bool
		wantMentions bool
	}{
		{"quote version", f.versionPath() + ":download", f.quote.Number + "-v1.pdf", false, true},
		{"order form", "/v1/order_forms/" + f.form.ID + ":download", "", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decode[download](t, f.do(t, http.MethodPost, tt.path, `{}`, http.StatusOK))
			if string(got.PDF) != "%PDF-1.7 "+f.quote.Number {
				t.Errorf("pdf got = %q, want = the rendered PDF", got.PDF)
			}
			d := files.last()
			if tt.wantName == "" {
				tt.wantName = d.OrderForm.Number + ".pdf"
			}
			if got.FileName != tt.wantName {
				t.Errorf("file name got = %q, want = %q", got.FileName, tt.wantName)
			}
			if (d.OrderForm != nil) != tt.wantForm || d.Version.ID.String() != f.quote.CurrentVersion.ID {
				t.Errorf("document got = form %v version %s, want = form %v version %s", d.OrderForm != nil, d.Version.ID, tt.wantForm, f.quote.CurrentVersion.ID)
			}
			if len(d.MentionVariables) == 0 || !strings.Contains(string(d.MentionVariables), f.quote.Number) {
				t.Errorf("mention variables got = %s, want = the frozen variables", d.MentionVariables)
			}
		})
	}
	t.Run("draft version", func(t *testing.T) {
		draft := f.createQuote(t)
		f.do(t, http.MethodPost, "/v1/quotes/"+draft.ID+"/versions/"+draft.CurrentVersion.ID+":download", `{}`, http.StatusOK)
		if d := files.last(); !strings.Contains(string(d.MentionVariables), draft.Number) {
			t.Errorf("mention variables got = %s, want = computed for the draft", d.MentionVariables)
		}
	})
	t.Run("not found", func(t *testing.T) {
		other := core.NewID[core.QuoteVersionID](core.UUIDv7Generator{}).String()
		f.do(t, http.MethodPost, "/v1/quotes/"+f.quote.ID+"/versions/"+other+":download", `{}`, http.StatusNotFound)
		form := core.NewID[core.OrderFormID](core.UUIDv7Generator{}).String()
		f.do(t, http.MethodPost, "/v1/order_forms/"+form+":download", `{}`, http.StatusNotFound)
	})
	t.Run("no renderer", func(t *testing.T) {
		g := newQuoteFixture(t)
		out := g.do(t, http.MethodPost, g.versionPath()+":download", `{}`, http.StatusBadRequest)
		if !strings.Contains(string(out), "pdf_unavailable") {
			t.Errorf("got = %s, want = pdf_unavailable", out)
		}
	})
}
