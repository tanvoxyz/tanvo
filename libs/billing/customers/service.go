package customers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/deduct"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/lifecycle"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/tax"
)

// Resource is the resource name of the not-found errors.
const Resource = "customer"

// Resource names of the related objects' not-found errors.
const (
	// ResourceBillingEntity names a missing billing entity.
	ResourceBillingEntity = "billing_entity"
	// ResourceIntegration names a missing integration.
	ResourceIntegration = "integration"
	// ResourceConnection names a missing customer connection.
	ResourceConnection = "connection"
)

// Field error codes of the customer service.
const (
	// CodeSkipSectionsAndSelectedIDs: invoice custom sections were
	// selected while skipping them (lago
	// manage_invoice_custom_sections_service.rb:52-54).
	CodeSkipSectionsAndSelectedIDs = "skip_sections_and_selected_ids_sent_together"
	// CodeNoLinkedPaymentProvider: a checkout URL was asked for a
	// customer without a payment connection
	// (generate_checkout_url_service.rb:16-18).
	CodeNoLinkedPaymentProvider = "no_linked_payment_provider"
)

// ErrCheckoutUnavailable is returned by [Service.CheckoutURL] once its
// checks pass when the service has no [CheckoutURLGenerator].
var ErrCheckoutUnavailable = errors.New("customers: no checkout URL generator is configured")

// Relations are the services the termination of a deleted customer's
// relations uses (lago Customers::TerminateRelationsService); a nil one
// makes [Service.TerminateRelations] fail.
type Relations struct {
	// Lifecycle terminates active subscriptions and cancels pending ones.
	Lifecycle *lifecycle.Service
	// Coupons terminates applied coupons.
	Coupons *deduct.Service
	// Wallets terminates wallets.
	Wallets *wallets.Service
}

// Service manages customers. It uses d.Tx, d.Clock, d.IDs and d.Webhooks.
type Service struct {
	d        *kernel.Deps
	rel      Relations
	checkout CheckoutURLGenerator
	// vies checks VAT numbers ([WithVIES]); viesInvoices finalizes the
	// invoices waiting for a check ([WithVIESInvoiceFinalizer]).
	vies         tax.VIESChecker
	viesInvoices VIESInvoiceFinalizer
	// gateways are the payment provider adapters ([WithPaymentProviders]).
	gateways port.PaymentProviders
}

// Option configures a [Service].
type Option func(*Service)

// WithCheckout generates the checkout URLs of payment connections.
func WithCheckout(g CheckoutURLGenerator) Option { return func(s *Service) { s.checkout = g } }

// WithPaymentProviders checks the method types of payment connections with
// their provider's adapter, which also gives a new connection its default
// types; without adapters, or for a vendor without one, any types are
// stored.
func WithPaymentProviders(p port.PaymentProviders) Option { return func(s *Service) { s.gateways = p } }

