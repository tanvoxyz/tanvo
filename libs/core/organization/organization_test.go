package organization

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/internal/spectest"
)

var testNow = time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

func fieldErrors(err error) []string {
	out := []string{}
	for _, fe := range core.FieldErrors(err) {
		out = append(out, fe.String())
	}
	return out
}

func TestBillingEntityValidate(t *testing.T) {
	type tc struct {
		Name                  string   `yaml:"name"`
		Source                string   `yaml:"source"`
		EntityName            *string  `yaml:"entity_name"`
		DocumentNumberPrefix  *string  `yaml:"document_number_prefix"`
		Email                 *string  `yaml:"email"`
		Country               *string  `yaml:"country"`
		DocumentLocale        *string  `yaml:"document_locale"`
		FooterLength          int      `yaml:"footer_length"`
		EmailSettings         []string `yaml:"email_settings"`
		IssuingDateAnchor     *string  `yaml:"issuing_date_anchor"`
		IssuingDateAdjustment *string  `yaml:"issuing_date_adjustment"`
		EInvoicing            bool     `yaml:"einvoicing"`
		EUTaxManagement       bool     `yaml:"eu_tax_management"`
		GracePeriodDays       int      `yaml:"grace_period_days"`
		Errors                []string `yaml:"errors"`
	}
	id := core.MustParseID[core.BillingEntityID]("0190a0a0-0000-7000-8000-00000000abcd")
	for _, c := range spectest.Load[tc](t, "billing_entity.yaml") {
		t.Run(c.Name, func(t *testing.T) {
			b := NewBillingEntity(core.OrganizationID{}, id, "acme", "Acme Corp", testNow)
			b.Address.Country = "FR"
			if c.EntityName != nil {
				b.Name = *c.EntityName
			}
			if c.DocumentNumberPrefix != nil {
				b.DocumentNumberPrefix = NormalizeDocumentNumberPrefix(*c.DocumentNumberPrefix)
			}
			b.Email = c.Email
			if c.Country != nil {
				b.Address.Country = *c.Country
			}
			b.Address = b.Address.Normalize()
			if c.DocumentLocale != nil {
				b.DocumentLocale = *c.DocumentLocale
			}
			if c.FooterLength > 0 {
				f := strings.Repeat("a", c.FooterLength)
				b.InvoiceFooter = &f
			}
			for _, s := range c.EmailSettings {
				b.EmailSettings = append(b.EmailSettings, EmailSetting(s))
			}
			if c.IssuingDateAnchor != nil {
				b.IssuingDateAnchor = core.IssuingDateAnchor(*c.IssuingDateAnchor)
			}
			if c.IssuingDateAdjustment != nil {
				b.IssuingDateAdjustment = core.IssuingDateAdjustment(*c.IssuingDateAdjustment)
			}
			b.EInvoicing = c.EInvoicing
			b.EUTaxManagement = c.EUTaxManagement
			b.InvoiceGracePeriodDays = c.GracePeriodDays
			if got := fieldErrors(b.Validate()); !slices.Equal(got, c.Errors) {
				t.Errorf("Validate() errors got = %v, want = %v (%s)", got, c.Errors, c.Source)
			}
		})
	}
}

func TestDefaultDocumentNumberPrefix(t *testing.T) {
	id := core.MustParseID[core.BillingEntityID]("0190a0a0-0000-7000-8000-00000000abcd")
	tests := []struct {
		name, entity, want string
	}{
		{"first three letters and last four id characters", "Acme Corp", "ACM-ABCD"}, // spec/models/billing_entity_spec.rb:265
		{"non-letters are skipped", "1-a b&c", "ABC-ABCD"},
		{"short names", "Zé", "Z-ABCD"},
	}
	for _, tt := range tests {
		if got := DefaultDocumentNumberPrefix(tt.entity, id); got != tt.want {
			t.Errorf("%s: DefaultDocumentNumberPrefix(%q) got = %q, want = %q", tt.name, tt.entity, got, tt.want)
		}
	}
}

func TestBillingEntityArchive(t *testing.T) {
	b := NewBillingEntity(core.OrganizationID{}, core.BillingEntityID{}, "acme", "Acme", testNow)
	b.IsDefault = true
	if err := b.Archive(testNow); err != nil {
		t.Fatalf("Archive() error got = %v, want = nil", err)
	}
	if !b.Archived() || b.IsDefault {
		t.Errorf("Archive() got = archived %v default %v, want = archived true default false", b.Archived(), b.IsDefault)
	}
	if err := b.Archive(testNow); err == nil {
		t.Errorf("second Archive() error got = nil, want = core.ErrInvalidTransition")
	}
}

