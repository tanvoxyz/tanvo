package rpc

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/tanvoxyz/tanvo/libs/billing/contracts"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	subscriptionv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/subscription/v1"
)

// Reasons of a tax provider's failure during a request answered at once.
const (
	// ReasonTaxProviderError: the tax provider failed (lago's
	// third_party_failure! rendered as provider_error).
	ReasonTaxProviderError = "provider_error"
	// ReasonTooManyProviderRequests: the tax provider's rate limit is
	// reached (lago's too_many_provider_requests).
	ReasonTooManyProviderRequests = "too_many_provider_requests"
)

// GetContractUsage implements ContractService.GetContractUsage (lago
// Api::V2::Contracts::UsageController#current,
// Contracts::CurrentUsageService): taxes apply unless apply_taxes is
// false; rate_card_code, product_code, product_filter_code and
// product_type narrow the rate cards.
func (s *Contracts) GetContractUsage(ctx context.Context, req *subscriptionv1.GetContractUsageRequest) (*subscriptionv1.GetContractUsageResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	in := contracts.UsageInput{
		SkipTaxes: req.HasApplyTaxes() && !req.GetApplyTaxes(),
		Filters: contracts.UsageFilters{
			RateCardCode:      req.GetRateCardCode(),
			ProductCode:       req.GetProductCode(),
			ProductFilterCode: req.GetProductFilterCode(),
			ProductType:       productTypes.Core(req.GetProductType()),
		},
	}
	u, err := s.svc.Usage(ctx, p.OrganizationID, req.GetExternalId(), in)
	if err != nil {
		return nil, contractUsageError(ctx, err)
	}
	return subscriptionv1.GetContractUsageResponse_builder{Usage: contractUsageProto(u)}.Build(), nil
}

// contractUsageError maps a current usage failure: a tax provider's rate
// limit is ResourceExhausted too_many_provider_requests, any other
// failure of the provider (a refusal, contention, a transient error)
// FailedPrecondition provider_error,
// both naming the provider without its message (lago
// Contracts::CurrentUsageService rescues); anything else is
// [contractError].
//
// source: app/services/contracts/current_usage_service.rb:42-65
func contractUsageError(ctx context.Context, err error) error {
	tf, ok := errors.AsType[*kernel.TaxProviderFailure](err)
	if !ok {
		return contractError(ctx, "", err)
	}
	code, reason, msg := connect.CodeFailedPrecondition, ReasonTaxProviderError, "tax provider error"
	if errors.Is(err, integration.ErrRequestLimit) {
		code, reason, msg = connect.CodeResourceExhausted, ReasonTooManyProviderRequests, "too many tax provider requests"
	}
	e := connect.NewError(code, msg)
	info := &errdetails.ErrorInfo{Reason: reason, Domain: ErrorDomain, Metadata: map[string]string{"provider_name": tf.Provider}}
	if d, derr := connectproto.NewErrorDetail(info); derr == nil {
		e = e.WithDetail(d)
	}
	return e
}

// contractUsageProto converts a contract's current usage (lago
// V2::ContractUsageSerializer).
//
// source: app/serializers/v2/contract_usage_serializer.rb, app/serializers/v2/rate_card_usage_serializer.rb
func contractUsageProto(u *contracts.Usage) *subscriptionv1.ContractUsage {
	c := u.Currency
	b := subscriptionv1.ContractUsage_builder{
		ExternalContractId: new(u.Contract.ExternalID),
		ExternalCustomerId: new(u.Customer.ExternalID),
		Amount:             Money(u.Amount, c),
		TaxesAmount:        Money(u.TaxesAmount, c),
		TotalAmount:        Money(u.TotalAmount, c),
	}
	for i := range u.RateCards {
		b.RateCards = append(b.RateCards, rateCardUsageProto(&u.RateCards[i]))
	}
	return b.Build()
}

// rateCardUsageProto converts one rate card's usage.
func rateCardUsageProto(u *contracts.RateCardUsage) *subscriptionv1.RateCardUsage {
	seg := u.Segment
	source := subscriptionv1.RateSource_RATE_SOURCE_RATE
	if u.RateSource() == contracts.RateSourcePhaseOverride {
		source = subscriptionv1.RateSource_RATE_SOURCE_PHASE_OVERRIDE
	}
	b := subscriptionv1.RateCardUsage_builder{
		RateCardCode:       new(u.RateCard.Code),
		RateCardName:       new(u.RateCard.Name),
		ProductCode:        new(u.Product.Code),
		ProductName:        new(u.Product.Name),
		InvoiceDisplayName: new(u.InvoiceDisplayName()),
		ProductType:        new(productTypes.Proto(u.Product.ProductType)),
		BillingTiming:      new(billingTimings.Proto(u.RateCard.BillingTiming)),
		RateSource:         &source,
		RateModel:          new(chargeModels.Proto(seg.RateModel)),
		RateProperties:     catalogPropertiesProto(seg.RateModel, seg.RateProperties),
		Units:              new(u.Units().String()),
		EventsCount:        new(u.EventsCount()),
		Amount:             Money(u.Amount(), seg.Currency),
		TaxesAmount:        Money(u.TaxesAmount(), seg.Currency),
		From:               Timestamp(seg.StartedAt),
		To:                 Timestamp(seg.EndedAt),
	}
	if u.Category != nil {
		b.ProductCategoryCode, b.ProductCategoryName = new(u.Category.Code), new(u.Category.Name)
	}
	if u.Filter != nil {
		b.ProductFilterCode, b.ProductFilterName = new(u.Filter.Code), new(u.Filter.Name)
	}
	if u.Metric != nil {
		b.BillableMetricCode = new(u.Metric.Code)
	}
	if u.Phase != nil {
		b.RatePhaseCode, b.RatePhaseName = new(u.Phase.Code), u.Phase.Name
	}
	return b.Build()
}
