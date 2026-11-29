package x402pay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// ErrNoFacilitator reports a facilitator call without [x402.Facilitators]
// or without a [Sealer] to open the connection's credentials.
var ErrNoFacilitator = errors.New("x402pay: no facilitator configured")

// Sealer encrypts the credentials kept at rest; a sealed value opens only
// for its organization.
type Sealer interface {
	// Seal encrypts plaintext for org.
	Seal(ctx context.Context, org core.OrganizationID, plaintext []byte) ([]byte, error)
	// Open decrypts a value sealed for org.
	Open(ctx context.Context, org core.OrganizationID, sealed []byte) ([]byte, error)
}

// Service runs x402 payments.
type Service struct {
	d            *kernel.Deps
	box          Sealer
	facilitators x402.Facilitators
	log          *slog.Logger
	seclog       SecurityLogger
	grants       Grants
	chains       x402.ChainReaders
	reservations x402.Reservations
	payments     InvoicePayments
}

// WithReservations sets the reservation counter of the gate checks,
// [kernel.Deps.X402Reservations] by default, and returns s; without one,
// a gate check asks the wallet to cover the headroom of calls.
func (s *Service) WithReservations(r x402.Reservations) *Service {
	s.reservations = r
	return s
}

// New returns the service over d; box opens the connections' credentials
// and facilitators reaches their facilitators (either nil makes every
// facilitator call fail with [ErrNoFacilitator]).
func New(d *kernel.Deps, box Sealer, facilitators x402.Facilitators) (*Service, error) {
	switch {
	case d == nil, d.Tx == nil:
		return nil, fmt.Errorf("%w: Tx", kernel.ErrMissingDependency)
	case d.Clock == nil:
		return nil, fmt.Errorf("%w: Clock", kernel.ErrMissingDependency)
	case d.IDs == nil:
		return nil, fmt.Errorf("%w: IDs", kernel.ErrMissingDependency)
	}
	log := d.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Service{d: d, box: box, facilitators: facilitators, log: log, reservations: d.X402Reservations}, nil
}

// facilitator opens the facilitator of c with its credentials.
//
// source: app/services/x402/facilitator/client.rb
func (s *Service) facilitator(ctx context.Context, c *x402.Connection) (x402.Facilitator, error) {
	if s.box == nil || s.facilitators == nil {
		return nil, ErrNoFacilitator
	}
	creds, err := s.credentials(ctx, c)
	if err != nil {
		return nil, err
	}
	f, err := s.facilitators.For(c.Facilitator, creds)
	if err != nil {
		return nil, fmt.Errorf("x402 connection %s facilitator: %w", c.ID, err)
	}
	return f, nil
}

// fieldError is a validation failure of one field.
func fieldError(field, code string) error {
	var v core.Validator
	v.Add(field, code)
	return v.Err()
}

// refusal is a refusal on the base field (lago's
// single_validation_failure).
func refusal(code string) error { return fieldError("base", code) }
