package invoice

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// Filter narrows [Repository.List] (the invoice list of the API); zero
// fields do not filter, except that only the [ListedStatuses] are listed
// unless IncludeUnlisted or IncludeGenerating says otherwise
// (invoices_query.rb:48 and :122-130).
type Filter struct {
	// CustomerID keeps the invoices of one customer; when set, Search
	// matches the invoice number only.
	CustomerID core.CustomerID
	// CustomerExternalID keeps the invoices of the customers with that
	// external ID (archived ones included); when set, Search matches the
	// invoice number only.
	CustomerExternalID string
	// BillingEntityID keeps the invoices of one billing entity.
	BillingEntityID core.BillingEntityID
	// BillingEntityIDs keeps the invoices of one of these billing
	// entities.
	BillingEntityIDs []core.BillingEntityID
	// Currency keeps the invoices in that currency.
	Currency money.Currency
	// Statuses keeps the invoices in one of these statuses, which must be
	// listed ones, or open and closed with IncludeUnlisted, or generating
	// with IncludeGenerating (invoices_query_filters_contract.rb:18-21).
	Statuses []Status
	// IncludeUnlisted also lists open and closed invoices, which the API
	// hides (app/models/invoice.rb:104-105).
	IncludeUnlisted bool
	// PaymentStatuses keeps the invoices in one of these payment statuses.
	PaymentStatuses []core.PaymentStatus
	// Types keeps the invoices of one of these types.
	Types []Type
	// IDs keeps the invoices with one of these IDs.
	IDs []core.InvoiceID
	// SubscriptionIDs keeps the invoices billing one of these
	// subscriptions.
	SubscriptionIDs []core.SubscriptionID
	// IssuingDateFrom keeps the invoices issued on or after that date.
	IssuingDateFrom core.Date
	// IssuingDateTo keeps the invoices issued on or before that date.
	IssuingDateTo core.Date
	// AmountFrom keeps the invoices whose TotalAmount is at least that.
	AmountFrom *int64
	// AmountTo keeps the invoices whose TotalAmount is at most that.
	AmountTo *int64
	// PaymentDisputeLost, when set, keeps the invoices with (true) or
	// without (false) a lost payment dispute.
	PaymentDisputeLost *bool
	// PaymentOverdue, when set, keeps the invoices whose PaymentOverdue
	// equals it.
	PaymentOverdue *bool
	// PartiallyPaid, when set, keeps the invoices partially paid (true:
	// 0 < TotalPaidAmount < TotalAmount) or not (false).
	PartiallyPaid *bool
	// PositiveDueAmount, when set, keeps the invoices with (true:
	// TotalAmount > TotalPaidAmount) or without (false) an amount due.
	PositiveDueAmount *bool
	// SelfBilled, when set, keeps the invoices whose SelfBilled equals it.
	SelfBilled *bool
	// PurchaseOrderNumber keeps the invoices with that purchase order
	// number, compared case-insensitively.
	PurchaseOrderNumber string
	// Settlements keeps the invoices settled by one of these settlement
	// types.
	Settlements []SettlementType
	// Metadata keeps the invoices whose metadata matches the filter.
	Metadata core.MetadataFilter
	// Search keeps the invoices whose search terms contain the trimmed
	// term (case-insensitive, with LIKE wildcards matched literally): the
	// number, the purchase order number and the customer's name, first
	// name, last name, legal name, external ID and email, joined by spaces;
	// only the number when the
	// list is filtered by customer. A term in the canonical UUID form also
	// matches the invoice of that ID.
	Search string
	// IncludeGenerating also lists generating invoices, which the API hides.
	IncludeGenerating bool
	// Order is the list order; core.OrderRecent lists by issuing date,
	// latest first (invoices without one first), then newest first.
	Order core.ListOrder
}

// ListedStatuses returns the statuses the API lists: draft, finalized,
// voided and failed.
func ListedStatuses() []Status {
	return []Status{StatusDraft, StatusFinalized, StatusVoided, StatusFailed}
}