// New returns the service over d, terminating the relations of deleted
// customers with rel. It fails when a dependency the service uses is nil.
func New(d *kernel.Deps, rel Relations, opts ...Option) (*Service, error) {
	switch {
	case d == nil, d.Tx == nil:
		return nil, fmt.Errorf("%w: Tx", kernel.ErrMissingDependency)
	case d.Clock == nil:
		return nil, fmt.Errorf("%w: Clock", kernel.ErrMissingDependency)
	case d.IDs == nil:
		return nil, fmt.Errorf("%w: IDs", kernel.ErrMissingDependency)
	case d.Webhooks == nil:
		return nil, fmt.Errorf("%w: Webhooks", kernel.ErrMissingDependency)
	}
	s := &Service{d: d, rel: rel}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

// Address is the update of an address: only the set fields are assigned.
type Address struct {
	// Line1 is the first line.
	Line1 core.Optional[string]
	// Line2 is the second line.
	Line2 core.Optional[string]
	// City is the city.
	City core.Optional[string]
	// State is the state or region.
	State core.Optional[string]
	// Zipcode is the postal code.
	Zipcode core.Optional[string]
	// Country is the ISO 3166-1 alpha-2 code; it is upper-cased.
	Country core.Optional[string]
}

// Input is the attributes of a customer to create or update: only the set
// fields are assigned (lago assigns a parameter only when it is given,
// upsert_from_api_service.rb:53-81).
type Input struct {
	// ExternalID changes the external ID; only on update, and only while
	// the customer is editable.
	ExternalID core.Optional[string]
	// BillingEntity is the billing entity issuing the customer's
	// documents, by ID or code; a zero ref is the default entity.
	BillingEntity core.Optional[refs.Ref]
	// CustomerType is company or individual; "" clears it.
	CustomerType core.Optional[customer.Type]
	// AccountType is customer or partner; it changes only while the
	// customer is editable.
	AccountType core.Optional[customer.AccountType]
	// Name is the display name.
	Name core.Optional[*string]
	// Firstname is the first name.
	Firstname core.Optional[*string]
	// Lastname is the last name.
	Lastname core.Optional[*string]
	// LegalName is the legal name.
	LegalName core.Optional[*string]
	// LegalNumber is the registration number.
	LegalNumber core.Optional[*string]
	// TaxIdentificationNumber is the tax ID.
	TaxIdentificationNumber core.Optional[*string]
	// Email is the comma-separated email list; it is sanitized as stored.
	Email core.Optional[*string]
	// Phone is the phone number.
	Phone core.Optional[*string]
	// URL is the website.
	URL core.Optional[*string]
	// LogoURL is the logo URL.
	LogoURL core.Optional[*string]
	// BillingAddress updates the billing address.
	BillingAddress Address
	// ShippingAddress updates the shipping address.
	ShippingAddress Address
	// Currency is the default currency of the customer.
	Currency core.Optional[money.Currency]
	// Timezone is the time zone; nil inherits the billing entity's.
	Timezone core.Optional[*time.Location]
	// DocumentLocale is the documents' locale; nil inherits.
	DocumentLocale core.Optional[*string]
	// InvoiceGracePeriodDays is the grace period; nil inherits.
	InvoiceGracePeriodDays core.Optional[*int]
	// NetPaymentTermDays is the payment term; nil inherits.
	NetPaymentTermDays core.Optional[*int]
	// FinalizeZeroAmountInvoice says what happens to zero invoices.
	FinalizeZeroAmountInvoice core.Optional[customer.ZeroAmountFinalization]
	// IssuingDateAnchor anchors recurring invoices; "" inherits.
	IssuingDateAnchor core.Optional[core.IssuingDateAnchor]
	// IssuingDateAdjustment adjusts recurring invoices; "" inherits.
	IssuingDateAdjustment core.Optional[core.IssuingDateAdjustment]
	// SkipInvoiceCustomSections prints no invoice custom section.
	SkipInvoiceCustomSections core.Optional[bool]
	// InvoiceCustomSections select the sections printed, by ID or code;
	// empty falls back to the billing entity's.
	InvoiceCustomSections core.Optional[[]refs.Ref]
	// AppliedDunningCampaign is the customer's dunning campaign; a zero
	// ref falls back to the billing entity's.
	AppliedDunningCampaign core.Optional[refs.Ref]
	// ExcludeFromDunningCampaign excludes the customer from dunning.
	ExcludeFromDunningCampaign core.Optional[bool]
	// Taxes replace the customer's taxes, by ID or code.
	Taxes core.Optional[[]refs.Ref]
	// Metadata replaces the metadata list.
	Metadata core.Optional[core.Metadata]
	// X402AgentAddress is the x402 agent address (parity §1.36); it is
	// set on creation only: a different value on an update is
	// value_is_immutable.
	X402AgentAddress core.Optional[*string]

	// portal marks the customer portal's updates: no customer webhook is
	// sent, the locked fields are refused ([checkPortalLocked]) and the
	// changed free text values are checked ([checkPortalCharacters]).
	portal bool
}

// Create creates the customer externalID in org with the set attributes
// of in. An external ID used by a live customer is external_id
// value_already_exist.
//
// Lago's POST creates or updates (find_or_initialize_by external_id,
// upsert_from_api_service.rb:21); Tanvo's create only creates, and
// [Service.Upsert] carries the upsert.
//
// source: app/services/customers/upsert_from_api_service.rb:15-176
func (s *Service) Create(ctx context.Context, org core.OrganizationID, externalID string, in Input) (*customer.Customer, error) {
	var out *customer.Customer
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if _, err := r.Customers.GetByExternalID(ctx, org, strings.TrimSpace(externalID)); err == nil {
			return fieldError("external_id", core.CodeAlreadyExists)
		} else if !errors.Is(err, core.ErrNotFound) {
			return fmt.Errorf("find customer %q: %w", externalID, err)
		}
		c, err := s.write(ctx, r, org, nil, externalID, in, false)
		out = c
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("create customer: %w", err)
	}
	return out, nil
}

