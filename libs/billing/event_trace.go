package billing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/event"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// The event deletion API and the event trace are a Tanvo addition:
// lago-api neither deletes events nor explains their billing.

// CodeEventInvoiced refuses the deletion of an event an invoice other
// than a draft already bills: billed in advance, or in a billed charges
// period.
const CodeEventInvoiced = "event_invoiced"

// EventRemover deletes events from the event store of their
// organization (apps/server adapts libs/eventstore's Deleter).
type EventRemover interface {
	// RemoveEvent deletes the event with the transaction ID of the
	// external subscription; the transaction ID stays taken. An unknown
	// event is no error.
	RemoveEvent(ctx context.Context, org core.OrganizationID, externalSubscriptionID, transactionID string) error
}

// WithEventRemover deletes the events of [Engine.DeleteEvent] from the
// event store with r.
func WithEventRemover(r EventRemover) Option {
	return func(e *Engine) { e.remover = r }
}

// EventBilling is how an event is billed.
type EventBilling string

// EventBilling values.
const (
	// EventBilled: an invoice other than a draft bills the event.
	EventBilled EventBilling = "billed"
	// EventOnDraft: a draft invoice bills the event.
	EventOnDraft EventBilling = "draft"
	// EventPending: a charge prices the event, in a period no invoice
	// bills yet.
	EventPending EventBilling = "pending"
	// EventNotBillable: nothing prices the event ([EventTrace.Reason]).
	EventNotBillable EventBilling = "not_billable"
)

// Reasons an event is not billable.
const (
	// ReasonMetricNotFound: no billable metric has the event's code.
	ReasonMetricNotFound = "metric_not_found"
	// ReasonMissingProperty: the event lacks the property the metric
	// aggregates.
	ReasonMissingProperty = "missing_property"
	// ReasonSubscriptionNotFound: no subscription has the event's
	// external subscription ID.
	ReasonSubscriptionNotFound = "subscription_not_found"
	// ReasonOutsideSubscription: no subscription with the external ID was
	// active at the event's timestamp.
	ReasonOutsideSubscription = "outside_subscription"
	// ReasonNoCharge: the subscription's plan has no charge on the
	// metric.
	ReasonNoCharge = "no_charge"
)

// EventTrace explains why an event is or is not billed.
type EventTrace struct {
	// Billing is how the event is billed.
	Billing EventBilling
	// Reason is why the event is not billable, empty otherwise.
	Reason string
	// MetricID is the metric of the event's code, zero when none.
	MetricID core.BillableMetricID
	// SubscriptionID is the subscription active at the event's
	// timestamp, zero when none.
	SubscriptionID core.SubscriptionID
	// ChargeIDs are the charges of the subscription's plan on the
	// metric.
	ChargeIDs []core.ChargeID
	// InvoiceID is the invoice that bills the event, zero when none.
	InvoiceID core.InvoiceID
	// FeeID is the fee that bills the event, zero when none.
	FeeID core.FeeID
}

// TraceEvent explains why event ev is or is not billed: its metric, its
// subscription at its timestamp, the charges on the metric, and the fee
// that bills it, in advance or for the charges period holding its
// timestamp.
func (e *Engine) TraceEvent(ctx context.Context, ev *event.Event) (*EventTrace, error) {
	var out *EventTrace
	err := e.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		out, err = traceEvent(ctx, r, ev)
		return err
	})
	return out, err
}

func traceEvent(ctx context.Context, r port.Repos, ev *event.Event) (*EventTrace, error) {
	org := ev.OrganizationID
	t := &EventTrace{Billing: EventNotBillable}
	m, err := r.Metrics.GetByCode(ctx, org, ev.Code)
	if errors.Is(err, core.ErrNotFound) {
		t.Reason = ReasonMetricNotFound
		return t, nil
	} else if err != nil {
		return nil, fmt.Errorf("load metric %q: %w", ev.Code, err)
	}
	t.MetricID = m.ID
	if m.AggregationType != catalog.AggregationTypeCount && m.Expression == nil && m.FieldName != nil && *m.FieldName != "" {
		if _, ok := ev.Properties[*m.FieldName]; !ok {
			t.Reason = ReasonMissingProperty
			return t, nil
		}
	}
	subs, err := r.Subscriptions.ListByExternalIDs(ctx, org, []string{ev.ExternalSubscriptionID}, "")
	if err != nil {
		return nil, fmt.Errorf("load subscriptions %q: %w", ev.ExternalSubscriptionID, err)
	}
	if len(subs) == 0 {
		t.Reason = ReasonSubscriptionNotFound
		return t, nil
	}
	sub := activeAt(subs, ev.Timestamp)
	if sub == nil {
		t.Reason = ReasonOutsideSubscription
		return t, nil
	}
	t.SubscriptionID = sub.ID
	charges, err := r.Charges.ListByPlan(ctx, org, sub.PlanID)
	if err != nil {
		return nil, fmt.Errorf("load charges of plan %s: %w", sub.PlanID, err)
	}
	for _, c := range charges {
		if c.BillableMetricID == m.ID && c.DeletedAt == nil {
			t.ChargeIDs = append(t.ChargeIDs, c.ID)
		}
	}
	if len(t.ChargeIDs) == 0 {
		t.Reason = ReasonNoCharge
		return t, nil
	}
	t.Billing = EventPending
	f, inv, err := billingFee(ctx, r, ev)
	if err != nil || f == nil {
		return t, err
	}
	t.FeeID, t.InvoiceID, t.Billing = f.ID, f.InvoiceID, EventBilled
	if inv != nil && inv.Status == invoice.StatusDraft {
		t.Billing = EventOnDraft
	}
	return t, nil
}