// Lists reports whether the filter lists invoices in status s: a listed
// status, open and closed with IncludeUnlisted, generating with
// IncludeGenerating.
func (f Filter) Lists(s Status) bool {
	switch s {
	case StatusOpen, StatusClosed:
		return f.IncludeUnlisted
	case StatusGenerating:
		return f.IncludeGenerating
	}
	return slices.Contains(ListedStatuses(), s)
}

// Validate checks the filter: declared enumeration values, a set currency
// and statuses the filter lists ([Filter.Lists]).
func (f Filter) Validate() error {
	var v core.Validator
	for i, s := range f.Statuses {
		field := fmt.Sprintf("statuses[%d]", i)
		if v.Enum(field, s) {
			v.Check(f.Lists(s), field, core.CodeInvalid)
		}
	}
	for i, s := range f.PaymentStatuses {
		v.Enum(fmt.Sprintf("payment_statuses[%d]", i), s)
	}
	for i, t := range f.Types {
		v.Enum(fmt.Sprintf("types[%d]", i), t)
	}
	for i, t := range f.Settlements {
		v.Enum(fmt.Sprintf("settlements[%d]", i), t)
	}
	if !f.Currency.IsZero() {
		v.Currency("currency", f.Currency)
	}
	v.Check(f.Order.Valid(), "order", core.CodeInvalid)
	return v.Err()
}

// SearchesCustomers reports whether Search also matches the customer's
// fields (the list is not filtered by customer).
func (f Filter) SearchesCustomers() bool {
	return f.CustomerID.IsZero() && f.CustomerExternalID == ""
}

// SearchID returns the ID a search term in the canonical UUID form names.
func SearchID(term string) (core.InvoiceID, bool) {
	if len(term) != 36 {
		return core.InvoiceID{}, false
	}
	id, err := core.ParseID[core.InvoiceID](term)
	return id, err == nil
}

// Repository stores invoices. Every method is scoped to an organization.
type Repository interface {
	// Create inserts inv; a number (other than a draft number) already used
	// in the organization, or an x402 payment token already used in any
	// organization, fails with core.ErrConflict.
	Create(ctx context.Context, inv *Invoice) error
	// Update replaces the stored invoice inv.ID with inv (same uniqueness
	// rule as Create).
	Update(ctx context.Context, inv *Invoice) error
	// Get returns the invoice id of org, or core.ErrNotFound.
	Get(ctx context.Context, org core.OrganizationID, id core.InvoiceID) (*Invoice, error)
	// GetByNumber returns the invoice with that number, or core.ErrNotFound.
	GetByNumber(ctx context.Context, org core.OrganizationID, number string) (*Invoice, error)
	// FindByX402PaymentToken returns the organization and the ID of the
	// invoice holding the x402 payment token, in any organization, or
	// core.ErrNotFound; it routes the public x402 payment links.
	FindByX402PaymentToken(ctx context.Context, token string) (core.OrganizationID, core.InvoiceID, error)
	// List returns the invoices matching f in the order f.Order; an
	// invalid filter fails with core.ErrInvalidValue.
	List(ctx context.Context, org core.OrganizationID, f Filter, page core.PageRequest) (core.Page[*Invoice], error)
	// ListByIDs returns the invoices with these IDs in creation order;
	// unknown IDs are ignored.
	ListByIDs(ctx context.Context, org core.OrganizationID, ids []core.InvoiceID) ([]*Invoice, error)
	// GetRegenerated returns the invoice regenerated from the voided
	// invoice voided (the one whose VoidedInvoiceID it is), or
	// core.ErrNotFound.
	GetRegenerated(ctx context.Context, org core.OrganizationID, voided core.InvoiceID) (*Invoice, error)
	// ListDraftsToFinalize returns the drafts whose expected finalization
	// date is on or before date (or unset), across all customers.
	ListDraftsToFinalize(ctx context.Context, org core.OrganizationID, date core.Date) ([]*Invoice, error)
	// ListRefreshRequested returns the drafts flagged for refresh.
	ListRefreshRequested(ctx context.Context, org core.OrganizationID) ([]*Invoice, error)
	// RequestRefreshByMetric flags for refresh every draft billing a
	// subscription whose plan has a charge on the metric, and returns how
	// many drafts it flagged (lago Invoice.draft.joins(plans:
	// :billable_metrics)).
	RequestRefreshByMetric(ctx context.Context, org core.OrganizationID, metric core.BillableMetricID) (int, error)
	// ListOverdueCandidates returns the finalized, not-overdue invoices not
	// fully paid and without a lost dispute whose payment due date is
	// before date ([Invoice.OverdueCandidate]), in ID order.
	ListOverdueCandidates(ctx context.Context, org core.OrganizationID, date core.Date) ([]*Invoice, error)
	// NextSequentialID returns the next per-(customer, billing entity)
	// sequence: 1 + the largest assigned one.
	NextSequentialID(ctx context.Context, org core.OrganizationID, customer core.CustomerID, billingEntity core.BillingEntityID) (int64, error)
	// NextBillingEntitySequentialID returns the next per-billing-entity
	// sequence over non-self-billed invoices.
	NextBillingEntitySequentialID(ctx context.Context, org core.OrganizationID, billingEntity core.BillingEntityID) (int64, error)
	// DeleteDraft deletes the draft id with its subscriptions, fees,
	// applied taxes, adjusted fees, settlements, error details, credits,
	// applied usage thresholds and credit notes; a non-draft, or one still
	// referenced (by its regenerated invoice, another invoice's credit, a
	// payment request, payment, payment intent or wallet transaction, or
	// through its fees and credit notes), fails with core.ErrConflict and a
	// missing one with core.ErrNotFound.
	DeleteDraft(ctx context.Context, org core.OrganizationID, id core.InvoiceID) error
}