// Upsert updates the live customer externalID of org with in, or creates
// it when there is none, and reports whether it created it.
//
// source: app/services/customers/upsert_from_api_service.rb:15-176
func (s *Service) Upsert(ctx context.Context, org core.OrganizationID, externalID string, in Input) (*customer.Customer, bool, error) {
	var (
		out     *customer.Customer
		created bool
	)
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cur, err := r.Customers.GetByExternalID(ctx, org, strings.TrimSpace(externalID))
		switch {
		case errors.Is(err, core.ErrNotFound):
			cur, created = nil, true
		case err != nil:
			return fmt.Errorf("find customer %q: %w", externalID, err)
		}
		// The upsert logs its update without the changes
		// (upsert_from_api_service.rb:161).
		c, err := s.write(ctx, r, org, cur, externalID, in, false)
		out = c
		return err
	})
	if err != nil {
		return nil, false, fmt.Errorf("upsert customer: %w", err)
	}
	return out, created, nil
}

// Update changes the live customer id of org with the set attributes of
// in, carrying the changes over its draft invoices:
//
//   - a new payment term moves their payment due date when the applicable
//     term changes (update_invoice_payment_due_date_service.rb:14-27);
//   - a new issuing date anchor, adjustment or grace period moves their
//     issuing, expected finalization and payment due dates, then queues
//     the finalization of those now due
//     (update_invoice_issuing_date_settings_service.rb:18-35);
//   - new taxes flag them for refresh (apply_taxes_service.rb:27).
//
// external_id and account_type change only while the customer is
// editable; otherwise the change is ignored, as lago does
// (update_service.rb:103-109).
//
// source: app/services/customers/update_service.rb:21-196
func (s *Service) Update(ctx context.Context, org core.OrganizationID, id core.CustomerID, in Input) (*customer.Customer, error) {
	var out *customer.Customer
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cur, err := r.Customers.Get(ctx, org, id)
		if err != nil {
			return notFound(err)
		}
		if cur.Deleted() {
			return core.NotFound(Resource)
		}
		if in.portal {
			o, err := r.Organizations.Get(ctx, org)
			if err != nil {
				return fmt.Errorf("get organization: %w", err)
			}
			if err := checkPortalLocked(cur, &in, o.CustomerPortalLockedFields); err != nil {
				return err
			}
			if err := checkPortalCharacters(cur, in); err != nil {
				return err
			}
		}
		c, err := s.write(ctx, r, org, cur, cur.ExternalID, in, true)
		out = c
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("update customer %s: %w", id, err)
	}
	return out, nil
}

