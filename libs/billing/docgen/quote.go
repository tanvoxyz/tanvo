package docgen

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/billing/quotes"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/quote"
)

// Quote is the data of a quote version's PDF, or of its order form's when
// OrderForm is set (a Tanvo addition: lago-api renders neither).
type Quote struct {
	Party
	// Quote is the quote.
	Quote quote.Quote
	// Version is the rendered version.
	Version quote.Version
	// OrderForm is the version's order form, nil for the quote's PDF.
	OrderForm *quote.OrderForm
	// MentionVariables are the raw values of the content's placeholders.
	MentionVariables json.RawMessage
	// PlanNames are the names of the quoted plans by code.
	PlanNames map[string]string
}

// QuotePDF renders the PDF of src, a quote version or an order form,
// issued by its billing entity to the quote's customer. The PDF is not
// stored: a draft changes, and an approved version is rendered the same
// each time. It fails with the rule [CodePDFUnavailable] unless
// [Service.PDFsEnabled].
func (s *Service) QuotePDF(ctx context.Context, org core.OrganizationID, src *quotes.Document) ([]byte, error) {
	if !s.PDFsEnabled() {
		return nil, core.NewRuleError(CodePDFUnavailable, "PDFs are not rendered by this installation")
	}
	d, err := inTx(ctx, s.d.Tx, func(ctx context.Context, r port.Repos) (*Quote, error) {
		l := &loader{s: s, r: r, org: org}
		p, err := l.party(ctx, src.BillingEntityID, src.Quote.CustomerID)
		if err != nil {
			return nil, err
		}
		return &Quote{
			Party: p, Quote: *src.Quote, Version: *src.Version, OrderForm: src.OrderForm,
			MentionVariables: src.MentionVariables, PlanNames: src.PlanNames,
		}, nil
	})
	if err != nil {
		return nil, err
	}
	body, err := s.render.QuotePDF(ctx, d)
	if err != nil {
		return nil, fmt.Errorf("render pdf of quote %s: %w", d.Quote.Number, err)
	}
	return body, nil
}
