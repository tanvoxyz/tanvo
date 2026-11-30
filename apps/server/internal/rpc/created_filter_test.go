package rpc_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// createdID returns the id of the one record a create response holds.
func createdID(t *testing.T, body []byte) string {
	t.Helper()
	var out map[string]struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	for _, v := range out {
		return v.ID
	}
	t.Fatalf("create response %s: got = no record, want = one", body)
	return ""
}

// The lists filter on created_at: both bounds are included, a date covers
// its whole UTC day, and a bound that is not a date is invalid.
//
// source: spec/support/shared_examples/created_at_filter.rb:11-47
// source: spec/requests/api/v2/product_categories_controller_spec.rb,
// products_controller_spec.rb, products/filters_controller_spec.rb,
// taxes_controller_spec.rb, customers_controller_spec.rb,
// billing_entities_controller_spec.rb, contracts_controller_spec.rb
func TestListsFilteredOnCreatedAt(t *testing.T) {
	t.Parallel()
	f := newCatalogFixture(t)
	cust := f.s.Fixtures.Customer()
	// A whole second after the fixtures, so that the day holds only the
	// rows created here but for the fixtures, which the date-only case
	// tolerates.
	bound := f.s.Clock.Now().Truncate(time.Second).Add(time.Hour + time.Microsecond)
	regions := []string{`{"key":"region","value":"us"}`, `{"key":"region","value":"eu"}`, `{"key":"region"}`}
	tests := []struct {
		name, list, collection string
		create                 func(i int) (string, string)
	}{
		{"product categories", "/v1/product_categories", "product_categories", func(i int) (string, string) {
			return "/v1/product_categories", fmt.Sprintf(`{"code":"cat_%d","name":"Category %d"}`, i, i)
		}},
		{"products", "/v1/products", "products", func(i int) (string, string) {
			return "/v1/products", fmt.Sprintf(`{"code":"seat_%d","name":"Seat %d","product_type":"PRODUCT_TYPE_FIXED"}`, i, i)
		}},
		{"product filters", "/v1/products/code%3Aapi/filters", "filters", func(i int) (string, string) {
			return "/v1/products/code%3Aapi/filters", fmt.Sprintf(`{"code":"f_%d","name":"Filter %d","values":[%s]}`, i, i, regions[i])
		}},
		{"taxes", "/v1/taxes", "taxes", func(i int) (string, string) {
			return "/v1/taxes", fmt.Sprintf(`{"code":"tax_%d","name":"Tax %d","rate":"10"}`, i, i)
		}},
		{"customers", "/v1/customers", "customers", func(i int) (string, string) {
			return "/v1/customers", fmt.Sprintf(`{"external_id":"cus_created_%d","name":"Customer %d"}`, i, i)
		}},
		{"billing entities", "/v1/billing_entities", "billing_entities", func(i int) (string, string) {
			return "/v1/billing_entities", fmt.Sprintf(`{"code":"be_%d","name":"Entity %d"}`, i, i)
		}},
		{"contracts", "/v1/contracts", "contracts", func(i int) (string, string) {
			return "/v1/contracts", fmt.Sprintf(`{"external_customer_id":%q,"external_id":"contract_%d","started_at":"2025-01-01T00:00:00Z"}`, cust.ExternalID, i)
		}},
	}
	created := map[string][]string{}
	for k, offset := range []time.Duration{-time.Second, 0, time.Second} {
		f.s.Clock.Set(bound.Add(offset))
		for _, tt := range tests {
			path, body := tt.create(k)
			created[tt.name] = append(created[tt.name], createdID(t, f.do(t, http.MethodPost, path, body, http.StatusOK)))
		}
	}
	list := func(t *testing.T, path, collection, filter string) []string {
		t.Helper()
		var out map[string]json.RawMessage
		if err := json.Unmarshal(f.do(t, http.MethodGet, path+"?page_size=100&filter="+url.QueryEscape(filter), nil, http.StatusOK), &out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		var rows []struct {
			ID string `json:"id"`
		}
		if raw, ok := out[collection]; ok {
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatalf("decode %s %s: %v", path, collection, err)
			}
		}
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		return ids
	}
	at := bound.Format(time.RFC3339Nano)
	day := bound.Format(time.DateOnly)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ids := created[tt.name]
			if got := list(t, tt.list, tt.collection, fmt.Sprintf(`created_at >= %q AND created_at <= %q`, at, at)); !slices.Equal(got, ids[1:2]) {
				t.Errorf("instant bounds: got = %v, want = %v", got, ids[1:2])
			}
			got := list(t, tt.list, tt.collection, "created_at = "+day)
			for _, id := range ids {
				if !slices.Contains(got, id) {
					t.Errorf("date bound: got = %v, want it to hold %s", got, id)
				}
			}
			out := string(f.do(t, http.MethodGet, tt.list+"?filter="+url.QueryEscape("created_at >= 2026-13-01"), nil, http.StatusBadRequest))
			if !strings.Contains(out, "filter") || !strings.Contains(out, "invalid date") {
				t.Errorf("invalid bound: got body = %s, want an invalid date on filter", out)
			}
		})
	}
}