// UpdateFromPortal changes the live customer id of org from its customer
// portal: only the customer type, the names, the tax identification
// number, the email, the document locale and the addresses of in are
// assigned. The EU taxes follow the tax identification number and the
// billing address as on [Service.Update], flagging the draft invoices for
// refresh when they change, but no webhook is sent. A change to a field
// the organization locked is refused ([CodeNotEditable]), before a changed
// free text value holding a control, format or separator character
// ([CodeInvalidCharacters]).
//
// source: app/services/customer_portal/customer_update_service.rb:14-74
func (s *Service) UpdateFromPortal(ctx context.Context, org core.OrganizationID, id core.CustomerID, in Input) (*customer.Customer, error) {
	return s.Update(ctx, org, id, Input{
		CustomerType:            in.CustomerType,
		Name:                    in.Name,
		Firstname:               in.Firstname,
		Lastname:                in.Lastname,
		LegalName:               in.LegalName,
		TaxIdentificationNumber: in.TaxIdentificationNumber,
		Email:                   in.Email,
		DocumentLocale:          in.DocumentLocale,
		BillingAddress:          in.BillingAddress,
		ShippingAddress:         in.ShippingAddress,
		portal:                  true,
	})
}

// Get returns the customer id of org, deleted or not.
func (s *Service) Get(ctx context.Context, org core.OrganizationID, id core.CustomerID) (*customer.Customer, error) {
	return read(ctx, s.d, func(ctx context.Context, r port.Repos) (*customer.Customer, error) {
		c, err := r.Customers.Get(ctx, org, id)
		return c, notFound(err)
	})
}

// GetByExternalID returns the live customer with externalID (lago finds
// customers by external ID among the kept ones,
// customers_controller.rb:96-99).
func (s *Service) GetByExternalID(ctx context.Context, org core.OrganizationID, externalID string) (*customer.Customer, error) {
	return read(ctx, s.d, func(ctx context.Context, r port.Repos) (*customer.Customer, error) {
		c, err := r.Customers.GetByExternalID(ctx, org, externalID)
		return c, notFound(err)
	})
}

// List returns a page of the organization's customers matching f, in the
// order f.Order (the API lists newest first, lago CustomersQuery).
//
// source: app/queries/customers_query.rb:4-38
func (s *Service) List(ctx context.Context, org core.OrganizationID, f customer.Filter, page core.PageRequest) (core.Page[*customer.Customer], error) {
	return read(ctx, s.d, func(ctx context.Context, r port.Repos) (core.Page[*customer.Customer], error) {
		return r.Customers.List(ctx, org, f, page)
	})
}

// Taxes returns the taxes applied to c, in its order.
func (s *Service) Taxes(ctx context.Context, c *customer.Customer) ([]string, error) {
	return read(ctx, s.d, func(ctx context.Context, r port.Repos) ([]string, error) {
		return taxCodes(ctx, r, c)
	})
}

// Delete deletes the live customer id of org: it is archived at once and
// a job terminates its relations ([Service.TerminateRelations]). Lago
// sends no webhook (destroy_service.rb records an activity log only).
//
// source: app/services/customers/destroy_service.rb:18-28
func (s *Service) Delete(ctx context.Context, org core.OrganizationID, id core.CustomerID) (*customer.Customer, error) {
	var out *customer.Customer
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		c, err := r.Customers.Get(ctx, org, id)
		if err != nil {
			return notFound(err)
		}
		if c.Deleted() {
			return core.NotFound(Resource)
		}
		if err := c.Archive(s.d.Now()); err != nil {
			return err
		}
		if err := r.Customers.Update(ctx, c); err != nil {
			return fmt.Errorf("archive customer: %w", err)
		}
		args := TerminateRelationsArgs{CustomerID: c.ID}
		if err := kernel.Enqueue(ctx, r, org, JobTerminateRelations, args, "customer:"+c.ID.String(), time.Time{}); err != nil {
			return err
		}
		out = c
		return s.logActivity(ctx, r, auditlog.ActivityCustomerDeleted, nil, c)
	})
	if err != nil {
		return nil, fmt.Errorf("delete customer %s: %w", id, err)
	}
	return out, nil
}

