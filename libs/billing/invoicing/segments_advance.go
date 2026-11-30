package invoicing

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// reconcileAdvanceSegments regroups, on one advance charges invoice, the
// paid in-advance fees of the group's ended segments of metered in-advance
// rate cards still awaiting invoicing at at (lago
// BillingSegments::ProcessService#process_pending_advance_segments with
// Fees::AdvanceChargesService). Only the cards regrouping their paid fees
// on an invoice take part; a segment's fees are those of its contract and
// contract rate card, not invoiced, paid by the segment's end, whose
// charges period lies within the segment. The invoice, of the first
// segment's billing instant and currency, through its contract's billing
// entity with its purchase order number, sums the fees' own taxes, takes
// the contracts' custom sections and is paid; it stays generating, for
// [Service.finalizeSegmentInvoices] to publish. Every segment is then
// done, with the invoice when some of its fees are on it, else with none.
// It returns nil when no fee is regrouped, or no segment of the group
// awaits invoicing any more.
//
// source: app/services/billing_segments/process_service.rb:146-201, app/services/fees/advance_charges_service.rb:55-64, app/services/fees/advance_charges_to_datetime_filter_resolver.rb:52-76
func (s *Service) reconcileAdvanceSegments(ctx context.Context, r port.Repos, org core.OrganizationID, c core.CustomerID, g segmentGroup, at time.Time) (*invoice.Invoice, error) {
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
	contractFees := map[core.SubscriptionID][]*invoice.Fee{}
	var paid []*invoice.Fee
	invoiced := map[core.BillingSegmentID]bool{}
	for _, bs := range bss {
		if bs.RateCard.RegroupPaidFees != catalog.RegroupPaidFeesInvoice {
			continue
		}
		ct := bs.Contract
		fs, ok := contractFees[ct.ID]
		if !ok {
			if fs, err = kernel.All(func(p core.PageRequest) (core.Page[*invoice.Fee], error) {
				return r.Fees.List(ctx, org, invoice.FeeFilter{SubscriptionID: ct.ID, Types: []core.FeeType{core.FeeTypeProduct}}, p)
			}); err != nil {
				return nil, fmt.Errorf("load fees of contract %s: %w", ct.ID, err)
			}
			contractFees[ct.ID] = fs
		}
		for _, f := range fs {
			if !paidSegmentFee(f, bs) || slices.Contains(paid, f) {
				continue
			}
			paid = append(paid, f)
			invoiced[bs.Segment.ID] = true
		}
	}
	var inv *invoice.Invoice
	if len(paid) > 0 {
		if inv, err = s.advanceSegmentsInvoice(ctx, r, c, awaiting[0], contracts, paid); err != nil {
			return nil, err
		}
	}
	now := s.d.Now()
	for _, seg := range awaiting {
		seg.Status, seg.InvoiceID, seg.UpdatedAt = subscription.SegmentDone, core.InvoiceID{}, now
		if invoiced[seg.ID] {
			seg.InvoiceID = inv.ID
		}
		if err := r.BillingSegments.Update(ctx, seg); err != nil {
			return nil, fmt.Errorf("mark segment %s done: %w", seg.ID, err)
		}
	}
	return inv, nil
}

// paidSegmentFee reports whether f is a paid in-advance fee of segment
// bs awaiting an invoice: of its contract and contract rate card, paid
// before the segment's end, its charges period within the segment. The
// segment's end is exclusive where lago's is the inclusive microsecond
// before it, so a fee paid at the end belongs to the next segment.
//
// source: app/services/fees/advance_charges_to_datetime_filter_resolver.rb:52-76
func paidSegmentFee(f *invoice.Fee, bs billedSegment) bool {
	seg := bs.Segment
	return f.InvoiceID.IsZero() && f.PayInAdvance && f.PaymentStatus == invoice.FeePaymentStatusSucceeded &&
		f.SubscriptionID == seg.SubscriptionID && f.SubscriptionRateCardID == seg.RateCardID && f.ProductID == bs.Product.ID &&
		f.SucceededAt != nil && f.SucceededAt.Before(seg.EndedAt) &&
		!f.Properties.ChargesFrom.IsZero() && !f.Properties.ChargesFrom.Before(seg.StartedAt) &&
		(f.Properties.ChargesTo.IsZero() || !f.Properties.ChargesTo.After(seg.EndedAt))
}

