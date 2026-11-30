package customers_test

import (
	"context"
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/customers"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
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
			name: "several fields", in: customers.Input{Name: core.Some(new("A\x00")), Firstname: core.Some(new("Jo\re")), BillingAddress: customers.Address{City: core.Some("Pa\nris")}},
			want: []string{"name", "firstname", "billing_address.city"},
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

func TestPortalLockedFields(t *testing.T) {
	const spec = "spec/services/customer_portal/customer_update_service_spec.rb"
	withShipping := append(organization.DefaultCustomerPortalLockedFields(), organization.CustomerPortalFieldShippingAddress)
	every := customers.Input{
		CustomerType: core.Some(customer.TypeIndividual), DocumentLocale: core.Some(new("es")),
		Name: core.Some(new("Updated customer name")), Firstname: core.Some(new("Updated customer firstname")),
		Lastname: core.Some(new("Updated customer lastname")), LegalName: core.Some(new("Updated customer legal_name")),
		TaxIdentificationNumber: core.Some(new("2246")), Email: core.Some(new("customer@email.test")),
		BillingAddress: customers.Address{
			Line1: core.Some("Updated customer address line1"), Line2: core.Some("Updated customer address line2"),
			Zipcode: core.Some("Updated customer zipcode"), City: core.Some("Updated customer city"),
			State: core.Some("Updated customer state"), Country: core.Some("PT"),
		},
		ShippingAddress: customers.Address{City: core.Some("Updated customer shipping city"), Country: core.Some("PT")},
	}
	tests := []struct {
		name   string
		source string
		locked []organization.CustomerPortalField
		in     customers.Input
		// want are the refused fields, sorted; nil when the update succeeds.
		want []string
		// check inspects the updated customer.
		check func(t *testing.T, c *customer.Customer)
	}{
		{
			name: "nothing locked", source: spec + ":10 (v1.57.0)", locked: []organization.CustomerPortalField{}, in: every,
			check: func(t *testing.T, c *customer.Customer) {
				if c.BillingAddress.Country != "PT" || value(c.TaxIdentificationNumber) != "2246" {
					t.Errorf("country, tax ID: got = %s, %s, want = PT, 2246", c.BillingAddress.Country, value(c.TaxIdentificationNumber))
				}
			},
		},
		{
			name: "the default locks the tax fields", source: spec + ":222 (v1.57.0)", locked: organization.DefaultCustomerPortalLockedFields(), in: every,
			want: []string{"billing_address.country", "billing_address.zipcode", "tax_identification_number"},
		},
		{
			name: "locked fields sent with their values", source: spec + ":236 (v1.57.0)", locked: organization.DefaultCustomerPortalLockedFields(),
			in: customers.Input{
				Name: core.Some(new("Updated customer name")), TaxIdentificationNumber: core.Some(new("")),
				BillingAddress: customers.Address{Country: core.Some("fr"), Zipcode: core.Some("75001")},
			},
			check: func(t *testing.T, c *customer.Customer) {
				if value(c.Name) != "Updated customer name" || c.BillingAddress.Country != "FR" || c.BillingAddress.Zipcode != "75001" {
					t.Errorf("customer: got = %s %s %s, want = Updated customer name FR 75001", value(c.Name), c.BillingAddress.Country, c.BillingAddress.Zipcode)
				}
			},
		},
		{
			name: "one locked field changes", source: spec + ":257 (v1.57.0)", locked: organization.DefaultCustomerPortalLockedFields(),
			in:   customers.Input{Name: core.Some(new("Updated customer name")), BillingAddress: customers.Address{Country: core.Some("LU"), Zipcode: core.Some("75001")}},
			want: []string{"billing_address.country"},
		},
		{
			name: "the locked shipping address sent unchanged", source: spec + ":267 (v1.57.0)", locked: withShipping,
			in: customers.Input{Name: core.Some(new("Updated customer name")), ShippingAddress: customers.Address{City: core.Some("Lyon"), Country: core.Some("fr")}},
			check: func(t *testing.T, c *customer.Customer) {
				if value(c.Name) != "Updated customer name" || c.ShippingAddress.City != "Lyon" {
					t.Errorf("customer: got = %s, %s, want = Updated customer name, Lyon", value(c.Name), c.ShippingAddress.City)
				}
			},
		},
		{
			name: "the locked shipping address changes", source: spec + ":288 (v1.57.0)", locked: withShipping,
			in:   customers.Input{ShippingAddress: customers.Address{City: core.Some("Paris")}},
			want: []string{"shipping_address"},
		},
		{
			name: "only editable fields", source: spec + ":304 (v1.57.0)", locked: organization.DefaultCustomerPortalLockedFields(),
			in: customers.Input{Name: core.Some(new("Updated customer name")), BillingAddress: customers.Address{City: core.Some("Updated customer city")}},
			check: func(t *testing.T, c *customer.Customer) {
				if c.BillingAddress.City != "Updated customer city" {
					t.Errorf("city: got = %s, want = Updated customer city", c.BillingAddress.City)
				}
			},
		},
		{
			name: "moving out of the EU", source: spec + ":315 (v1.57.0)", locked: organization.DefaultCustomerPortalLockedFields(),
			in:   customers.Input{BillingAddress: customers.Address{Country: core.Some("US"), Zipcode: core.Some("10001")}},
			want: []string{"billing_address.country", "billing_address.zipcode"},
		},
		{
			name: "a locked field is refused before characters", source: "app/services/customer_portal/customer_update_service.rb:31-36 (v1.57.0)",
			locked: []organization.CustomerPortalField{organization.CustomerPortalFieldName},
			in:     customers.Input{Name: core.Some(new("New")), LegalName: core.Some(new("A\nB"))},
			want:   []string{"name"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", tt.source)
			h, svc := setup(t)
			h.Org.CustomerPortalLockedFields = tt.locked
			h.Do(func(ctx context.Context, r port.Repos) error { return r.Organizations.Update(ctx, h.Org) })
			c := h.Customer(func(c *customer.Customer) {
				c.BillingAddress = core.Address{Country: "FR", Zipcode: "75001", City: "Paris"}
				c.ShippingAddress = core.Address{Country: "FR", City: "Lyon"}
			})
			got, err := svc.UpdateFromPortal(h.Ctx, h.OrgID(), c.ID, tt.in)
			var fields []string
			for _, fe := range core.FieldErrors(err) {
				fields = append(fields, fe.Field)
			}
			slices.Sort(fields)
			if err != nil && fields == nil {
				t.Fatalf("UpdateFromPortal: got = %v, want = nil", err)
			}
			if !slices.Equal(fields, tt.want) {
				t.Fatalf("refused fields: got = %v, want = %v", fields, tt.want)
			}
			if tt.want != nil {
				r := h.ReloadCustomer(c.ID)
				if r.BillingAddress != c.BillingAddress || r.ShippingAddress != c.ShippingAddress || value(r.Name) != value(c.Name) {
					t.Errorf("customer: got = %+v, want = unchanged", r)
				}
				return
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