// write assigns in over cur (nil creates the customer externalID) and
// stores it with its side effects. The activity log of an update records
// the changed attributes when changes is set.
func (s *Service) write(ctx context.Context, r port.Repos, org core.OrganizationID, cur *customer.Customer, externalID string, in Input, changes bool) (*customer.Customer, error) {
	if in.SkipInvoiceCustomSections.Set && in.SkipInvoiceCustomSections.Value && in.InvoiceCustomSections.Set {
		return nil, fieldError("invoice_custom_sections", CodeSkipSectionsAndSelectedIDs)
	}
	var before map[string]any
	if cur != nil && changes {
		var err error
		if before, err = auditlog.ObjectOf(cur); err != nil {
			return nil, err
		}
	}
	now := s.d.Now()
	created := cur == nil
	var c *customer.Customer
	var prev customer.Customer
	if created {
		be, err := s.billingEntity(ctx, r, org, in.BillingEntity.Value)
		if err != nil {
			return nil, err
		}
		c = customer.New(org, core.NewID[core.CustomerID](s.d.IDs), externalID, be.ID, now)
		if err := assignSequence(ctx, r, c); err != nil {
			return nil, err
		}
		prev = *c
	} else {
		prev = clone(cur)
		c = cur
		if in.BillingEntity.Set {
			be, err := s.billingEntity(ctx, r, org, in.BillingEntity.Value)
			if err != nil {
				return nil, err
			}
			c.BillingEntityID = be.ID
		}
		if in.ExternalID.Apply(&c.ExternalID) {
			c.ExternalID = strings.TrimSpace(c.ExternalID)
		}
	}
	assign(c, in)
	if err := assignX402AgentAddress(ctx, r, c, in, created); err != nil {
		return nil, err
	}
	if !created && (c.ExternalID != prev.ExternalID || c.AccountType != prev.AccountType) {
		docs, err := documents(ctx, r, c)
		if err != nil {
			return nil, err
		}
		customer.KeepLocked(&prev, c, docs)
	}
	if err := s.dunning(ctx, r, c, &prev, in, created); err != nil {
		return nil, err
	}
	if in.Metadata.Set {
		c.Metadata = metadata(in.Metadata.Value)
	}
	var v core.Validator
	v.Merge("", c.Validate())
	if err := v.Err(); err != nil {
		return nil, err
	}
	if err := s.sections(ctx, r, c, in); err != nil {
		return nil, err
	}
	taxesChanged, vies, err := s.taxes(ctx, r, c, &prev, in, created)
	if err != nil {
		return nil, err
	}
	c.UpdatedAt = now
	if created {
		if err := r.Customers.Create(ctx, c); err != nil {
			return nil, externalIDConflict(err)
		}
	} else {
		if err := s.updateDrafts(ctx, r, &prev, c, in, taxesChanged); err != nil {
			return nil, err
		}
		if err := r.Customers.Update(ctx, c); err != nil {
			return nil, externalIDConflict(err)
		}
		// A changed address may resolve the tax provider's failure that
		// stopped the wallet refresh (update_service.rb:154,
		// upsert_from_api_service.rb:100); the portal keeps it
		// (customer_portal/customer_update_service.rb).
		if !in.portal && (c.BillingAddress != prev.BillingAddress || c.ShippingAddress != prev.ShippingAddress) {
			if err := r.CustomerErrorDetails.DeleteByCustomer(ctx, org, c.ID, customer.ErrorCodeTaxError); err != nil {
				return nil, fmt.Errorf("delete tax errors of customer %s: %w", c.ID, err)
			}
		}
	}
	if err := s.applyVIES(ctx, r, c, vies); err != nil {
		return nil, err
	}
	if !created {
		if err := pushToProviders(ctx, r, c); err != nil {
			return nil, err
		}
	}
	// The customer portal's updates push nothing
	// (customer_portal/customer_update_service.rb).
	if !created && !in.portal {
		if err := pushToIntegrations(ctx, r, c); err != nil {
			return nil, err
		}
	}
	if in.portal {
		return c, nil
	}
	t, a := webhook.EventTypeCustomerUpdated, auditlog.ActivityCustomerUpdated
	if created {
		t, a = webhook.EventTypeCustomerCreated, auditlog.ActivityCustomerCreated
	}
	if err := s.logActivity(ctx, r, a, before, c); err != nil {
		return nil, err
	}
	if err := kernel.Emit(ctx, s.d, org, t, Resource, c.ID.UUID(), c); err != nil {
		return nil, err
	}
	return c, nil
}

