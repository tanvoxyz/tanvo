package quotes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/quote"
)

// Document is what the PDF of a quote version, or of its order form,
// prints. lago-api renders neither; Tanvo addition.
type Document struct {
	// Quote is the version's quote.
	Quote *quote.Quote
	// Version is the rendered version.
	Version *quote.Version
	// OrderForm is the version's order form, nil for the quote's PDF.
	OrderForm *quote.OrderForm
	// BillingEntityID is the issuer: the version's, the amended
	// subscription's, else the customer's (zero).
	BillingEntityID core.BillingEntityID
	// MentionVariables are the raw values of the content's placeholders:
	// those frozen at approval, else those of the moment.
	MentionVariables json.RawMessage
	// PlanNames are the names of the quoted plans by code.
	PlanNames map[string]string
}

// VersionDocument returns what version id of quote q prints.
func (s *Service) VersionDocument(ctx context.Context, org core.OrganizationID, q core.QuoteID, id core.QuoteVersionID) (*Document, error) {
	var out *Document
	err := s.read(ctx, func(ctx context.Context, r port.Repos) error {
		v, err := loadVersion(ctx, r, org, q, id)
		if err != nil {
			return err
		}
		out, err = s.document(ctx, r, v, nil)
		return err
	})
	return out, err
}

// OrderFormDocument returns what order form id prints.
func (s *Service) OrderFormDocument(ctx context.Context, org core.OrganizationID, id core.OrderFormID) (*Document, error) {
	var out *Document
	err := s.read(ctx, func(ctx context.Context, r port.Repos) error {
		f, err := r.OrderForms.Get(ctx, org, id)
		if err != nil {
			return notFound(err, "order_form")
		}
		v, err := loadVersion(ctx, r, org, core.QuoteID{}, f.QuoteVersionID)
		if err != nil {
			return err
		}
		out, err = s.document(ctx, r, v, f)
		return err
	})
	return out, err
}

func (s *Service) document(ctx context.Context, r port.Repos, v *quote.Version, f *quote.OrderForm) (*Document, error) {
	org := v.OrganizationID
	q, err := r.Quotes.Get(ctx, org, v.QuoteID)
	if err != nil {
		return nil, fmt.Errorf("load quote %s: %w", v.QuoteID, err)
	}
	d := &Document{Quote: q, Version: v, OrderForm: f, BillingEntityID: v.BillingEntityID, MentionVariables: v.MentionVariables, PlanNames: map[string]string{}}
	if d.BillingEntityID.IsZero() && q.OrderType == quote.OrderTypeSubscriptionAmendment && !q.SubscriptionID.IsZero() {
		sub, err := r.Subscriptions.Get(ctx, org, q.SubscriptionID)
		switch {
		case err == nil:
			d.BillingEntityID = amendedEntity(sub)
		case !errors.Is(err, core.ErrNotFound):
			return nil, fmt.Errorf("load subscription %s: %w", q.SubscriptionID, err)
		}
	}
	if !d.BillingEntityID.IsZero() {
		if _, err := r.BillingEntities.Get(ctx, org, d.BillingEntityID); errors.Is(err, core.ErrNotFound) {
			d.BillingEntityID = core.BillingEntityID{}
		} else if err != nil {
			return nil, fmt.Errorf("load billing entity %s: %w", d.BillingEntityID, err)
		}
	}
	if len(d.MentionVariables) == 0 {
		if d.MentionVariables, err = s.mentionVariables(ctx, r, q, v); err != nil {
			return nil, err
		}
	}
	for _, item := range objects(decodeItems(v.BillingItems)["plans"]) {
		id, err := core.ParseID[core.PlanID](stringOf(item["id"]))
		if err != nil {
			continue
		}
		p, err := r.Plans.Get(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, fmt.Errorf("load plan %s: %w", id, err)
		}
		d.PlanNames[p.Code] = p.Name
	}
	return d, nil
}
