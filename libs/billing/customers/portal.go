package customers

import (
	"strings"
	"unicode"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

// CodeInvalidCharacters is the validation code of a customer portal value
// holding a control character, a format character (bidirectional
// overrides, zero-width characters) or a Unicode line or paragraph
// separator.
const CodeInvalidCharacters = "invalid_characters"

// invalidCharacter reports whether r is a character a customer cannot
// enter from the portal (Unicode categories Cc, Cf, Zl and Zp).
//
// source: app/services/customer_portal/customer_update_service.rb:21-23 (v1.57.0)
func invalidCharacter(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

func hasInvalidCharacter(s string) bool {
	for _, r := range s {
		if invalidCharacter(r) {
			return true
		}
	}
	return false
}

// checkPortalCharacters refuses the free text values of in, sent from the
// customer portal, that differ from those of cur and hold an invalid
// character ([CodeInvalidCharacters]). The portal form sends every field
// on each save, so the values already stored are not checked; the API
// keeps accepting line breaks and tabs.
//
// source: app/services/customer_portal/customer_update_service.rb:118-130 (v1.57.0)
func checkPortalCharacters(cur *customer.Customer, in Input) error {
	var v core.Validator
	text := func(field string, o core.Optional[*string], stored *string) {
		if o.Set && o.Value != nil && *o.Value != value(stored) && hasInvalidCharacter(*o.Value) {
			v.Add(field, CodeInvalidCharacters)
		}
	}
	line := func(field string, o core.Optional[string], stored string) {
		if o.Set && o.Value != stored && hasInvalidCharacter(o.Value) {
			v.Add(field, CodeInvalidCharacters)
		}
	}
	address := func(prefix string, a Address, stored core.Address) {
		line(prefix+".line1", a.Line1, stored.Line1)
		line(prefix+".line2", a.Line2, stored.Line2)
		line(prefix+".zipcode", a.Zipcode, stored.Zipcode)
		line(prefix+".city", a.City, stored.City)
		line(prefix+".state", a.State, stored.State)
	}
	text("name", in.Name, cur.Name)
	text("firstname", in.Firstname, cur.Firstname)
	text("lastname", in.Lastname, cur.Lastname)
	text("legal_name", in.LegalName, cur.LegalName)
	text("tax_identification_number", in.TaxIdentificationNumber, cur.TaxIdentificationNumber)
	address("billing_address", in.BillingAddress, cur.BillingAddress)
	address("shipping_address", in.ShippingAddress, cur.ShippingAddress)
	return v.Err()
}

// CodeNotEditable is the validation code of a customer portal change to a
// field the organization locked
// ([organization.Organization.CustomerPortalLockedFields]).
const CodeNotEditable = "value_is_not_editable"

// checkPortalLocked refuses the values of in that change a field locked in
// the customer portal ([CodeNotEditable]) and unsets those that keep the
// stored value: portals released before the setting send the whole form,
// so only an actual change is refused. Empty and unset values are the
// same; the country is compared upper-cased; the shipping address is
// locked as a whole and refused when any of its fields changes.
//
// source: app/services/customer_portal/customer_update_service.rb:100-131 (v1.57.0)
func checkPortalLocked(cur *customer.Customer, in *Input, locked []organization.CustomerPortalField) error {
	var v core.Validator
	same := func(a, b string, upper bool) bool {
		if upper {
			a, b = strings.ToUpper(a), strings.ToUpper(b)
		}
		return a == b
	}
	text := func(field string, o *core.Optional[*string], stored *string) {
		if !o.Set {
			return
		}
		if value(o.Value) == value(stored) {
			*o = core.Optional[*string]{}
			return
		}
		v.Add(field, CodeNotEditable)
	}
	line := func(field string, o *core.Optional[string], stored string, upper bool) {
		if !o.Set {
			return
		}
		if same(o.Value, stored, upper) {
			*o = core.Optional[string]{}
			return
		}
		v.Add(field, CodeNotEditable)
	}
	for _, f := range locked {
		switch f {
		case organization.CustomerPortalFieldCustomerType:
			if in.CustomerType.Set {
				if in.CustomerType.Value == cur.CustomerType {
					in.CustomerType = core.Optional[customer.Type]{}
				} else {
					v.Add("customer_type", CodeNotEditable)
				}
			}
		case organization.CustomerPortalFieldDocumentLocale:
			text("document_locale", &in.DocumentLocale, cur.DocumentLocale)
		case organization.CustomerPortalFieldEmail:
			text("email", &in.Email, cur.Email)
		case organization.CustomerPortalFieldFirstname:
			text("firstname", &in.Firstname, cur.Firstname)
		case organization.CustomerPortalFieldLastname:
			text("lastname", &in.Lastname, cur.Lastname)
		case organization.CustomerPortalFieldLegalName:
			text("legal_name", &in.LegalName, cur.LegalName)
		case organization.CustomerPortalFieldName:
			text("name", &in.Name, cur.Name)
		case organization.CustomerPortalFieldTaxIdentificationNumber:
			text("tax_identification_number", &in.TaxIdentificationNumber, cur.TaxIdentificationNumber)
		case organization.CustomerPortalFieldAddressLine1:
			line("billing_address.line1", &in.BillingAddress.Line1, cur.BillingAddress.Line1, false)
		case organization.CustomerPortalFieldAddressLine2:
			line("billing_address.line2", &in.BillingAddress.Line2, cur.BillingAddress.Line2, false)
		case organization.CustomerPortalFieldCity:
			line("billing_address.city", &in.BillingAddress.City, cur.BillingAddress.City, false)
		case organization.CustomerPortalFieldCountry:
			line("billing_address.country", &in.BillingAddress.Country, cur.BillingAddress.Country, true)
		case organization.CustomerPortalFieldState:
			line("billing_address.state", &in.BillingAddress.State, cur.BillingAddress.State, false)
		case organization.CustomerPortalFieldZipcode:
			line("billing_address.zipcode", &in.BillingAddress.Zipcode, cur.BillingAddress.Zipcode, false)
		case organization.CustomerPortalFieldShippingAddress:
			a, s := in.ShippingAddress, cur.ShippingAddress
			changed := func(o core.Optional[string], stored string, upper bool) bool {
				return o.Set && !same(o.Value, stored, upper)
			}
			if changed(a.Line1, s.Line1, false) || changed(a.Line2, s.Line2, false) || changed(a.City, s.City, false) ||
				changed(a.State, s.State, false) || changed(a.Zipcode, s.Zipcode, false) || changed(a.Country, s.Country, true) {
				v.Add("shipping_address", CodeNotEditable)
			} else {
				in.ShippingAddress = Address{}
			}
		}
	}
	return v.Err()
}