// assign sets the plain attributes of in on c, sanitized as lago's model
// stores them: null bytes are removed, blank address fields cleared, the
// email list sanitized and countries upper-cased (customer.rb:197-204).
//
// source: app/services/customers/upsert_from_api_service.rb:53-87
func assign(c *customer.Customer, in Input) {
	for _, f := range []struct {
		in  core.Optional[*string]
		dst **string
	}{
		{in.Name, &c.Name},
		{in.Firstname, &c.Firstname},
		{in.Lastname, &c.Lastname},
		{in.LegalName, &c.LegalName},
		{in.LegalNumber, &c.LegalNumber},
		{in.TaxIdentificationNumber, &c.TaxIdentificationNumber},
		{in.Phone, &c.Phone},
		{in.URL, &c.URL},
		{in.LogoURL, &c.LogoURL},
	} {
		if f.in.Apply(f.dst) && *f.dst != nil {
			*f.dst = new(stripNull(**f.dst))
		}
	}
	if in.Email.Apply(&c.Email) && c.Email != nil {
		c.Email = new(sanitizeEmail(*c.Email))
	}
	in.CustomerType.Apply(&c.CustomerType)
	in.AccountType.Apply(&c.AccountType)
	c.BillingAddress = assignAddress(c.BillingAddress, in.BillingAddress)
	c.ShippingAddress = assignAddress(c.ShippingAddress, in.ShippingAddress)
	in.Currency.Apply(&c.Currency)
	in.Timezone.Apply(&c.Timezone)
	in.DocumentLocale.Apply(&c.DocumentLocale)
	in.InvoiceGracePeriodDays.Apply(&c.InvoiceGracePeriodDays)
	in.NetPaymentTermDays.Apply(&c.NetPaymentTermDays)
	in.FinalizeZeroAmountInvoice.Apply(&c.FinalizeZeroAmountInvoice)
	in.IssuingDateAnchor.Apply(&c.IssuingDateAnchor)
	in.IssuingDateAdjustment.Apply(&c.IssuingDateAdjustment)
}

func assignAddress(a core.Address, in Address) core.Address {
	in.Line1.Apply(&a.Line1)
	in.Line2.Apply(&a.Line2)
	in.City.Apply(&a.City)
	in.State.Apply(&a.State)
	in.Zipcode.Apply(&a.Zipcode)
	if in.Country.Apply(&a.Country) {
		a.Country = strings.ToUpper(a.Country)
	}
	for _, p := range []*string{&a.Line1, &a.Line2, &a.City, &a.State, &a.Zipcode, &a.Country} {
		*p = stripNull(*p)
	}
	return a.Normalize()
}