// SubscriptionRepository stores invoice subscriptions, the idempotency
// records of subscription billing (§11.1). Every method is scoped to an
// organization.
type SubscriptionRepository interface {
	// Create inserts s; a row one of whose [Subscription.Keys] is already
	// used fails with core.ErrConflict.
	Create(ctx context.Context, s *Subscription) error
	// ListByInvoice returns the rows of one invoice in creation order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*Subscription, error)
	// ListBySubscription returns the rows of one subscription in creation
	// order.
	ListBySubscription(ctx context.Context, org core.OrganizationID, subscription core.SubscriptionID) ([]*Subscription, error)
	// Find returns a row with key k (see [Subscription.Keys]), or
	// core.ErrNotFound.
	Find(ctx context.Context, org core.OrganizationID, k IdempotencyKey) (*Subscription, error)
	// Last returns the row of the subscription with the latest period
	// start (then timestamp), or core.ErrNotFound.
	Last(ctx context.Context, org core.OrganizationID, subscription core.SubscriptionID) (*Subscription, error)
	// DeleteByInvoice deletes the rows of one invoice.
	DeleteByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) error
	// MarkRegenerated sets the RegeneratedInvoiceID of the rows of the
	// voided invoice to regenerated, releasing their keys.
	MarkRegenerated(ctx context.Context, org core.OrganizationID, invoice, regenerated core.InvoiceID) error
}

// FeeFilter narrows [FeeRepository.List]; zero fields do not filter.
type FeeFilter struct {
	// InvoiceID keeps the fees of one invoice.
	InvoiceID core.InvoiceID
	// SubscriptionID keeps the fees of one subscription.
	SubscriptionID core.SubscriptionID
	// ChargeID keeps the fees of one charge.
	ChargeID core.ChargeID
	// Types keeps the fees of one of these types.
	Types []core.FeeType
	// PaymentStatuses keeps the fees in one of these payment statuses.
	PaymentStatuses []FeePaymentStatus
	// Currency keeps the fees in that currency.
	Currency money.Currency
	// CustomerID keeps the fees of one customer: the customer of their
	// invoice, or of their subscription for fees not invoiced (lago
	// Fee.from_customer).
	CustomerID core.CustomerID
	// CustomerExternalID keeps the fees of the non-deleted customer with
	// that external ID, as CustomerID does.
	CustomerExternalID string
	// SubscriptionExternalID keeps the fees of the subscriptions with that
	// external ID.
	SubscriptionExternalID string
	// BillableMetricCode keeps the charge fees whose charge prices a metric
	// (deleted or not) with that code.
	BillableMetricCode string
	// EventTransactionID keeps the in-advance fees created for that event
	// transaction ID.
	EventTransactionID string
	// CreatedFrom and CreatedTo keep the fees created in [from, to], each
	// bound unset when zero.
	CreatedFrom, CreatedTo time.Time
	// SucceededFrom and SucceededTo bound SucceededAt likewise.
	SucceededFrom, SucceededTo time.Time
	// FailedFrom and FailedTo bound FailedAt likewise.
	FailedFrom, FailedTo time.Time
	// RefundedFrom and RefundedTo bound RefundedAt likewise.
	RefundedFrom, RefundedTo time.Time
}

