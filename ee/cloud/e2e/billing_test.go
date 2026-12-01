// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package e2e_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
)

// rest sends a JSON request to url with the headers h, and decodes the
// response into out unless it is nil; a status other than 200 fails t.
func rest(t *testing.T, method, url string, h headers, body string, out any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Transport: h}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: status %d: %s", method, url, res.StatusCode, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, url, err, b)
		}
	}
}

// startBilling runs the billing organization's cell, a plain Tanvo
// installation with a worker for the invoices, on the database dsn, and
// prepares the organization as Tanvo Cloud's operators would: the
// billable metrics of the cloud's usage, the plan "cloud" charging for
// events and customers, and an API key for the control plane. It returns
// the cell's URL and the key.
func startBilling(t *testing.T, bin, dsn string) (string, string) {
	t.Helper()
	addr := freeAddr(t)
	startTanvo(t, bin, "billing", addr, map[string]string{"TANVO_DATABASE_URL": dsn, "TANVO_ROLE": "all"})
	base := "http://" + addr
	up, err := accessv1connect.NewAuthServiceClient(client(base, nil)).SignUp(t.Context(), accessv1.SignUpRequest_builder{
		Email: new("billing@tanvo.test"), Password: new("correct horse battery"), OrganizationName: new("Tanvo Cloud"),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	admin := headers{"Authorization": "Bearer " + up.GetSession().GetAccessToken(), "X-Tanvo-Organization": up.GetOrganization().GetOrganizationId()}
	for _, m := range []struct{ code, aggregation string }{
		{"tanvo_cloud_events", "AGGREGATION_TYPE_SUM"},
		{"tanvo_cloud_invoices", "AGGREGATION_TYPE_SUM"},
		{"tanvo_cloud_customers", "AGGREGATION_TYPE_MAX"},
	} {
		rest(t, http.MethodPost, base+"/v1/billable_metrics", admin,
			`{"name":"`+m.code+`","code":"`+m.code+`","aggregation_type":"`+m.aggregation+`","field_name":"value"}`, nil)
	}
	rest(t, http.MethodPost, base+"/v1/plans", admin, `{"name":"Cloud","code":"cloud","interval":"INTERVAL_MONTHLY","amount":{"currency":"EUR","amount":"0"},
		"charges":[
			{"code":"events","billable_metric_id":"code:tanvo_cloud_events","charge_model":"CHARGE_MODEL_STANDARD","properties":{"standard":{"amount":"0.01"}}},
			{"code":"customers","billable_metric_id":"code:tanvo_cloud_customers","charge_model":"CHARGE_MODEL_STANDARD","properties":{"standard":{"amount":"1"}}}]}`, nil)
	var key struct {
		APIKey struct {
			Secret string `json:"secret"`
		} `json:"api_key"`
	}
	rest(t, http.MethodPost, base+"/v1/api_keys", admin, `{"name":"tanvo-cloud"}`, &key)
	if key.APIKey.Secret == "" {
		t.Fatal("CreateApiKey() secret got = empty, want = a key")
	}
	return base, key.APIKey.Secret
}

// invoiceFees is the part of an invoice the test reads.
type invoiceFees struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Fees   []struct {
		Code  string `json:"billable_metric_code"`
		Units string `json:"units"`
	} `json:"fees"`
}

// awaitInvoice waits for a finalized invoice of the customer with the
// external ID ext in the organization of h at base, and returns it with
// its fees.
func awaitInvoice(t *testing.T, base string, h headers, ext string) invoiceFees {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for {
		var list struct {
			Invoices []invoiceFees `json:"invoices"`
		}
		rest(t, http.MethodGet, base+"/v1/customers/external_id%3A"+ext+"/invoices", h, "", &list)
		for _, inv := range list.Invoices {
			if inv.Status == "INVOICE_STATUS_FINALIZED" {
				var got struct {
					Invoice invoiceFees `json:"invoice"`
				}
				rest(t, http.MethodGet, base+"/v1/invoices/"+inv.ID, h, "", &got)
				return got.Invoice
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no finalized invoice for %s: %+v", ext, list.Invoices)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
