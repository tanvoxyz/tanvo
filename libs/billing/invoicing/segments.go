package invoicing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/fees"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// segmentsLock is the lock of a customer's segment invoicing (lago
// advisory lock billing_segment_process_customer_<id>).
func segmentsLock(c core.CustomerID) port.LockKey {
	return port.LockKey{Scope: "billing_segment_process", ID: c.UUID()}
}

// segmentGroupKey is what the segments sharing an invoice have in common
// (lago BillingSegments::ProcessService#invoice_key).
type segmentGroupKey struct {
	billingDate     core.Date
	segment         core.BillingSegmentID // zero when the contract consolidates
	currency        string
	billingEntity   core.BillingEntityID
	paymentMethodID core.PaymentMethodID
	paymentType     core.PaymentMethodType
	purchaseOrder   string
	// advance marks the ended segments of metered in-advance rate cards
	// whose paid fees are reconciled, grouped by the date their cycle
	// started (lago pending_advance_segments).
	advance bool
}

// segmentGroup is the segments billed on one invoice, in billing order.
type segmentGroup struct {
	key segmentGroupKey
	ids []core.BillingSegmentID
}

// ProcessSegments invoices the customer's billing segments awaiting it,
// one invoice per group sharing a billing date, currency, billing entity,
// payment method and purchase order number (each segment of a contract
// that does not consolidate alone), then reconciles its ended segments of
// metered in-advance rate cards, grouped alike by the date their cycle
// started, on advance charges invoices, then finalizes the invoices of its
// invoiced segments still generating, so that a retry finalizes what a
// failed run built (lago BillingSegments::ProcessService). Each group is
// invoiced in its own transaction under the customer's segment lock.
// The segments are those ready for invoicing at at (see
// [subscription.BillingSegmentRepository.ListAwaitingInvoicing]).
//
// source: app/services/billing_segments/process_service.rb:7-37, :48-80
func (s *Service) ProcessSegments(ctx context.Context, org core.OrganizationID, c core.CustomerID, at time.Time) ([]*invoice.Invoice, error) {
	var groups []segmentGroup
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := r.Locks.Lock(ctx, org, segmentsLock(c)); err != nil {
			return fmt.Errorf("lock segments of customer %s: %w", c, err)
		}
		var err error
		groups, err = s.segmentGroups(ctx, r, org, c, at)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []*invoice.Invoice
	for _, g := range groups {
		var inv *invoice.Invoice
		err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
			if err := r.Locks.Lock(ctx, org, segmentsLock(c)); err != nil {
				return fmt.Errorf("lock segments of customer %s: %w", c, err)
			}
			var err error
			if g.key.advance {
				inv, err = s.reconcileAdvanceSegments(ctx, r, org, c, g, at)
			} else {
				inv, err = s.invoiceSegments(ctx, r, org, c, g, at)
			}
			return err
		})
		if errors.Is(err, errEmptyRenewal) {
			err = s.closeEmptyRenewal(ctx, org, c, g, at)
		}
		if err != nil {
			return out, err
		}
		if inv != nil {
			out = append(out, inv)
		}
	}
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := r.Locks.Lock(ctx, org, segmentsLock(c)); err != nil {
			return fmt.Errorf("lock segments of customer %s: %w", c, err)
		}
		return s.finalizeSegmentInvoices(ctx, r, org, c)
	})
	return out, err
}

// errEmptyRenewal rolls back the finalized invoice of segments all
// invoiced at renewal that bills no fee.
var errEmptyRenewal = errors.New("renewal invoice without fees")

