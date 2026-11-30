package organization

import (
	"github.com/tanvoxyz/tanvo/libs/core"
)

// AuthenticationMethod is a way members of an organization may sign in (domain §4.1).
type AuthenticationMethod string

// AuthenticationMethod values.
const (
	// AuthenticationMethodEmailPassword is "email_password": email and password.
	AuthenticationMethodEmailPassword AuthenticationMethod = "email_password"
	// AuthenticationMethodGoogleOAuth is "google_oauth": Google OpenID Connect.
	AuthenticationMethodGoogleOAuth AuthenticationMethod = "google_oauth"
	// AuthenticationMethodOkta is "okta": Okta single sign-on.
	AuthenticationMethodOkta AuthenticationMethod = "okta"
	// AuthenticationMethodEntraID is "entra_id": Microsoft Entra ID single sign-on.
	AuthenticationMethodEntraID AuthenticationMethod = "entra_id"
	// AuthenticationMethodOIDC is "oidc": a generic OpenID Connect
	// provider, through an organization's SSO connection (Tanvo extension).
	AuthenticationMethodOIDC AuthenticationMethod = "oidc"
)

// AuthenticationMethodValues returns every AuthenticationMethod, in declaration order.
func AuthenticationMethodValues() []AuthenticationMethod {
	return []AuthenticationMethod{AuthenticationMethodEmailPassword, AuthenticationMethodGoogleOAuth, AuthenticationMethodOkta, AuthenticationMethodEntraID, AuthenticationMethodOIDC}
}

