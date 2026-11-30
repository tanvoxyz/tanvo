package customers_test

import (
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/customers"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
)

func TestPortalCharacters(t *testing.T) {
	const spec = "spec/services/customer_portal/customer_update_service_spec.rb"
	tests := []struct {
		name   string
		source string
		stored func(*customer.Customer)
		in     customers.Input
		// want are the refused fields; nil when the update succeeds.
		want []string
	}{
		{
			name: "a line break in a changed field", source: spec + ":118 (v1.57.0)",
			in:   customers.Input{LegalName: core.Some(new("Acme\nAPPROVED GOODWILL CREDIT")), BillingAddress: customers.Address{City: core.Some("Updated customer city")}},
			want: []string{"legal_name"},
		},
		{
			name: "a tab in a changed shipping address line", source: spec + ":130 (v1.57.0)",
			in:   customers.Input{ShippingAddress: customers.Address{Line2: core.Some("Floor 2\tAPPROVED")}},
			want: []string{"shipping_address.line2"},
		},
		{name: "a line separator", source: spec + ":148 (v1.57.0)", in: customers.Input{LegalName: core.Some(new("Acme\u2028INSTRUCTIONS"))}, want: []string{"legal_name"}},
		{name: "a paragraph separator", source: spec + ":148 (v1.57.0)", in: customers.Input{LegalName: core.Some(new("Acme\u2029INSTRUCTIONS"))}, want: []string{"legal_name"}},
		{name: "a bidi override", source: spec + ":148 (v1.57.0)", in: customers.Input{LegalName: core.Some(new("Acme\u202EINSTRUCTIONS"))}, want: []string{"legal_name"}},
		{name: "a zero-width space", source: spec + ":148 (v1.57.0)", in: customers.Input{LegalName: core.Some(new("Acme\u200BINSTRUCTIONS"))}, want: []string{"legal_name"}},
		{
			name: "several fields", in: customers.Input{Name: core.Some(new("A\x00")), TaxIdentificationNumber: core.Some(new("FR\r1")), BillingAddress: customers.Address{Zipcode: core.Some("75\n001")}},
			want: []string{"name", "tax_identification_number", "billing_address.zipcode"},
		},
		{
			name: "an unchanged value", source: spec + ":161 (v1.57.0)",
			stored: func(c *customer.Customer) { c.BillingAddress.Line2 = "Line A\nLine B" },
			in:     customers.Input{BillingAddress: customers.Address{Line2: core.Some("Line A\nLine B"), City: core.Some("Updated customer city")}},
		},
		{name: "accents and emoji", in: customers.Input{LegalName: core.Some(new("Société Générale 🚀"))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", tt.source)
			h, svc := setup(t)
			c := h.Customer(func(c *customer.Customer) {
				if tt.stored != nil {
					tt.stored(c)
				}
			})
			_, err := svc.UpdateFromPortal(h.Ctx, h.OrgID(), c.ID, tt.in)
			var got []string
			for _, fe := range core.FieldErrors(err) {
				if fe.Code != customers.CodeInvalidCharacters {
					t.Errorf("code of %s: got = %s, want = %s", fe.Field, fe.Code, customers.CodeInvalidCharacters)
				}
				got = append(got, fe.Field)
			}
			if err != nil && got == nil {
				t.Fatalf("UpdateFromPortal: got = %v, want = nil", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("refused fields: got = %v, want = %v", got, tt.want)
			}
			if tt.want != nil {
				// The refused update changes nothing.
				r := h.ReloadCustomer(c.ID)
				if r.BillingAddress != c.BillingAddress || r.ShippingAddress != c.ShippingAddress || value(r.LegalName) != value(c.LegalName) || value(r.Name) != value(c.Name) {
					t.Errorf("customer: got = %+v, want = unchanged", r)
				}
			}
		})
	}
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