// Validate checks the declared enumeration values and the currency of the
// filter.
func (f FeeFilter) Validate() error {
	var v core.Validator
	for i, t := range f.Types {
		v.Enum(fmt.Sprintf("fee_type[%d]", i), t)
	}
	for i, s := range f.PaymentStatuses {
		v.Enum(fmt.Sprintf("payment_status[%d]", i), s)
	}
	if !f.Currency.IsZero() {
		v.Currency("currency", f.Currency)
	}
	return v.Err()
}

// FeeRepository stores fees with their applied taxes. Every method is
// scoped to an organization.
type FeeRepository interface {
	// Create inserts f.
	Create(ctx context.Context, f *Fee) error
	// Update replaces the stored fee f.ID with f.
	Update(ctx context.Context, f *Fee) error
	// Get returns the fee id of org, or core.ErrNotFound.
	Get(ctx context.Context, org core.OrganizationID, id core.FeeID) (*Fee, error)
	// List returns the fees matching f in creation order; an invalid
	// filter fails with core.ErrInvalidValue.
	List(ctx context.Context, org core.OrganizationID, f FeeFilter, page core.PageRequest) (core.Page[*Fee], error)
	// Discard discards the fee id not attached to an invoice at the
	// instant at, after which no read returns it; an invoiced fee fails
	// with core.ErrConflict and a missing or discarded one with
	// core.ErrNotFound.
	Discard(ctx context.Context, org core.OrganizationID, id core.FeeID, at time.Time) error
	// ListByInvoice returns all fees of one invoice in creation order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*Fee, error)
	// ListBySubscriptionPeriod returns the fees of a subscription whose
	// properties start at from, in creation order.
	ListBySubscriptionPeriod(ctx context.Context, org core.OrganizationID, subscription core.SubscriptionID, from time.Time) ([]*Fee, error)
	// ListUnbilledInAdvance returns the pay-in-advance fees not attached to
	// an invoice, of an invoiceable charge, with a succeeded payment and
	// created before before, in creation order; callers regroup them per
	// subscription and period with [GroupUnbilled].
	ListUnbilledInAdvance(ctx context.Context, org core.OrganizationID, before time.Time) ([]*Fee, error)
	// ListByCharge returns the fees of one charge in creation order.
	ListByCharge(ctx context.Context, org core.OrganizationID, charge core.ChargeID) ([]*Fee, error)
	// ListByEventTransaction returns the pay-in-advance fees created for an
	// event transaction ID of a subscription.
	ListByEventTransaction(ctx context.Context, org core.OrganizationID, subscription core.SubscriptionID, transactionID string) ([]*Fee, error)
	// DeleteByInvoice deletes the fees of one invoice (with their true-up
	// fees); a fee still credited by a credit note item fails with
	// core.ErrConflict and nothing is deleted.
	DeleteByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) error
}

// AppliedTaxRepository stores invoice applied taxes. Fee applied taxes are
// stored with their fee ([Fee.AppliedTaxes]).
type AppliedTaxRepository interface {
	// ReplaceForInvoice replaces the applied taxes of one invoice by taxes.
	ReplaceForInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID, taxes []*AppliedTax) error
	// ListByInvoice returns the applied taxes of one invoice in creation
	// order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*AppliedTax, error)
}

