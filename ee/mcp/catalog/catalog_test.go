// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package catalog

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	_ "google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

func apiCatalog(t *testing.T) *Catalog {
	t.Helper()
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(files)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSnake(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"ListPlans", "list_plans"},
		{"GetMRR", "get_mrr"},
		{"GenerateInvoiceX402PaymentUrl", "generate_invoice_x402_payment_url"},
		{"CreateApiKey", "create_api_key"},
		{"GetHTTPStatus", "get_http_status"},
		{"Get", "get"},
	} {
		if got := snake(tt.in); got != tt.want {
			t.Errorf("snake(%q): got = %q, want = %q", tt.in, got, tt.want)
		}
	}
}

func TestCatalog(t *testing.T) {
	c := apiCatalog(t)
	valid := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	for _, tool := range c.Tools() {
		if strings.HasPrefix(tool.Procedure, "/tanvo.dataapi.") {
			t.Errorf("tool %s calls the Data API, served by tanvo-analytics", tool.Name)
		}
		if !valid.MatchString(tool.Name) {
			t.Errorf("tool name %q: want snake_case of at most 64 characters", tool.Name)
		}
		if tool.Permission == "" || tool.Description == "" {
			t.Errorf("tool %s: got permission = %q, description = %q, want both", tool.Name, tool.Permission, tool.Description)
		}
		if tool.ReadOnly && tool.Destructive {
			t.Errorf("tool %s: got read-only and destructive", tool.Name)
		}
	}
	for _, tt := range []struct {
		name       string
		present    bool
		readOnly   bool
		permission string
		describes  []string
	}{
		{name: "list_plans", present: true, readOnly: true, permission: "plans:read", describes: []string{"Lists plans", "GET /v1/plans", "plans:read"}},
		{name: "create_customer", present: true, permission: "customers:create", describes: []string{"POST /v1/customers", "Changes data."}},
		{name: "list_api_keys", present: true, readOnly: true},
		// Access management writes, token minting, sign-in and the
		// session's own RPCs are not tools.
		{name: "create_api_key"},
		{name: "create_role"},
		{name: "create_mcp_token"},
		{name: "create_data_api_token"},
		{name: "sign_in_with_password"},
		{name: "get_current_user"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tool, ok := c.Tool(tt.name)
			if ok != tt.present {
				t.Fatalf("got present = %v, want = %v", ok, tt.present)
			}
			if !ok {
				return
			}
			if tool.ReadOnly != tt.readOnly {
				t.Errorf("got read-only = %v, want = %v", tool.ReadOnly, tt.readOnly)
			}
			if tt.permission != "" && tool.Permission != tt.permission {
				t.Errorf("got permission = %q, want = %q", tool.Permission, tt.permission)
			}
			for _, d := range tt.describes {
				if !strings.Contains(tool.Description, d) {
					t.Errorf("got description = %q, want it to contain %q", tool.Description, d)
				}
			}
		})
	}
}

func TestSelect(t *testing.T) {
	c := apiCatalog(t)
	sel, err := c.Select([]string{"catalog", "customer"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sel.Domains(); !slices.Equal(got, []string{"catalog", "customer"}) {
		t.Errorf("got domains = %v, want = [catalog customer]", got)
	}
	if _, ok := sel.Tool("list_invoices"); ok {
		t.Error("got list_invoices in the catalog and customer domains, want it left out")
	}
	if _, ok := sel.Tool("list_plans"); !ok {
		t.Error("got no list_plans in the catalog domain, want it")
	}
	if _, err := c.Select([]string{"nope"}); err == nil {
		t.Error("got no error for an unknown domain, want one")
	}
}

func TestSchemaOfAPI(t *testing.T) {
	c := apiCatalog(t)
	for _, tt := range []struct {
		tool    string
		want    string // a fragment of the schema's JSON
		without bool   // want the fragment absent
	}{
		// Output-only fields are not inputs.
		{tool: "update_plan", want: `"created_at"`, without: true},
		{tool: "update_plan", want: `"active_subscriptions_count"`, without: true},
		{tool: "get_customer", want: `"required":["customer_id"]`},
		{tool: "list_plans", want: `"page_size":{"description":"The maximum number of results; 20 by default, at most 1000.","type":"integer"}`},
		{tool: "update_plan", want: `"update_mask":{"description":"The fields to update; empty updates every field that is set.","type":"string"}`},
	} {
		tool, ok := c.Tool(tt.tool)
		if !ok {
			t.Fatalf("no tool %s", tt.tool)
		}
		b, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), tt.want) == tt.without {
			t.Errorf("%s: got schema = %s, want %s present = %v", tt.tool, b, tt.want, !tt.without)
		}
	}
}

