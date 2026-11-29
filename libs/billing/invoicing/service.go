package invoicing

import (
	"context"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/billing/creditnotes"
	"github.com/tanvoxyz/tanvo/libs/billing/deduct"
	"github.com/tanvoxyz/tanvo/libs/billing/fees"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// CreditInvoiceHandler reacts to the voiding of a credit invoice (a wallet
// purchase); libs/billing/wallets implements it.
type CreditInvoiceHandler interface {
	// HandleCreditInvoiceVoided fails the pending purchase of the voided
	// credit invoice id.
	HandleCreditInvoiceVoided(ctx context.Context, org core.OrganizationID, id core.InvoiceID) error
}

// PaymentURLGenerator makes the checkout link of an invoice at its
// customer's payment provider; libs/billing/payments implements it.
type PaymentURLGenerator interface {
	// InvoicePaymentURL returns the checkout link of invoice id.
	InvoicePaymentURL(ctx context.Context, org core.OrganizationID, id core.InvoiceID) (string, error)
}

// Service is the invoicing service.
type Service struct {
	d              *kernel.Deps
	fees           *fees.Service
	deduct         *deduct.Service
	creditNotes    *creditnotes.Service
	creditInvoices CreditInvoiceHandler
	statuses       StatusResolver
	// contractSegments resolves the in-advance segments of contracts;
	// nil bills no contract event in advance.
	contractSegments ContractSegments
	// paymentURLs makes invoice checkout links; nil fails
	// [Service.PaymentURL] with [ErrPaymentURLUnavailable].
	paymentURLs PaymentURLGenerator
	// x402PaymentURLs is the base of the x402 payment links of invoices
	// ("<api url>/x402/invoice_payments/"); "" renders none.
	x402PaymentURLs string
}

// New returns the service over the checked dependencies d, with its own
// fees, deduct and credit notes services.
func New(d *kernel.Deps) *Service {
	return &Service{d: d, fees: fees.New(d), deduct: deduct.New(d), creditNotes: creditnotes.New(d)}
}

// WithCreditNotes makes the service use cn (the engine's, wired with its
// wallet voider) for credit notes, and returns it.
func (s *Service) WithCreditNotes(cn *creditnotes.Service) *Service {
	s.creditNotes = cn
	return s
}

// WithPaymentURLs sets the generator of invoice checkout links, and
// returns the service.
func (s *Service) WithPaymentURLs(g PaymentURLGenerator) *Service {
	s.paymentURLs = g
	return s
}

// WithX402PaymentURLs renders the x402 payment link of an invoice with a
// payment token as apiURL + "/x402/invoice_payments/" + token, and
// returns the service.
//
// source: app/models/invoice.rb x402_payment_url
func (s *Service) WithX402PaymentURLs(apiURL string) *Service {
	s.x402PaymentURLs = ""
	if apiURL != "" {
		s.x402PaymentURLs = strings.TrimSuffix(apiURL, "/") + "/x402/invoice_payments/"
	}
	return s
}

// viewer returns a viewer of the invoices of org read through r.
func (s *Service) viewer(r port.Repos, org core.OrganizationID) *viewer {
	v := newViewer(r, org)
	v.x402PaymentURLs = s.x402PaymentURLs
	return v
}

// WithCreditInvoices sets the handler of voided credit invoices, and
// returns the service.
func (s *Service) WithCreditInvoices(h CreditInvoiceHandler) *Service {
	s.creditInvoices = h
	return s
}