// closeEmptyRenewal marks done, with no invoice, the segments of the group
// still ready for invoicing at at whose renewal invoice billed no fee and
// was rolled back (lago raise ActiveRecord::Rollback in build_invoice).
//
// source: app/services/billing_segments/process_service.rb:131-138
func (s *Service) closeEmptyRenewal(ctx context.Context, org core.OrganizationID, c core.CustomerID, g segmentGroup, at time.Time) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := r.Locks.Lock(ctx, org, segmentsLock(c)); err != nil {
			return fmt.Errorf("lock segments of customer %s: %w", c, err)
		}
		awaiting, err := r.BillingSegments.ListAwaitingInvoicing(ctx, org, c, at)
		if err != nil {
			return fmt.Errorf("list segments awaiting invoicing of %s: %w", c, err)
		}
		now := s.d.Now()
		for _, seg := range awaiting {
			if !slices.Contains(g.ids, seg.ID) {
				continue
			}
			seg.Status, seg.InvoiceID, seg.UpdatedAt = subscription.SegmentDone, core.InvoiceID{}, now
			if err := r.BillingSegments.Update(ctx, seg); err != nil {
				return fmt.Errorf("mark segment %s done: %w", seg.ID, err)
			}
		}
		return nil
	})
}

// segmentGroups returns the customer's segments awaiting invoicing grouped
// by invoice, groups in the order of their first segment.
//
// source: app/services/billing_segments/process_service.rb:36-65
func (s *Service) segmentGroups(ctx context.Context, r port.Repos, org core.OrganizationID, c core.CustomerID, at time.Time) ([]segmentGroup, error) {
	segs, err := r.BillingSegments.ListAwaitingInvoicing(ctx, org, c, at)
	if err != nil || len(segs) == 0 {
		if err != nil {
			err = fmt.Errorf("list segments awaiting invoicing of %s: %w", c, err)
		}
		return nil, err
	}
	cenv, err := kernel.LoadCustomerEnv(ctx, r, org, c, core.BillingEntityID{})
	if err != nil {
		return nil, err
	}
	def, err := r.PaymentMethods.GetDefault(ctx, org, c)
	if errors.Is(err, core.ErrNotFound) {
		def, err = nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load default payment method of %s: %w", c, err)
	}
	var (
		contracts []*subscription.Subscription
		groups    []segmentGroup
	)
	for _, seg := range segs {
		bs, err := s.loadBilledSegment(ctx, r, seg, contracts)
		if err != nil {
			return nil, err
		}
		ct := bs.Contract
		if !slices.Contains(contracts, ct) {
			contracts = append(contracts, ct)
		}
		advance := isAdvanceMetered(bs) && !bs.renewal
		billingAt := seg.BillingAt
		if advance {
			billingAt = seg.CycleStartedAt
		}
		key := segmentGroupKey{
			billingDate:   core.DateOf(billingAt, cenv.Location),
			currency:      seg.Currency.Code(),
			billingEntity: ct.BillingEntityID,
			advance:       advance,
		}
		if !ct.ConsolidateInvoice {
			key.segment = seg.ID
		}
		if key.billingEntity.IsZero() {
			key.billingEntity = cenv.Customer.BillingEntityID
		}
		if ct.PurchaseOrderNumber != nil {
			key.purchaseOrder = *ct.PurchaseOrderNumber
		}
		switch {
		case !ct.PaymentMethodID.IsZero():
			key.paymentMethodID, key.paymentType = ct.PaymentMethodID, ct.PaymentMethodType
		case ct.PaymentMethodType == core.PaymentMethodTypeManual:
			key.paymentType = core.PaymentMethodTypeManual
		case def != nil:
			key.paymentMethodID, key.paymentType = def.ID, core.PaymentMethodTypeProvider
		default:
			key.paymentType = ct.PaymentMethodType
		}
		i := slices.IndexFunc(groups, func(g segmentGroup) bool { return g.key == key })
		if i < 0 {
			groups = append(groups, segmentGroup{key: key})
			i = len(groups) - 1
		}
		groups[i].ids = append(groups[i].ids, seg.ID)
	}
	// The segments invoiced come before those reconciled
	// (process_service.rb:16-24).
	slices.SortStableFunc(groups, func(a, b segmentGroup) int {
		switch {
		case a.key.advance == b.key.advance:
			return 0
		case b.key.advance:
			return -1
		}
		return 1
	})
	return groups, nil
}

