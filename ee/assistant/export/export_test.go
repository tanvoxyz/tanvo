// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package export

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

func method(t *testing.T, name protoreflect.FullName) protoreflect.MethodDescriptor {
	t.Helper()
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	d, err := files.FindDescriptorByName(name)
	if err != nil {
		t.Fatal(err)
	}
	return d.(protoreflect.MethodDescriptor)
}

func TestCSV(t *testing.T) {
	tests := []struct {
		name   string
		method protoreflect.FullName
		args   string
		pages  []string
		want   string
		rows   int
		calls  []string
	}{
		{
			name:   "pages",
			method: "tanvo.invoice.v1.InvoiceService.ListInvoices",
			args:   `{"page_size":5,"filter":"status = \"finalized\""}`,
			pages: []string{
				`{"invoices":[{"id":"a","total":{"amount":"-12.50","currency":"EUR"},"tags":["x","y"]}],"next_page_token":"p2"}`,
				`{"invoices":[{"id":"b","number":"=HYPERLINK(1)","total":{"amount":"3","currency":"EUR"}}],"next_page_token":""}`,
			},
			want: "id,total.amount,total.currency,tags,number\n" +
				"a,-12.50,EUR,x; y,\n" +
				"b,3,EUR,,'=HYPERLINK(1)\n",
			rows: 2,
			calls: []string{
				`{"filter":"status = \"finalized\"","page_size":1000}`,
				`{"filter":"status = \"finalized\"","page_size":1000,"page_token":"p2"}`,
			},
		},
		{
			name:   "one object",
			method: "tanvo.invoice.v1.InvoiceService.GetInvoice",
			args:   `{"id":"a"}`,
			pages:  []string{`{"invoice":{"id":"a","fees":[{"id":"f"}]}}`},
			want:   "invoice.id,invoice.fees\na,\"[{\"\"id\"\":\"\"f\"\"}]\"\n",
			rows:   1,
			calls:  []string{`{"id":"a"}`},
		},
		{
			name:   "empty list",
			method: "tanvo.invoice.v1.InvoiceService.ListInvoices",
			pages:  []string{`{"invoices":[]}`},
			want:   "",
			rows:   0,
			calls:  []string{`{"page_size":1000}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			call := func(_ context.Context, args []byte) ([]byte, error) {
				calls = append(calls, string(args))
				return []byte(tt.pages[len(calls)-1]), nil
			}
			res, err := CSV(context.Background(), method(t, tt.method), json.RawMessage(tt.args), call)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(res.CSV); got != tt.want {
				t.Errorf("CSV = %q, want = %q", got, tt.want)
			}
			if res.Rows != tt.rows || res.Truncated {
				t.Errorf("Rows, Truncated = %d, %v, want = %d, false", res.Rows, res.Truncated, tt.rows)
			}
			if len(calls) != len(tt.calls) {
				t.Fatalf("calls = %q, want = %q", calls, tt.calls)
			}
			for i := range calls {
				if calls[i] != tt.calls[i] {
					t.Errorf("call %d = %s, want = %s", i, calls[i], tt.calls[i])
				}
			}
		})
	}
}

func TestSafe(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", ""},
		{"plain", "plain"},
		{"=1+1", "'=1+1"},
		{"+33 1", "'+33 1"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"-12.5", "-12.5"},
		{"-", "'-"},
		{"-cmd", "'-cmd"},
		{"\tx", "'\tx"},
	}
	for _, tt := range tests {
		if got := safe(tt.in); got != tt.want {
			t.Errorf("safe(%q) = %q, want = %q", tt.in, got, tt.want)
		}
	}
}