// advanceSegmentsInvoice creates the generating advance charges invoice of
// the paid fees of the segments of contracts, billed at the instant of their first
// segment first, and attaches the fees (lago Invoices::CreateGeneratingService with skip_charges, then
// Invoices::AggregateAmountsAndTaxesFromFees and
// Invoices::ApplyInvoiceCustomSectionsService).
//
// source: app/services/billing_segments/process_service.rb:160-180, :190-201
func (s *Service) advanceSegmentsInvoice(ctx context.Context, r port.Repos, c core.CustomerID, first *subscription.BillingSegment, contracts []*subscription.Subscription, paid []*invoice.Fee) (*invoice.Invoice, error) {
	contract := contracts[slices.IndexFunc(contracts, func(ct *subscription.Subscription) bool { return ct.ID == first.SubscriptionID })]
	cenv, err := kernel.LoadCustomerEnv(ctx, r, first.OrganizationID, c, contract.BillingEntityID)
	if err != nil {
		return nil, err
	}
	inv := kernel.NewInvoice(s.d, cenv, kindAdvanceCharges, first.Currency, first.BillingAt)
	inv.PurchaseOrderNumber = core.NormalizePurchaseOrderNumber(contract.PurchaseOrderNumber)
	if err := r.Invoices.Create(ctx, inv); err != nil {
		return nil, fmt.Errorf("create invoice: %w", err)
	}
	for _, f := range paid {
		f.InvoiceID = inv.ID
	}
	if _, err := s.settle(ctx, r, cenv, inv, paid, settleOptions{aggregate: true}); err != nil {
		return nil, err
	}
	sections := make([]kernel.CustomSectionResource, len(contracts))
	for i, ct := range contracts {
		sections[i] = kernel.SubscriptionSectionResource(ct)
	}
	if err := s.applyCustomSections(ctx, r, cenv, inv, nil, sections...); err != nil {
		return nil, err
	}
	inv.PaymentStatus = core.PaymentStatusSucceeded
	inv.UpdatedAt = s.d.Now()
	if err := r.Invoices.Update(ctx, inv); err != nil {
		return nil, fmt.Errorf("save invoice %s: %w", inv.ID, err)
	}
	return inv, nil
}

// publishAdvanceCharges finalizes the generating advance charges invoice
// inv, closed when the customer does not finalize a zero-amount invoice,
// and, unless closed, publishes it: invoice.created with its activity
// log, the manual payment of its total and its documents (lago
// Invoices::FinalizeAndPublishAdvanceChargesService).
//
// source: app/services/invoices/finalize_and_publish_advance_charges_service.rb:12-30
func (s *Service) publishAdvanceCharges(ctx context.Context, r port.Repos, cenv *kernel.CustomerEnv, inv *invoice.Invoice) error {
	if inv.Status == invoice.StatusGenerating {
		if err := s.conclude(ctx, r, cenv, inv, kindAdvanceCharges, settled{}, false); err != nil {
			return err
		}
	}
	if inv.Status != invoice.StatusFinalized {
		return nil
	}
	if err := s.announce(ctx, r, inv, createdEvent(inv), false); err != nil {
		return err
	}
	return enqueueAdvanceChargesPayment(ctx, r, s.d.Now(), inv)
}

// enqueueAdvanceChargesPayment enqueues the manual payment of the
// published advance charges invoice inv.
func enqueueAdvanceChargesPayment(ctx context.Context, r port.Repos, now time.Time, inv *invoice.Invoice) error {
	return kernel.Enqueue(ctx, r, inv.OrganizationID, kernel.JobRecordAdvanceChargesPayment, kernel.InvoiceArgs{InvoiceID: inv.ID}, "invoice:"+inv.ID.String(), now)
}