// isAdvanceMetered reports whether bs is of a metered rate card billed in
// advance, whose events are priced as they come.
func isAdvanceMetered(bs billedSegment) bool {
	return bs.RateCard.BillingTiming == catalog.BillingTimingAdvance && bs.Product.ProductType == catalog.ProductTypeMetered
}

// billedSegment is a segment being invoiced with what its fees need.
type billedSegment struct {
	fees.ProductSegment
	// renewal marks a recurring segment billed in advance, invoiced at
	// renewal (see [fees.RecurringAdvanceInvoiceable]).
	renewal bool
}

// invoiceSegments builds the invoice of the group's segments still
// awaiting invoicing: a generating contract invoice of the first
// segment's billing instant and contract, one invoice subscription per
// contract, the fees of the fixed products then of the metered ones, the
// taxes and totals, the contracts' custom sections; the segments
// are then done with the invoice (lago
// BillingSegments::ProcessService#build_invoice). Under the customer's
// grace period, resolved against the invoice's billing entity, the
// invoice is a draft, announced with invoice.drafted and
// invoice.ready_to_finalize. The invoice of a customer taxed by a
// provider waits for its taxes: a draft pulls them at once, another
// invoice when [Service.finalizeSegmentInvoices] concludes it. It returns nil when no segment of the group
// awaits invoicing any more, and errEmptyRenewal when a finalized invoice
// of segments all invoiced at renewal bills no fee.
//
// source: app/services/billing_segments/process_service.rb:103-144, :205-218
func (s *Service) invoiceSegments(ctx context.Context, r port.Repos, org core.OrganizationID, c core.CustomerID, g segmentGroup, at time.Time) (*invoice.Invoice, error) {
	awaiting, err := r.BillingSegments.ListAwaitingInvoicing(ctx, org, c, at)
	if err != nil {
		return nil, fmt.Errorf("list segments awaiting invoicing of %s: %w", c, err)
	}
	awaiting = slices.DeleteFunc(awaiting, func(seg *subscription.BillingSegment) bool { return !slices.Contains(g.ids, seg.ID) })
	if len(awaiting) == 0 {
		return nil, nil
	}
	bss, contracts, err := s.loadBilledSegments(ctx, r, awaiting)
	if err != nil {
		return nil, err
	}
	first := awaiting[0]
	contract := contracts[slices.IndexFunc(contracts, func(ct *subscription.Subscription) bool { return ct.ID == first.SubscriptionID })]
	cenv, err := kernel.LoadCustomerEnv(ctx, r, org, c, contract.BillingEntityID)
	if err != nil {
		return nil, err
	}
	inv := kernel.NewInvoice(s.d, cenv, kindContract, first.Currency, first.BillingAt)
	inv.PurchaseOrderNumber = core.NormalizePurchaseOrderNumber(contract.PurchaseOrderNumber)
	if err := r.Invoices.Create(ctx, inv); err != nil {
		return nil, fmt.Errorf("create invoice: %w", err)
	}
	for _, ct := range contracts {
		if err := s.linkContract(ctx, r, inv, ct, awaiting); err != nil {
			return nil, err
		}
	}
	drafted := inv.AppliedGracePeriodDays > 0
	if _, err := s.computeSegments(ctx, r, cenv, inv, bss, contracts, !drafted); err != nil {
		return nil, err
	}
	if !drafted && !slices.ContainsFunc(bss, func(bs billedSegment) bool { return !bs.renewal }) {
		fs, err := r.Fees.ListByInvoice(ctx, org, inv.ID)
		if err != nil {
			return nil, fmt.Errorf("list fees of invoice %s: %w", inv.ID, err)
		}
		if len(fs) == 0 {
			return nil, errEmptyRenewal
		}
	}
	if drafted {
		if err := inv.Transition(invoice.StatusDraft, s.d.Now()); err != nil {
			return nil, fmt.Errorf("draft invoice %s: %w", inv.ID, err)
		}
	}
	if err := r.Invoices.Update(ctx, inv); err != nil {
		return nil, fmt.Errorf("save invoice %s: %w", inv.ID, err)
	}
	if drafted {
		if err := flagWalletRefresh(ctx, r, inv); err != nil {
			return nil, err
		}
		if err := s.announceDraft(ctx, r, inv); err != nil {
			return nil, err
		}
		// A draft waiting for its provider taxes pulls them
		// (compute_taxes_and_totals_service.rb).
		if inv.TaxStatus == invoice.TaxStatusPending {
			if err := s.announce(ctx, r, inv, webhook.EventTypeInvoiceCreated, false); err != nil {
				return nil, err
			}
		}
	}
	now := s.d.Now()
	for _, seg := range awaiting {
		seg.Status, seg.InvoiceID, seg.UpdatedAt = subscription.SegmentDone, inv.ID, now
		if err := r.BillingSegments.Update(ctx, seg); err != nil {
			return nil, fmt.Errorf("mark segment %s done: %w", seg.ID, err)
		}
	}
	return inv, nil
}