func TestEUVATEligible(t *testing.T) {
	// spec/models/billing_entity_spec.rb:332
	for country, want := range map[string]bool{"": false, "US": false, "FR": true} {
		b := &BillingEntity{Address: core.Address{Country: country}}
		if got := b.EUVATEligible(); got != want {
			t.Errorf("EUVATEligible() with country %q got = %v, want = %v", country, got, want)
		}
	}
}

func TestOrganizationValidate(t *testing.T) {
	o := New(core.OrganizationID{}, "Acme, Inc.", testNow)
	if o.Slug != "acme-inc" {
		t.Errorf("Slugify got = %q, want = %q", o.Slug, "acme-inc")
	}
	if err := o.Validate(); err != nil {
		t.Errorf("Validate() got = %v, want = nil", err)
	}
	o.AuthenticationMethods = nil
	o.Name = ""
	want := []string{"name: value_is_mandatory", "authentication_methods: value_is_mandatory"}
	if got := fieldErrors(o.Validate()); !slices.Equal(got, want) {
		t.Errorf("Validate() errors got = %v, want = %v", got, want)
	}
}

func TestOrganizationDocumentNumberPrefix(t *testing.T) {
	id := core.MustParseID[core.OrganizationID]("0190a0a0-0000-7000-8000-00000000abcd")
	// source: spec/models/organization_spec.rb:273
	if got := New(id, "Lago", testNow).DocumentNumberPrefix; got != "LAG-ABCD" {
		t.Errorf("New(Lago).DocumentNumberPrefix got = %q, want = %q", got, "LAG-ABCD")
	}
	// The first three characters are kept as they are, upper-cased.
	if got := DefaultOrganizationDocumentNumberPrefix("1-ab", id); got != "1-A-ABCD" {
		t.Errorf("DefaultOrganizationDocumentNumberPrefix(1-ab) got = %q, want = %q", got, "1-A-ABCD")
	}
	tests := []struct {
		prefix string
		want   []string
	}{
		{"ORG-55", []string{}}, // spec/models/customer_spec.rb:1136
		{"", []string{"document_number_prefix: value_is_mandatory"}},
		{strings.Repeat("A", 11), []string{"document_number_prefix: value_is_too_long"}}, // app/models/organization.rb:185
		{"org-55", []string{"document_number_prefix: invalid_format"}},
	}
	for _, tt := range tests {
		o := New(id, "Lago", testNow)
		o.DocumentNumberPrefix = tt.prefix
		if got := fieldErrors(o.Validate()); !slices.Equal(got, tt.want) {
			t.Errorf("Validate(%q) errors got = %v, want = %v", tt.prefix, got, tt.want)
		}
	}
}

func TestCustomerPortalLockedFields(t *testing.T) {
	tests := []struct {
		name   string
		source string
		fields []CustomerPortalField
		want   []string
	}{
		{name: "the default", source: "spec/models/organization_spec.rb:204 (v1.57.0)", fields: DefaultCustomerPortalLockedFields(), want: []string{}},
		{name: "every portal field", source: "spec/models/organization_spec.rb:209 (v1.57.0)", fields: CustomerPortalFieldValues(), want: []string{}},
		{name: "nothing locked", source: "app/models/organization.rb (v1.57.0)", fields: []CustomerPortalField{}, want: []string{}},
		{name: "a field the portal does not change", source: "spec/models/organization_spec.rb:215 (v1.57.0)", fields: []CustomerPortalField{"currency"}, want: []string{"customer_portal_locked_fields: unsupported_value"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", tt.source)
			o := New(core.MustParseID[core.OrganizationID]("0190a0a0-0000-7000-8000-0000000000aa"), "Acme", testNow)
			o.CustomerPortalLockedFields = tt.fields
			if got := fieldErrors(o.Validate()); !slices.Equal(got, tt.want) {
				t.Errorf("Validate: got = %v, want = %v", got, tt.want)
			}
		})
	}
	if got, want := New(core.MustParseID[core.OrganizationID]("0190a0a0-0000-7000-8000-0000000000aa"), "Acme", testNow).CustomerPortalLockedFields, []CustomerPortalField{"country", "zipcode", "tax_identification_number"}; !slices.Equal(got, want) {
		t.Errorf("default locked fields: got = %v, want = %v", got, want)
	}
}
