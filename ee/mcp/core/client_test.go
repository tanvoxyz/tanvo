// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package core

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/mcp/internal/fakecore"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

func TestCall(t *testing.T) {
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	method := func(name protoreflect.FullName) protoreflect.MethodDescriptor {
		d, err := files.FindDescriptorByName(name)
		if err != nil {
			t.Fatal(err)
		}
		return d.(protoreflect.MethodDescriptor)
	}
	listPlans := method("tanvo.catalog.v1.PlanService.ListPlans")
	createCustomer := method("tanvo.customer.v1.CustomerService.CreateCustomer")
	fake := fakecore.Start(t, "tok")
	c := New(fake.URL, http.DefaultClient, files)

	for _, tt := range []struct {
		name     string
		md       protoreflect.MethodDescriptor
		token    string
		args     string
		want     string
		wantCode connect.Code
		wantArgs bool
	}{
		{name: "list", md: listPlans, token: "tok", args: `{"filter":"status = \"active\""}`, want: `{"plans":[{"id":"pln_1","code":"starter","name":"Starter"}]}`},
		{name: "no arguments", md: listPlans, token: "tok", want: `{"plans":[{"id":"pln_1","code":"starter","name":"Starter"}]}`},
		{name: "JSON names", md: listPlans, token: "tok", args: `{"pageSize":5}`, want: `{"plans":[{"id":"pln_1","code":"starter","name":"Starter"}]}`},
		{name: "write", md: createCustomer, token: "tok", args: `{"customer":{"external_id":"cus_1","name":"Acme"}}`, want: `{"customer":{"external_id":"cus_1","name":"Acme"}}`},
		{name: "unknown field", md: listPlans, token: "tok", args: `{"nope":1}`, wantArgs: true},
		{name: "not an object", md: listPlans, token: "tok", args: `[]`, wantArgs: true},
		{name: "core error", md: createCustomer, token: "tok", args: `{"customer":{}}`, wantCode: connect.CodeInvalidArgument},
		{name: "other token", md: listPlans, token: "other", wantCode: connect.CodeUnauthenticated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.Call(t.Context(), tt.md, tt.token, []byte(tt.args))
			switch {
			case tt.wantArgs:
				if !errors.Is(err, ErrArguments) {
					t.Errorf("got error = %v, want = %v", err, ErrArguments)
				}
			case tt.wantCode != 0:
				if code := connect.CodeOf(err); code != tt.wantCode {
					t.Errorf("got code = %v (%v), want = %v", code, err, tt.wantCode)
				}
			case err != nil:
				t.Fatalf("got error = %v, want none", err)
			case compact(t, got) != compact(t, []byte(tt.want)):
				t.Errorf("got = %s, want = %s", got, tt.want)
			}
		})
	}
	if got := fake.Customers(); !slices.Equal(got, []string{"cus_1"}) {
		t.Errorf("got customers = %v, want = [cus_1]", got)
	}
	if got := fake.Filters(); got[0] != `status = "active"` {
		t.Errorf("got filter = %q, want = %q", got[0], `status = "active"`)
	}
}