// loadBilledSegments loads what the fees of segs need, and the contracts
// they bill in order of first appearance.
func (s *Service) loadBilledSegments(ctx context.Context, r port.Repos, segs []*subscription.BillingSegment) ([]billedSegment, []*subscription.Subscription, error) {
	var (
		bss       []billedSegment
		contracts []*subscription.Subscription
	)
	for _, seg := range segs {
		bs, err := s.loadBilledSegment(ctx, r, seg, contracts)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(contracts, bs.Contract) {
			contracts = append(contracts, bs.Contract)
		}
		bss = append(bss, bs)
	}
	return bss, contracts, nil
}

// computeSegments computes the fees of the segments bss on inv, those of
// the fixed products then of the metered ones, stores them, settles the
// invoice with the organization's own taxes, applies the available credit
// notes when finalizing, and applies the custom sections of contracts
// (lago BillingSegments::ComputeInvoiceService with
// Invoices::ApplyInvoiceCustomSectionsService).
//
// source: app/services/billing_segments/compute_invoice_service.rb:14-31
func (s *Service) computeSegments(ctx context.Context, r port.Repos, cenv *kernel.CustomerEnv, inv *invoice.Invoice, bss []billedSegment, contracts []*subscription.Subscription, finalize bool) (settled, error) {
	var fixed, metered []billedSegment
	for _, bs := range bss {
		if bs.Product.ProductType == catalog.ProductTypeFixed {
			fixed = append(fixed, bs)
		} else {
			metered = append(metered, bs)
		}
	}
	// The metered segments' events are read once for the group, so a
	// segment none of them reaches is priced without aggregating.
	//
	// source: app/services/billing_segments/compute_invoice_service.rb:18, :126-132
	if len(metered) > 0 {
		pss := make([]fees.ProductSegment, len(metered))
		for i := range metered {
			metered[i].Location = cenv.Location
			pss[i] = metered[i].ProductSegment
		}
		events, err := s.fees.SegmentEvents(ctx, r, pss)
		if err != nil {
			return settled{}, err
		}
		for i := range metered {
			metered[i].Events = events
		}
	}
	var fs []*invoice.Fee
	for _, bs := range slices.Concat(fixed, metered) {
		bs.Location = cenv.Location
		segFees, err := s.fees.ProductFees(ctx, r, inv, bs.ProductSegment)
		if err != nil {
			return settled{}, err
		}
		for _, f := range segFees {
			if slices.ContainsFunc(fs, func(o *invoice.Fee) bool { return o.ID == f.ID }) {
				continue
			}
			if err := f.Validate(); err != nil {
				return settled{}, fmt.Errorf("fee of segment %s: %w", bs.Segment.ID, err)
			}
			if err := r.Fees.Create(ctx, f); err != nil {
				return settled{}, fmt.Errorf("create fee of segment %s: %w", bs.Segment.ID, err)
			}
			fs = append(fs, f)
		}
	}
	st, err := s.settle(ctx, r, cenv, inv, fs, settleOptions{segments: true, creditNotes: finalize})
	if err != nil {
		return settled{}, err
	}
	sections := make([]kernel.CustomSectionResource, len(contracts))
	for i, ct := range contracts {
		sections[i] = kernel.SubscriptionSectionResource(ct)
	}
	if err := s.applyCustomSections(ctx, r, cenv, inv, nil, sections...); err != nil {
		return settled{}, err
	}
	return st, nil
}