// activeAt returns the subscription of subs that was active at ts, the
// latest started when several were.
func activeAt(subs []*subscription.Subscription, ts time.Time) *subscription.Subscription {
	var out *subscription.Subscription
	for _, s := range subs {
		if s.StartedAt == nil || s.StartedAt.After(ts) || (s.TerminatedAt != nil && !s.TerminatedAt.After(ts)) {
			continue
		}
		if out == nil || s.StartedAt.After(*out.StartedAt) {
			out = s
		}
	}
	return out
}

// billingFee returns the fee that bills ev and its invoice (nil for an
// in-advance fee not invoiced yet): the in-advance fee of its
// transaction, else the charge fee of its metric whose charges period
// holds its timestamp, invoices other than drafts first. It returns nil
// when no fee bills ev.
func billingFee(ctx context.Context, r port.Repos, ev *event.Event) (*invoice.Fee, *invoice.Invoice, error) {
	org := ev.OrganizationID
	var found []*invoice.Fee
	for _, f := range []invoice.FeeFilter{
		{SubscriptionExternalID: ev.ExternalSubscriptionID, EventTransactionID: ev.TransactionID},
		{SubscriptionExternalID: ev.ExternalSubscriptionID, BillableMetricCode: ev.Code, Types: []core.FeeType{core.FeeTypeCharge}},
	} {
		fees, err := allFees(ctx, r, org, f)
		if err != nil {
			return nil, nil, err
		}
		for _, fee := range fees {
			if f.EventTransactionID != "" || covers(fee, ev.Timestamp) {
				found = append(found, fee)
			}
		}
	}
	var best *invoice.Fee
	var bestInv *invoice.Invoice
	for _, f := range found {
		var inv *invoice.Invoice
		if !f.InvoiceID.IsZero() {
			var err error
			if inv, err = r.Invoices.Get(ctx, org, f.InvoiceID); err != nil {
				return nil, nil, fmt.Errorf("load invoice %s: %w", f.InvoiceID, err)
			}
			if inv.Status == invoice.StatusVoided {
				continue
			}
		}
		if best == nil || (bestInv != nil && bestInv.Status == invoice.StatusDraft && (inv == nil || inv.Status != invoice.StatusDraft)) {
			best, bestInv = f, inv
		}
	}
	return best, bestInv, nil
}

// covers reports whether the charges period of fee f holds ts.
func covers(f *invoice.Fee, ts time.Time) bool {
	p := f.Properties
	return !p.ChargesFrom.IsZero() && !ts.Before(p.ChargesFrom) && ts.Before(p.ChargesTo)
}

func allFees(ctx context.Context, r port.Repos, org core.OrganizationID, f invoice.FeeFilter) ([]*invoice.Fee, error) {
	var out []*invoice.Fee
	page := core.PageRequest{Size: core.MaxPageSize}
	for {
		p, err := r.Fees.List(ctx, org, f, page)
		if err != nil {
			return nil, fmt.Errorf("list fees: %w", err)
		}
		out = append(out, p.Items...)
		if p.NextToken == "" {
			return out, nil
		}
		page.Token = p.NextToken
	}
}

// DeleteEvent deletes event ev: from the event store, then, in one
// transaction, from the raw event log (a soft deletion: the transaction ID
// stays taken), logging event.deleted. An event an invoice other than a
// draft bills is refused with [CodeEventInvoiced]; one on a draft is
// deleted, and the draft's next refresh drops it.
func (e *Engine) DeleteEvent(ctx context.Context, ev *event.Event) error {
	if e.remover == nil {
		return errors.New("billing: delete event: no event remover")
	}
	org := ev.OrganizationID
	var sub *subscription.Subscription
	err := e.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		f, inv, err := billingFee(ctx, r, ev)
		if err != nil {
			return err
		}
		if f != nil && (inv == nil || inv.Status != invoice.StatusDraft) {
			return core.NewRuleError(CodeEventInvoiced, "an invoice already bills the event")
		}
		subs, err := r.Subscriptions.ListByExternalIDs(ctx, org, []string{ev.ExternalSubscriptionID}, "")
		if err != nil {
			return fmt.Errorf("load subscriptions %q: %w", ev.ExternalSubscriptionID, err)
		}
		sub = activeAt(subs, ev.Timestamp)
		if sub == nil && len(subs) > 0 {
			sub = slices.MaxFunc(subs, func(a, b *subscription.Subscription) int { return a.CreatedAt.Compare(b.CreatedAt) })
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete event %q: %w", ev.TransactionID, err)
	}
	if err := e.remover.RemoveEvent(ctx, org, ev.ExternalSubscriptionID, ev.TransactionID); err != nil {
		return fmt.Errorf("delete event %q: %w", ev.TransactionID, err)
	}
	err = e.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		// Organizations ingesting through Kafka keep no raw event log.
		if err := r.Events.Delete(ctx, org, ev.ExternalSubscriptionID, ev.TransactionID, e.d.Now()); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
		c := kernel.Change{
			Type: auditlog.ActivityEventDeleted, OrganizationID: org, ResourceType: auditlog.ResourceEvent, ResourceID: ev.ID.UUID(),
			Object: ev, ExternalSubscriptionID: ev.ExternalSubscriptionID,
		}
		if sub != nil {
			c.CustomerID = sub.CustomerID
		}
		return e.d.LogChange(ctx, r, c)
	})
	if err != nil {
		return fmt.Errorf("delete event %q: %w", ev.TransactionID, err)
	}
	return nil
}