// stripNull removes the null bytes of s.
func stripNull(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// sanitizeEmail removes the null bytes of an email list and sanitizes it
// as lago's EmailSanitizer does.
func sanitizeEmail(s string) string { return payment.SanitizeEmail(stripNull(s)) }

// metadata returns the list m with display_in_invoice as given (lago
// defaults it to false, metadata/update_service.rb:40).
func metadata(m core.Metadata) core.Metadata {
	if len(m) == 0 {
		return nil
	}
	return slices.Clone(m)
}

// dunning applies the dunning settings of in: a campaign stops the
// exclusion, an exclusion clears the campaign, a partner is always
// excluded, and a change resets the dunning attempts.
//
// source: app/services/customers/update_service.rb:111-136
func (s *Service) dunning(ctx context.Context, r port.Repos, c, prev *customer.Customer, in Input, created bool) error {
	if in.AppliedDunningCampaign.Set {
		c.AppliedDunningCampaignID = core.DunningCampaignID{}
		if !in.AppliedDunningCampaign.Value.IsZero() {
			dc, err := dunningCampaigns(r, c.OrganizationID).One(ctx, in.AppliedDunningCampaign.Value)
			if err != nil {
				return err
			}
			c.AppliedDunningCampaignID = dc.ID
		}
		c.ExcludeFromDunningCampaign = false
	}
	if in.ExcludeFromDunningCampaign.Apply(&c.ExcludeFromDunningCampaign) && c.ExcludeFromDunningCampaign {
		c.AppliedDunningCampaignID = core.DunningCampaignID{}
	}
	if c.SelfBilled() {
		c.ExcludeFromDunningCampaign = true
		c.AppliedDunningCampaignID = core.DunningCampaignID{}
	}
	if !created && (c.AppliedDunningCampaignID != prev.AppliedDunningCampaignID || c.ExcludeFromDunningCampaign != prev.ExcludeFromDunningCampaign) {
		// customer.rb reset_dunning_campaign!
		c.DunningCampaignAttempts = map[string]int{}
		c.LastDunningCampaignAttemptAt = nil
	}
	return nil
}

// sections applies the invoice custom section settings of in: skipping
// clears the selection, a selection stops skipping. Unknown sections are
// ignored, as lago selects them with a where (:66-69).
//
// source: app/services/customers/manage_invoice_custom_sections_service.rb:16-37
func (s *Service) sections(ctx context.Context, r port.Repos, c *customer.Customer, in Input) error {
	if in.SkipInvoiceCustomSections.Set {
		if in.SkipInvoiceCustomSections.Value {
			c.InvoiceCustomSectionIDs = nil
		}
		c.SkipInvoiceCustomSections = in.SkipInvoiceCustomSections.Value
	}
	if !in.InvoiceCustomSections.Set {
		return nil
	}
	c.SkipInvoiceCustomSections = false
	var ids []core.InvoiceCustomSectionID
	f := sectionsFinder(r, c.OrganizationID)
	for _, ref := range in.InvoiceCustomSections.Value {
		sec, err := f.One(ctx, ref)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if !slices.Contains(ids, sec.ID) {
			ids = append(ids, sec.ID)
		}
	}
	c.InvoiceCustomSectionIDs = ids
	return nil
}

func read[T any](ctx context.Context, d *kernel.Deps, fn func(context.Context, port.Repos) (T, error)) (T, error) {
	var out T
	err := d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		v, err := fn(ctx, r)
		out = v
		return err
	})
	return out, err
}

// clone returns a copy of c whose slices and maps are its own.
func clone(c *customer.Customer) customer.Customer {
	out := *c
	out.TaxIDs = slices.Clone(c.TaxIDs)
	out.InvoiceCustomSectionIDs = slices.Clone(c.InvoiceCustomSectionIDs)
	out.Metadata = slices.Clone(c.Metadata)
	return out
}

func notFound(err error) error {
	if errors.Is(err, core.ErrNotFound) {
		return core.NotFound(Resource)
	}
	return err
}

// assignX402AgentAddress sets the x402 agent address of a new customer,
// normalized, and refuses it when a live customer of the organization
// holds it; the address of an existing customer never changes
// (customer.rb:60, :184).
func assignX402AgentAddress(ctx context.Context, r port.Repos, c *customer.Customer, in Input, created bool) error {
	if !in.X402AgentAddress.Set {
		return nil
	}
	if !created {
		cur, next := c.X402AgentAddress, in.X402AgentAddress.Value
		if next != nil {
			next = new(x402.NormalizeAgentAddress(*next))
		}
		if (cur == nil) != (next == nil) || (cur != nil && *cur != *next) {
			return fieldError("x402_agent_address", core.CodeImmutable)
		}
		return nil
	}
	c.X402AgentAddress = in.X402AgentAddress.Value
	c.NormalizeX402AgentAddress()
	if c.X402AgentAddress == nil || !x402.ValidAgentAddress(*c.X402AgentAddress) {
		return nil
	}
	switch _, err := r.Customers.GetByX402AgentAddress(ctx, c.OrganizationID, *c.X402AgentAddress); {
	case err == nil:
		return fieldError("x402_agent_address", core.CodeAlreadyExists)
	case !errors.Is(err, core.ErrNotFound):
		return fmt.Errorf("find customer by x402 agent address: %w", err)
	}
	return nil
}