// Valid reports whether v is one of the declared AuthenticationMethod values.
func (v AuthenticationMethod) Valid() bool {
	switch v {
	case AuthenticationMethodEmailPassword, AuthenticationMethodGoogleOAuth, AuthenticationMethodOkta, AuthenticationMethodEntraID, AuthenticationMethodOIDC:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v AuthenticationMethod) String() string { return string(v) }

// ParseAuthenticationMethod parses the stored form s, failing with [core.ErrInvalidValue]
// for anything but a declared value.
func ParseAuthenticationMethod(s string) (AuthenticationMethod, error) {
	if v := AuthenticationMethod(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("organization.AuthenticationMethod", s)
}

// MarshalText implements encoding.TextMarshaler.
func (v AuthenticationMethod) MarshalText() ([]byte, error) { return []byte(v), nil }

// UnmarshalText implements encoding.TextUnmarshaler. An empty text decodes
// to the zero value (an unset optional enumeration).
func (v *AuthenticationMethod) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*v = ""
		return nil
	}
	p, err := ParseAuthenticationMethod(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}

// DocumentNumbering is the numbering scheme of a billing entity's invoices (domain §22.11).
type DocumentNumbering string

// DocumentNumbering values.
const (
	// DocumentNumberingPerCustomer is "per_customer": one sequence per customer.
	DocumentNumberingPerCustomer DocumentNumbering = "per_customer"
	// DocumentNumberingPerBillingEntity is "per_billing_entity": one sequence per billing entity.
	DocumentNumberingPerBillingEntity DocumentNumbering = "per_billing_entity"
)

// DocumentNumberingValues returns every DocumentNumbering, in declaration order.
func DocumentNumberingValues() []DocumentNumbering {
	return []DocumentNumbering{DocumentNumberingPerCustomer, DocumentNumberingPerBillingEntity}
}

// Valid reports whether v is one of the declared DocumentNumbering values.
func (v DocumentNumbering) Valid() bool {
	switch v {
	case DocumentNumberingPerCustomer, DocumentNumberingPerBillingEntity:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v DocumentNumbering) String() string { return string(v) }

// ParseDocumentNumbering parses the stored form s, failing with [core.ErrInvalidValue]
// for anything but a declared value.
func ParseDocumentNumbering(s string) (DocumentNumbering, error) {
	if v := DocumentNumbering(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("organization.DocumentNumbering", s)
}

// MarshalText implements encoding.TextMarshaler.
func (v DocumentNumbering) MarshalText() ([]byte, error) { return []byte(v), nil }

// UnmarshalText implements encoding.TextUnmarshaler. An empty text decodes
// to the zero value (an unset optional enumeration).
func (v *DocumentNumbering) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*v = ""
		return nil
	}
	p, err := ParseDocumentNumbering(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}

// EmailSetting is a document email a billing entity sends (domain §4.2).
type EmailSetting string

// EmailSetting values.
const (
	// EmailSettingInvoiceFinalized is "invoice.finalized": email finalized invoices.
	EmailSettingInvoiceFinalized EmailSetting = "invoice.finalized"
	// EmailSettingCreditNoteCreated is "credit_note.created": email created credit notes.
	EmailSettingCreditNoteCreated EmailSetting = "credit_note.created"
	// EmailSettingPaymentReceiptCreated is "payment_receipt.created": email payment receipts.
	EmailSettingPaymentReceiptCreated EmailSetting = "payment_receipt.created"
)

// EmailSettingValues returns every EmailSetting, in declaration order.
func EmailSettingValues() []EmailSetting {
	return []EmailSetting{EmailSettingInvoiceFinalized, EmailSettingCreditNoteCreated, EmailSettingPaymentReceiptCreated}
}

// Valid reports whether v is one of the declared EmailSetting values.
func (v EmailSetting) Valid() bool {
	switch v {
	case EmailSettingInvoiceFinalized, EmailSettingCreditNoteCreated, EmailSettingPaymentReceiptCreated:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v EmailSetting) String() string { return string(v) }

// ParseEmailSetting parses the stored form s, failing with [core.ErrInvalidValue]
// for anything but a declared value.
func ParseEmailSetting(s string) (EmailSetting, error) {
	if v := EmailSetting(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("organization.EmailSetting", s)
}

// MarshalText implements encoding.TextMarshaler.
func (v EmailSetting) MarshalText() ([]byte, error) { return []byte(v), nil }

// UnmarshalText implements encoding.TextUnmarshaler. An empty text decodes
// to the zero value (an unset optional enumeration).
func (v *EmailSetting) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*v = ""
		return nil
	}
	p, err := ParseEmailSetting(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}

// EInvoicingCountry is a country whose e-invoicing format Tanvo produces (domain §11.8).
type EInvoicingCountry string

// EInvoicingCountry values.
const (
	// EInvoicingCountryFR is "FR": France (Factur-X).
	EInvoicingCountryFR EInvoicingCountry = "FR"
	// EInvoicingCountryDE is "DE": Germany (ZUGFeRD).
	EInvoicingCountryDE EInvoicingCountry = "DE"
)

// EInvoicingCountryValues returns every EInvoicingCountry, in declaration order.
func EInvoicingCountryValues() []EInvoicingCountry {
	return []EInvoicingCountry{EInvoicingCountryFR, EInvoicingCountryDE}
}

// Valid reports whether v is one of the declared EInvoicingCountry values.
func (v EInvoicingCountry) Valid() bool {
	switch v {
	case EInvoicingCountryFR, EInvoicingCountryDE:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v EInvoicingCountry) String() string { return string(v) }

// ParseEInvoicingCountry parses the stored form s, failing with [core.ErrInvalidValue]
// for anything but a declared value.
func ParseEInvoicingCountry(s string) (EInvoicingCountry, error) {
	if v := EInvoicingCountry(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("organization.EInvoicingCountry", s)
}

// MarshalText implements encoding.TextMarshaler.
func (v EInvoicingCountry) MarshalText() ([]byte, error) { return []byte(v), nil }

// UnmarshalText implements encoding.TextUnmarshaler. An empty text decodes
// to the zero value (an unset optional enumeration).
func (v *EInvoicingCountry) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*v = ""
		return nil
	}
	p, err := ParseEInvoicingCountry(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}

// CustomerPortalField is a customer field the customer portal can change
// (domain §4.1; lago Organization::CUSTOMER_PORTAL_FIELDS, v1.57.0).
type CustomerPortalField string

// CustomerPortalField values.
const (
	// CustomerPortalFieldCustomerType is "customer_type": the customer type.
	CustomerPortalFieldCustomerType CustomerPortalField = "customer_type"
	// CustomerPortalFieldDocumentLocale is "document_locale": the document language.
	CustomerPortalFieldDocumentLocale CustomerPortalField = "document_locale"
	// CustomerPortalFieldEmail is "email": the email addresses.
	CustomerPortalFieldEmail CustomerPortalField = "email"
	// CustomerPortalFieldFirstname is "firstname": the first name.
	CustomerPortalFieldFirstname CustomerPortalField = "firstname"
	// CustomerPortalFieldLastname is "lastname": the last name.
	CustomerPortalFieldLastname CustomerPortalField = "lastname"
	// CustomerPortalFieldLegalName is "legal_name": the legal name.
	CustomerPortalFieldLegalName CustomerPortalField = "legal_name"
	// CustomerPortalFieldName is "name": the name.
	CustomerPortalFieldName CustomerPortalField = "name"
	// CustomerPortalFieldTaxIdentificationNumber is "tax_identification_number": the tax identification number.
	CustomerPortalFieldTaxIdentificationNumber CustomerPortalField = "tax_identification_number"
	// CustomerPortalFieldAddressLine1 is "address_line1": the first billing address line.
	CustomerPortalFieldAddressLine1 CustomerPortalField = "address_line1"
	// CustomerPortalFieldAddressLine2 is "address_line2": the second billing address line.
	CustomerPortalFieldAddressLine2 CustomerPortalField = "address_line2"
	// CustomerPortalFieldCity is "city": the billing city.
	CustomerPortalFieldCity CustomerPortalField = "city"
	// CustomerPortalFieldCountry is "country": the billing country.
	CustomerPortalFieldCountry CustomerPortalField = "country"
	// CustomerPortalFieldState is "state": the billing state.
	CustomerPortalFieldState CustomerPortalField = "state"
	// CustomerPortalFieldZipcode is "zipcode": the billing zip code.
	CustomerPortalFieldZipcode CustomerPortalField = "zipcode"
	// CustomerPortalFieldShippingAddress is "shipping_address": the whole shipping address.
	CustomerPortalFieldShippingAddress CustomerPortalField = "shipping_address"
)

// CustomerPortalFieldValues returns every CustomerPortalField, in declaration order.
func CustomerPortalFieldValues() []CustomerPortalField {
	return []CustomerPortalField{CustomerPortalFieldCustomerType, CustomerPortalFieldDocumentLocale, CustomerPortalFieldEmail, CustomerPortalFieldFirstname, CustomerPortalFieldLastname, CustomerPortalFieldLegalName, CustomerPortalFieldName, CustomerPortalFieldTaxIdentificationNumber, CustomerPortalFieldAddressLine1, CustomerPortalFieldAddressLine2, CustomerPortalFieldCity, CustomerPortalFieldCountry, CustomerPortalFieldState, CustomerPortalFieldZipcode, CustomerPortalFieldShippingAddress}
}

// Valid reports whether v is one of the declared CustomerPortalField values.
func (v CustomerPortalField) Valid() bool {
	switch v {
	case CustomerPortalFieldCustomerType, CustomerPortalFieldDocumentLocale, CustomerPortalFieldEmail, CustomerPortalFieldFirstname, CustomerPortalFieldLastname, CustomerPortalFieldLegalName, CustomerPortalFieldName, CustomerPortalFieldTaxIdentificationNumber, CustomerPortalFieldAddressLine1, CustomerPortalFieldAddressLine2, CustomerPortalFieldCity, CustomerPortalFieldCountry, CustomerPortalFieldState, CustomerPortalFieldZipcode, CustomerPortalFieldShippingAddress:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v CustomerPortalField) String() string { return string(v) }

// ParseCustomerPortalField parses the stored form s, failing with [core.ErrInvalidValue]
// for anything but a declared value.
func ParseCustomerPortalField(s string) (CustomerPortalField, error) {
	if v := CustomerPortalField(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("organization.CustomerPortalField", s)
}

// MarshalText implements encoding.TextMarshaler.
func (v CustomerPortalField) MarshalText() ([]byte, error) { return []byte(v), nil }

// UnmarshalText implements encoding.TextUnmarshaler. An empty text decodes
// to the zero value (an unset optional enumeration).
func (v *CustomerPortalField) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*v = ""
		return nil
	}
	p, err := ParseCustomerPortalField(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}
