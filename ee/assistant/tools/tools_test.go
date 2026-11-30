// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package tools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/MichaelKinsy/PiG/agent"
	"github.com/MichaelKinsy/PiG/ai"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/assistant/tools"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

// fakeCaller records the calls and answers with out or err.
type fakeCaller struct {
	out   []byte
	err   error
	calls []string
}

func (f *fakeCaller) Call(_ context.Context, md protoreflect.MethodDescriptor, token string, args []byte) ([]byte, error) {
	f.calls = append(f.calls, fmt.Sprintf("%s %s %s", md.FullName(), token, args))
	return f.out, f.err
}

func catalogs(t *testing.T) (core, data *catalog.Catalog) {
	t.Helper()
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	if core, err = catalog.New(files); err != nil {
		t.Fatal(err)
	}
	if data, err = catalog.NewDataAPI(files); err != nil {
		t.Fatal(err)
	}
	return core, data
}

func box(t *testing.T, writes bool, c *fakeCaller) *tools.Toolbox {
	t.Helper()
	coreCat, dataCat := catalogs(t)
	return tools.New(writes,
		tools.Source{Catalog: coreCat, Caller: c, Token: "core-token"},
		tools.Source{Catalog: dataCat, Caller: c, Token: "data-token", Prefix: tools.DataAPIPrefix})
}

func run(t *testing.T, b *tools.Toolbox, name string, args any) agent.AgentToolResult {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range b.AgentTools() {
		if tool.Name() == name {
			res, err := tool.Execute(context.Background(), "call-1", raw, nil)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return res
		}
	}
	t.Fatalf("no tool %s", name)
	return agent.AgentToolResult{}
}

func textOf(r agent.AgentToolResult) string {
	var parts []string
	for _, c := range r.Content {
		if t, ok := c.(ai.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	return strings.Join(parts, "")
}

func TestToolboxWrites(t *testing.T) {
	tests := []struct {
		name   string
		writes bool
		rpc    string
		want   bool
	}{
		{"reads without writes", false, "list_invoices", true},
		{"writes left out", false, "create_customer", false},
		{"writes kept", true, "create_customer", true},
		{"data api prefixed", false, "data_api_get_mrr", true},
		{"core get_mrr", false, "get_mrr", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := box(t, tt.writes, &fakeCaller{})
			if _, got := b.RPC(tt.rpc); got != tt.want {
				t.Errorf("RPC(%q) found = %v, want = %v", tt.rpc, got, tt.want)
			}
			if got := b.Writes(); got != tt.writes {
				t.Errorf("Writes() = %v, want = %v", got, tt.writes)
			}
		})
	}
}

func TestFind(t *testing.T) {
	b := box(t, false, &fakeCaller{})
	tests := []struct {
		name  string
		args  map[string]string
		first string
		none  bool
	}{
		{"keywords", map[string]string{"query": "list invoices"}, "list_invoices", false},
		{"domain", map[string]string{"query": "mrr", "domain": "dataapi"}, "data_api_get_mrr", false},
		{"no match", map[string]string{"query": "zzqx"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := run(t, b, tools.FindTools, tt.args)
			got := textOf(res)
			if tt.none {
				if !strings.HasPrefix(got, "No tool matches") || !strings.Contains(got, "invoice") {
					t.Errorf("got = %q, want = no match with the domains", got)
				}
				return
			}
			if !strings.HasPrefix(got, tt.first+" (") {
				t.Errorf("got = %q, want = first %s", got, tt.first)
			}
		})
	}
}

func TestDescribe(t *testing.T) {
	b := box(t, false, &fakeCaller{})
	got := textOf(run(t, b, tools.DescribeTool, map[string]string{"name": "list_invoices"}))
	if !strings.HasPrefix(got, "list_invoices\n") || !strings.Contains(got, `"page_size"`) {
		t.Errorf("got = %q, want = the description and schema of list_invoices", got)
	}
	res := run(t, b, tools.DescribeTool, map[string]string{"name": "create_customer"})
	if !res.IsError || !strings.Contains(textOf(res), "read-only access") {
		t.Errorf("got = %q (error %v), want = an unknown tool in a read-only toolbox", textOf(res), res.IsError)
	}
}

func TestCall(t *testing.T) {
	long := `"` + strings.Repeat("é", 30<<10) + `"`
	tests := []struct {
		name     string
		rpc      string
		caller   fakeCaller
		wantText string
		wantErr  bool
		wantCall string
		details  tools.Details
	}{
		{
			name: "ok", rpc: "list_invoices", caller: fakeCaller{out: []byte(`{"invoices":[]}`)},
			wantText: `{"invoices":[]}`, wantCall: `tanvo.invoice.v1.InvoiceService.ListInvoices core-token {"page_size":5}`,
			details: tools.Details{RPC: "list_invoices", Exportable: true},
		},
		{
			name: "data api token", rpc: "data_api_get_mrr", caller: fakeCaller{out: []byte(`{}`)},
			wantText: `{}`, wantCall: `tanvo.dataapi.v1.DataApiService.GetMrr data-token {"page_size":5}`,
			details: tools.Details{RPC: "data_api_get_mrr", Exportable: true},
		},
		{
			name: "permission denied", rpc: "list_invoices",
			caller:   fakeCaller{err: connect.NewError(connect.CodePermissionDenied, "invoices:view is required")},
			wantText: "The member's role does not allow list_invoices", wantErr: true,
			details: tools.Details{RPC: "list_invoices"},
		},
		{
			name: "bad arguments", rpc: "list_invoices",
			caller:   fakeCaller{err: fmt.Errorf("%w: unknown field \"x\"", core.ErrArguments)},
			wantText: "describe_tool", wantErr: true,
			details: tools.Details{RPC: "list_invoices"},
		},
		{
			name: "cut", rpc: "list_invoices", caller: fakeCaller{out: []byte(long)},
			wantText: "[cut: the result has", details: tools.Details{RPC: "list_invoices", Exportable: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.caller
			b := box(t, false, &c)
			res := run(t, b, tools.CallTool, map[string]any{"name": tt.rpc, "arguments": map[string]int{"page_size": 5}})
			if got := textOf(res); !strings.Contains(got, tt.wantText) {
				t.Errorf("text = %.200q, want = containing %q", got, tt.wantText)
			}
			if got := len(textOf(res)); got > 49<<10 {
				t.Errorf("len(text) = %d, want = at most 48 KiB and a note", got)
			}
			if res.IsError != tt.wantErr {
				t.Errorf("IsError = %v, want = %v", res.IsError, tt.wantErr)
			}
			if got, _ := res.Details.(tools.Details); got != tt.details {
				t.Errorf("Details = %+v, want = %+v", got, tt.details)
			}
			if tt.wantCall != "" && (len(c.calls) != 1 || c.calls[0] != tt.wantCall) {
				t.Errorf("calls = %q, want = [%q]", c.calls, tt.wantCall)
			}
		})
	}
}

func TestDomains(t *testing.T) {
	b := box(t, false, &fakeCaller{})
	d := b.Domains()
	if d["invoice"] == 0 || d["dataapi"] == 0 {
		t.Errorf("Domains() = %v, want = invoice and dataapi", d)
	}
}