// externalIDConflict turns a uniqueness violation into external_id
// value_already_exist (upsert_from_api_service.rb:173-174).
func externalIDConflict(err error) error {
	if errors.Is(err, core.ErrConflict) {
		return fieldError("external_id", core.CodeAlreadyExists)
	}
	return fmt.Errorf("store customer: %w", err)
}

func fieldError(field, code string) error {
	return &core.ValidationError{Errors: []core.FieldError{{Field: field, Code: code}}}
}

// assignSequence numbers a new customer within its organization and sets
// its slug from the organization's document number prefix
// (customer.rb:140-141, :424-430).
func assignSequence(ctx context.Context, r port.Repos, c *customer.Customer) error {
	o, err := r.Organizations.Get(ctx, c.OrganizationID)
	if err != nil {
		return fmt.Errorf("load organization: %w", err)
	}
	seq, err := r.Sequences.Next(ctx, c.OrganizationID, port.SequenceKey{Name: port.SequenceCustomer})
	if err != nil {
		return fmt.Errorf("next customer sequence: %w", err)
	}
	c.AssignSequence(seq, o.DocumentNumberPrefix)
	return nil
}

// logActivity records the activity log of c, whose attributes before an
// update are before (lago activity_loggable of create_service.rb:15,
// update_service.rb:17 and destroy_service.rb:13, and
// upsert_from_api_service.rb:158-161).
func (s *Service) logActivity(ctx context.Context, r port.Repos, t auditlog.ActivityType, before map[string]any, c *customer.Customer) error {
	return s.d.LogChange(ctx, r, kernel.Change{
		Type: t, OrganizationID: c.OrganizationID, ResourceType: auditlog.ResourceCustomer, ResourceID: c.ID.UUID(),
		Object: c, Before: before, ExternalCustomerID: c.ExternalID,
	})
}

// pushToProviders enqueues the push of an updated customer to its
// payment connection in effect (lago Customer#provider_customer, the
// connection of its payment provider).
//
// source: app/services/customers/upsert_from_api_service.rb:281-296
// source: app/services/payment_provider_customers/update_service.rb:15-18
func pushToProviders(ctx context.Context, r port.Repos, c *customer.Customer) error {
	pcs, err := r.PaymentProviderCustomers.ListByCustomer(ctx, c.OrganizationID, c.ID)
	if err != nil {
		return fmt.Errorf("list payment connections: %w", err)
	}
	if pc := payment.DefaultProviderCustomer(pcs); pc != nil {
		return kernel.EnqueueCustomerPush(ctx, r, pc)
	}
	return nil
}

// pushToIntegrations enqueues the update of an updated customer's record at
// each provider it is linked to with an external ID (Anrok and Salesforce
// keep none). Lago updates them whenever an update carries the customer's
// integration customers, which its dashboard always sends; Tanvo's
// connections are their own resource, so every update pushes.
//
// source: app/services/customers/update_service.rb:210-214,
// app/services/integration_customers/update_service.rb:10-31
func pushToIntegrations(ctx context.Context, r port.Repos, c *customer.Customer) error {
	links, err := r.IntegrationCustomers.ListByCustomer(ctx, c.OrganizationID, c.ID, "")
	if err != nil {
		return fmt.Errorf("list integration connections: %w", err)
	}
	for _, ic := range links {
		integ, err := r.Integrations.Get(ctx, c.OrganizationID, ic.IntegrationID)
		if err != nil {
			return fmt.Errorf("load integration %s: %w", ic.IntegrationID, err)
		}
		if err := kernel.EnqueueContactSync(ctx, r, c, integ, ic, false); err != nil {
			return err
		}
	}
	return nil
}