// AdjustedFeeRepository stores the adjustments of draft fees (§12.3).
type AdjustedFeeRepository interface {
	// Create inserts a; a second adjustment of the same fee fails with
	// core.ErrConflict.
	Create(ctx context.Context, a *AdjustedFee) error
	// ListByInvoice returns the adjustments of one invoice in creation order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*AdjustedFee, error)
	// Delete deletes the adjustment id, or fails with core.ErrNotFound.
	Delete(ctx context.Context, org core.OrganizationID, id core.AdjustedFeeID) error
	// DeleteByInvoice deletes the adjustments of one invoice.
	DeleteByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) error
}

// SettlementRepository stores invoice settlements.
type SettlementRepository interface {
	// Create inserts s.
	Create(ctx context.Context, s *Settlement) error
	// ListByInvoice returns the settlements of one invoice in creation order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*Settlement, error)
}

// CustomSectionRepository stores invoice custom sections.
type CustomSectionRepository interface {
	// Create inserts s; a code already in use fails with core.ErrConflict.
	Create(ctx context.Context, s *CustomSection) error
	// Update replaces the stored section s.ID with s.
	Update(ctx context.Context, s *CustomSection) error
	// Get returns the section id of org, or core.ErrNotFound.
	Get(ctx context.Context, org core.OrganizationID, id core.InvoiceCustomSectionID) (*CustomSection, error)
	// GetByCode returns the section with that code, or core.ErrNotFound.
	GetByCode(ctx context.Context, org core.OrganizationID, code string) (*CustomSection, error)
	// ListByIDs returns the sections with these IDs in creation order, as
	// selected by [ResolveCustomSections]; unknown IDs are ignored.
	ListByIDs(ctx context.Context, org core.OrganizationID, ids []core.InvoiceCustomSectionID) ([]*CustomSection, error)
	// List returns the organization's sections in creation order.
	List(ctx context.Context, org core.OrganizationID, page core.PageRequest) (core.Page[*CustomSection], error)
	// ListManual returns the organization's manual sections by name (byte
	// order), then newest first, then by ID: the list of the API.
	ListManual(ctx context.Context, org core.OrganizationID, page core.PageRequest) (core.Page[*CustomSection], error)
	// Delete soft-deletes the live section id at at and removes it from
	// the selections of billing entities, customers and subscriptions, or
	// fails with core.ErrNotFound. Every other method sees live sections
	// only, and a live section's code is unique.
	Delete(ctx context.Context, org core.OrganizationID, id core.InvoiceCustomSectionID, at time.Time) error
}

// ErrorDetailRepository stores invoice error details.
type ErrorDetailRepository interface {
	// Create inserts e.
	Create(ctx context.Context, e *ErrorDetail) error
	// ListByInvoice returns the error details of one invoice in creation
	// order.
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*ErrorDetail, error)
	// DeleteByInvoice deletes the error details of one invoice with code
	// (all codes when code is "").
	DeleteByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID, code ErrorCode) error
}

// UnbilledGroup is the unbilled in-advance fees of one subscription and
// period, billed together by an advance-charges invoice.
type UnbilledGroup struct {
	// SubscriptionID is the subscription of the fees.
	SubscriptionID core.SubscriptionID
	// From is the start of the fees' charges period.
	From time.Time
	// Currency is the fees' currency.
	Currency money.Currency
	// Fees are the fees in input order.
	Fees []*Fee
}

// GroupUnbilled regroups fees per subscription, charges period start and
// currency, in order of first appearance.
func GroupUnbilled(fees []*Fee) []UnbilledGroup {
	var groups []UnbilledGroup
	for _, f := range fees {
		from := f.Properties.ChargesFrom
		if from.IsZero() {
			from = f.Properties.From
		}
		i := -1
		for j := range groups {
			g := &groups[j]
			if g.SubscriptionID == f.SubscriptionID && g.From.Equal(from) && g.Currency == f.Currency {
				i = j
				break
			}
		}
		if i < 0 {
			groups = append(groups, UnbilledGroup{SubscriptionID: f.SubscriptionID, From: from, Currency: f.Currency})
			i = len(groups) - 1
		}
		groups[i].Fees = append(groups[i].Fees, f)
	}
	return groups
}
