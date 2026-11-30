package rpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
)

// A tax provider's failure during current usage names the provider: its
// request limit is too_many_provider_requests, any other failure
// provider_error.
func TestContractUsageError(t *testing.T) {
	t.Parallel()
	limit := &integration.ProviderError{Provider: integration.ProviderAnrok, Kind: integration.KindRequestLimit}
	unavailable := &integration.ProviderError{Provider: integration.ProviderAnrok, Kind: integration.KindUnavailable}
	tests := []struct {
		source     string
		name       string
		err        error
		wantCode   connect.Code
		wantReason string
		wantName   string
	}{
		{
			source:   "spec/requests/api/v2/contracts/usage_controller_spec.rb:195",
			name:     "a refusal is a provider error",
			err:      fmt.Errorf("%w: %w", kernel.ErrTaxProvider, &kernel.TaxProviderFailure{Provider: "anrok", Err: &kernel.TaxProviderError{Code: "taxDateTooFarInFuture"}}),
			wantCode: connect.CodeFailedPrecondition, wantReason: ReasonTaxProviderError, wantName: "anrok",
		},
		{
			source:   "spec/requests/api/v2/contracts/usage_controller_spec.rb:249",
			name:     "a request limit is too many provider requests",
			err:      fmt.Errorf("compute taxes: %w", &kernel.TaxProviderFailure{Provider: "anrok", Err: fmt.Errorf("%w: %w", kernel.ErrTaxContention, limit)}),
			wantCode: connect.CodeResourceExhausted, wantReason: ReasonTooManyProviderRequests, wantName: "anrok",
		},
		{
			source:   "spec/requests/api/v2/contracts/usage_controller_spec.rb:233",
			name:     "a transient failure is a provider error",
			err:      fmt.Errorf("compute taxes: %w", &kernel.TaxProviderFailure{Provider: "anrok", Err: fmt.Errorf("%w: %w", kernel.ErrTaxContention, unavailable)}),
			wantCode: connect.CodeFailedPrecondition, wantReason: ReasonTaxProviderError, wantName: "anrok",
		},
		{
			source:   "spec/requests/api/v2/contracts/usage_controller_spec.rb:305",
			name:     "anything else maps as usual",
			err:      core.NotFound("contract"),
			wantCode: connect.CodeNotFound, wantReason: "contract_not_found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := contractUsageError(context.Background(), tt.err)
			ce, ok := errors.AsType[*connect.Error](got)
			if !ok || ce.Code() != tt.wantCode || ErrorReason(got) != tt.wantReason || ErrorMetadata(got)["provider_name"] != tt.wantName {
				t.Errorf("%s: error got = %v (reason %q, metadata %v), want = %s %s naming %q",
					tt.source, got, ErrorReason(got), ErrorMetadata(got), tt.wantCode, tt.wantReason, tt.wantName)
			}
		})
	}
}
