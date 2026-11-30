package customers

import (
	"unicode"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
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