// loadBilledSegment loads the contract (from loaded when there), card,
// rate card and product of seg.
func (s *Service) loadBilledSegment(ctx context.Context, r port.Repos, seg *subscription.BillingSegment, loaded []*subscription.Subscription) (billedSegment, error) {
	org := seg.OrganizationID
	bs := billedSegment{ProductSegment: fees.ProductSegment{Segment: seg}}
	if i := slices.IndexFunc(loaded, func(ct *subscription.Subscription) bool { return ct.ID == seg.SubscriptionID }); i >= 0 {
		bs.Contract = loaded[i]
	} else {
		ct, err := r.Subscriptions.Get(ctx, org, seg.SubscriptionID)
		if err != nil {
			return bs, fmt.Errorf("load contract %s: %w", seg.SubscriptionID, err)
		}
		bs.Contract = ct
	}
	card, err := r.ContractRateCards.Get(ctx, org, seg.RateCardID)
	if err != nil {
		return bs, fmt.Errorf("load contract rate card %s: %w", seg.RateCardID, err)
	}
	bs.Card = card
	if bs.RateCard, err = r.RateCards.Get(ctx, org, card.RateCardID); err != nil {
		return bs, fmt.Errorf("load rate card %s: %w", card.RateCardID, err)
	}
	if bs.Product, err = r.Products.Get(ctx, org, bs.RateCard.ProductID); err != nil {
		return bs, fmt.Errorf("load product %s: %w", bs.RateCard.ProductID, err)
	}
	if isAdvanceMetered(bs) {
		m, err := r.Metrics.Get(ctx, org, bs.Product.BillableMetricID)
		if err != nil {
			return bs, fmt.Errorf("load metric of product %s: %w", bs.Product.ID, err)
		}
		// A recurring segment billed in advance is invoiced at renewal on
		// the usage carried over: the events before it starts
		// (compute_invoice_service.rb:107-113).
		if bs.renewal = fees.RecurringAdvanceInvoiceable(bs.RateCard, bs.Product, m); bs.renewal {
			bs.MaxTimestamp = seg.StartedAt.Add(-time.Microsecond)
		}
	}
	return bs, nil
}

// linkContract links inv to contract ct with a periodic invoice
// subscription spanning ct's segments on it, billed at the first one's
// instant. It has no charges or fixed charges period, so no idempotency
// key: the segments are what the invoice bills (domain §24, item 3).
func (s *Service) linkContract(ctx context.Context, r port.Repos, inv *invoice.Invoice, ct *subscription.Subscription, segs []*subscription.BillingSegment) error {
	is := &invoice.Subscription{
		ID: core.NewID[core.InvoiceSubscriptionID](s.d.IDs), OrganizationID: inv.OrganizationID, InvoiceID: inv.ID,
		SubscriptionID: ct.ID, Reason: invoice.InvoicingReasonSubscriptionPeriodic, Recurring: true, CreatedAt: s.d.Now(),
	}
	var p period.Period
	for _, seg := range segs {
		if seg.SubscriptionID != ct.ID {
			continue
		}
		if p.From.IsZero() || seg.StartedAt.Before(p.From) {
			p.From = seg.StartedAt
		}
		if seg.EndedAt.After(p.To) {
			p.To = seg.EndedAt
		}
		if is.Timestamp.IsZero() {
			is.Timestamp = seg.BillingAt
		}
	}
	is.Period = p
	if err := is.Validate(); err != nil {
		return err
	}
	if err := r.InvoiceSubscriptions.Create(ctx, is); err != nil {
		return fmt.Errorf("create invoice subscription of %s: %w", ct.ID, err)
	}
	return nil
}