// TestSchema checks the JSON mapping of each kind of field on a message
// built for the test.
func TestSchema(t *testing.T) {
	label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	repeated := descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	field := func(name string, n int32, typ descriptorpb.FieldDescriptorProto_Type, typeName string, l *descriptorpb.FieldDescriptorProto_Label) *descriptorpb.FieldDescriptorProto {
		f := &descriptorpb.FieldDescriptorProto{Name: &name, Number: &n, Type: typ.Enum(), Label: l, JsonName: &name}
		if typeName != "" {
			f.TypeName = &typeName
		}
		return f
	}
	str := func(s string) *string { return &s }
	fdp := &descriptorpb.FileDescriptorProto{
		Name:       str("test.proto"),
		Package:    str("test"),
		Syntax:     str("proto3"),
		Dependency: []string{"google/protobuf/timestamp.proto"},
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: str("Color"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: str("COLOR_UNSPECIFIED"), Number: new(int32(0))},
				{Name: str("COLOR_RED"), Number: new(int32(1))},
			},
		}},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: str("Node"),
			Field: []*descriptorpb.FieldDescriptorProto{
				field("flag", 1, descriptorpb.FieldDescriptorProto_TYPE_BOOL, "", label),
				field("count", 2, descriptorpb.FieldDescriptorProto_TYPE_INT64, "", label),
				field("ratio", 3, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "", label),
				field("blob", 4, descriptorpb.FieldDescriptorProto_TYPE_BYTES, "", label),
				field("color", 5, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".test.Color", label),
				field("at", 6, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".google.protobuf.Timestamp", label),
				field("tags", 7, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", repeated),
				field("children", 8, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".test.Node", repeated),
				field("labels", 9, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".test.Node.LabelsEntry", repeated),
			},
			NestedType: []*descriptorpb.DescriptorProto{{
				Name:    str("LabelsEntry"),
				Options: &descriptorpb.MessageOptions{MapEntry: new(true)},
				Field: []*descriptorpb.FieldDescriptorProto{
					field("key", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", label),
					field("value", 2, descriptorpb.FieldDescriptorProto_TYPE_INT32, "", label),
				},
			}},
		}},
	}
	fd, err := protodesc.NewFile(fdp, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(Schema(fd.Messages().ByName("Node")))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"additionalProperties":false,"properties":{` +
		`"at":{"format":"date-time","type":"string"},` +
		`"blob":{"contentEncoding":"base64","type":"string"},` +
		`"children":{"items":{"type":"object"},"type":"array"},` +
		`"color":{"enum":["COLOR_RED"],"type":"string"},` +
		`"count":{"type":["integer","string"]},` +
		`"flag":{"type":"boolean"},` +
		`"labels":{"additionalProperties":{"type":"integer"},"type":"object"},` +
		`"ratio":{"type":"number"},` +
		`"tags":{"items":{"type":"string"},"type":"array"}` +
		`},"type":"object"}`
	if string(got) != want {
		t.Errorf("got schema = %s, want = %s", got, want)
	}
}

func TestDataAPI(t *testing.T) {
	files, err := descriptor.Files()
	if err != nil {
		t.Fatalf("descriptor.Files() = %v", err)
	}
	c, err := NewDataAPI(files)
	if err != nil {
		t.Fatalf("NewDataAPI() = %v, want = nil", err)
	}
	if got := c.Domains(); !slices.Equal(got, []string{"dataapi"}) {
		t.Errorf("Domains() got = %v, want = [dataapi]", got)
	}
	mrr, ok := c.Tool("get_mrr")
	if !ok {
		t.Fatalf("Tool(get_mrr) = absent, want = present")
	}
	if !mrr.ReadOnly || mrr.Permission != "data_api:read" || !strings.HasPrefix(mrr.Procedure, "/tanvo.dataapi.v1.DataApiService/") {
		t.Errorf("get_mrr got = read-only %t, permission %q, procedure %q, want = read-only data_api:read of DataApiService",
			mrr.ReadOnly, mrr.Permission, mrr.Procedure)
	}
}