// finalizeSegmentInvoices moves the still-generating invoices of the
// customer's invoiced segments to their final status, by issuing date:
// finalized, or closed for a zero-amount invoice the customer does not
// finalize, with no grace period (lago
// BillingSegments::ProcessService#finalize_generating_invoices). An
// advance charges invoice is published as [Service.publishAdvanceCharges]
// does. A contract invoice is paid when its total is not positive, and published
// unless closed: invoice.created with its activity log, its documents and
// its payment (lago Invoices::FinalizeContractInvoiceService); an invoice
// no longer generating is left alone, so none is published twice.
//
// source: app/services/billing_segments/process_service.rb:220-254, app/services/invoices/finalize_contract_invoice_service.rb:12-42
func (s *Service) finalizeSegmentInvoices(ctx context.Context, r port.Repos, org core.OrganizationID, c core.CustomerID) error {
	ids, err := r.BillingSegments.GeneratingInvoiceIDs(ctx, org, c)
	if err != nil {
		return fmt.Errorf("list generating segment invoices of %s: %w", c, err)
	}
	for _, id := range ids {
		inv, err := r.Invoices.Get(ctx, org, id)
		if err != nil {
			return fmt.Errorf("load invoice %s: %w", id, err)
		}
		cenv, err := kernel.LoadCustomerEnv(ctx, r, org, c, inv.BillingEntityID)
		if err != nil {
			return err
		}
		if inv.Type == invoice.TypeAdvanceCharges {
			if err := s.publishAdvanceCharges(ctx, r, cenv, inv); err != nil {
				return err
			}
			continue
		}
		if inv.Type != invoice.TypeContract {
			if err := s.conclude(ctx, r, cenv, inv, subscriptionKind(true), settled{}, true); err != nil {
				return err
			}
			continue
		}
		if err := s.finalizeContractInvoice(ctx, r, cenv, inv); err != nil {
			return err
		}
	}
	return nil
}

// finalizeContractInvoice finalizes and publishes the generating contract
// invoice inv (lago Invoices::FinalizeContractInvoiceService).
//
// source: app/services/invoices/finalize_contract_invoice_service.rb:12-42
func (s *Service) finalizeContractInvoice(ctx context.Context, r port.Repos, cenv *kernel.CustomerEnv, inv *invoice.Invoice) error {
	if inv.Status != invoice.StatusGenerating {
		return nil
	}
	inv.PaymentStatus = core.PaymentStatusPending
	if inv.TotalAmount <= 0 {
		inv.PaymentStatus = core.PaymentStatusSucceeded
	}
	if err := s.conclude(ctx, r, cenv, inv, kindContract, settled{}, true); err != nil {
		return err
	}
	return s.announce(ctx, r, inv, webhook.EventTypeInvoiceCreated, false)
}

// enqueueAwaitingCustomers enqueues the segment invoicing of every
// customer with a segment awaiting it (lago
// Clock::ProcessBillingSegmentsJob).
//
// source: app/jobs/clock/process_billing_segments_job.rb:7-19
func (s *Service) enqueueAwaitingCustomers(ctx context.Context, org core.OrganizationID) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		ids, err := r.BillingSegments.CustomersAwaitingInvoicing(ctx, org, s.d.Now())
		if err != nil {
			return fmt.Errorf("list customers awaiting segment invoicing: %w", err)
		}
		for _, id := range ids {
			if err := kernel.EnqueueProcessSegments(ctx, r, org, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// HandleSegmentJob runs the segment invoicing jobs
// ([kernel.JobProcessBillingSegmentsAll] and
// [kernel.JobProcessBillingSegments]) and reports whether j is one.
func (s *Service) HandleSegmentJob(ctx context.Context, j port.Job) (bool, error) {
	switch j.Kind {
	case kernel.JobProcessBillingSegmentsAll:
		return true, s.enqueueAwaitingCustomers(ctx, j.OrganizationID)
	case kernel.JobProcessBillingSegments:
		var a kernel.CustomerArgs
		if err := json.Unmarshal(j.Args, &a); err != nil {
			return true, fmt.Errorf("decode %s args: %w", j.Kind, err)
		}
		_, err := s.ProcessSegments(ctx, j.OrganizationID, a.CustomerID, s.d.Now())
		return true, err
	}
	return false, nil
}
