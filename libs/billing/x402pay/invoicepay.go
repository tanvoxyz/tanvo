package x402pay

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// InvoicePaymentErrorKind is how an invoice payment link answers a
// refusal that is not a validation failure.
type InvoicePaymentErrorKind int

// InvoicePaymentErrorKind values.
const (
	// InvoicePaymentGone is an invoice the link can no longer pay
	// (lago's gone_failure, HTTP 410).
	InvoicePaymentGone InvoicePaymentErrorKind = iota + 1
	// InvoicePaymentConflict is an invoice with a payment in progress
	// (lago's conflict_failure, HTTP 409).
	InvoicePaymentConflict
)

// InvoicePaymentError is a refusal of an invoice payment link that is not
// a validation failure: the invoice is gone, or a payment of it is in
// progress.
type InvoicePaymentError struct {
	// Kind is the kind of refusal.
	Kind InvoicePaymentErrorKind
	// Code is the refusal's code.
	Code string
}

func (e *InvoicePaymentError) Error() string { return "x402 invoice payment: " + e.Code }

// Is matches [core.ErrConflict] for a conflict and [core.ErrNotAllowed]
// for an invoice that is gone.
func (e *InvoicePaymentError) Is(target error) bool {
	switch e.Kind {
	case InvoicePaymentConflict:
		return target == core.ErrConflict
	case InvoicePaymentGone:
		return target == core.ErrNotAllowed
	}
	return false
}

func paymentPending() error {
	return &InvoicePaymentError{Kind: InvoicePaymentConflict, Code: CodeInvoicePaymentPending}
}

// CodeUnsupportedNetwork is a payment on no network of the challenge
// (payment_requirements).
const CodeUnsupportedNetwork = "unsupported_network"

// InvoiceChallenge returns the requirements of a payment of the amount
// due on inv through the connection it is bound to, one per network of
// the connection. An invoice [InvoicePaymentRefusal] refuses is an
// *InvoicePaymentError (gone when not payable, conflict while a payment is
// in progress), else a refusal on base; a bound connection that is
// missing or deleted a *core.NotFoundError of connection; one outside the
// organization's environment environment_not_enabled on connection_code;
// a facilitator failure a *ThirdPartyError.
//
// source: app/services/x402/invoices/generate_challenge_service.rb
func (s *Service) InvoiceChallenge(ctx context.Context, inv *invoice.Invoice) ([]Requirement, error) {
	var conn *x402.Connection
	var due int64
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cur, err := r.Invoices.Get(ctx, inv.OrganizationID, inv.ID)
		if err != nil {
			return fmt.Errorf("get invoice: %w", err)
		}
		code, err := InvoicePaymentRefusal(ctx, r, cur)
		if err != nil {
			return err
		}
		switch code {
		case "":
		case CodeInvoiceNotPayable:
			return &InvoicePaymentError{Kind: InvoicePaymentGone, Code: code}
		case CodeInvoicePaymentPending:
			return &InvoicePaymentError{Kind: InvoicePaymentConflict, Code: code}
		default:
			return refusal(code)
		}
		if conn, err = boundConnection(ctx, r, cur); err != nil {
			return err
		}
		due = cur.TotalDueAmount()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.PaymentRequirements(ctx, conn, due)
}

// boundConnection returns the live connection inv is bound to, in the
// organization's environment.
func boundConnection(ctx context.Context, r port.Repos, inv *invoice.Invoice) (*x402.Connection, error) {
	if inv.X402ConnectionID.IsZero() {
		return nil, core.NotFound("connection")
	}
	c, err := r.X402Connections.Get(ctx, inv.OrganizationID, inv.X402ConnectionID)
	if errors.Is(err, core.ErrNotFound) || err == nil && c.DeletedAt != nil {
		return nil, core.NotFound("connection")
	}
	if err != nil {
		return nil, fmt.Errorf("get x402 connection: %w", err)
	}
	o, err := r.Organizations.Get(ctx, inv.OrganizationID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	if !c.EnvironmentEnabled(x402.EnvironmentOf(o.X402Mainnet)) {
		return nil, fieldError("connection_code", x402.CodeEnvironmentNotEnabled)
	}
	return c, nil
}

// PayInvoice settles payment, sent to the payment link of inv whose
// resource is resource, and records the payment of the invoice. A
// payment that is not an object is invalid_payment on payment. A payment
// a settled settlement of the invoice already holds is answered with that
// settlement, whatever the invoice became. Otherwise the payment is
// checked against a fresh [Service.InvoiceChallenge] (whose refusals it
// returns): its accepted network must be one of the challenge
// (unsupported_network on payment_requirements), and it is verified and
// settled against the challenge's requirement and resource, never its own
// terms, a bazaar extension dropped. A settlement left pending, or one a
// concurrent attempt holds, is a conflict *InvoicePaymentError; a link
// rebound to another connection meanwhile is a *core.NotFoundError of
// invoice; a facilitator failure a *ThirdPartyError; the other refusals
// are validation failures.
//
// source: app/services/x402/invoices/settle_service.rb
func (s *Service) PayInvoice(ctx context.Context, inv *invoice.Invoice, resource, payment x402.Object) (*x402.Settlement, error) {
	if payment == nil {
		return nil, fieldError("payment", x402.CodeInvalidPayment)
	}
	settled, err := s.invoiceSettlements(ctx, inv, x402.SettlementStatusSettled)
	if err != nil {
		return nil, err
	}
	for _, st := range settled {
		if d, err := x402.ComputeDigest(payment, st.Network, st.Asset); err == nil && d == st.PaymentDigest {
			return s.answerInvoiceReplay(ctx, st)
		}
	}
	requirements, err := s.InvoiceChallenge(ctx, inv)
	if err != nil {
		return nil, err
	}
	requirement := invoiceRequirement(payment, requirements)
	if requirement == nil {
		return nil, fieldError("payment_requirements", CodeUnsupportedNetwork)
	}
	var conn *x402.Connection
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cur, err := r.Invoices.Get(ctx, inv.OrganizationID, inv.ID)
		if err != nil {
			return fmt.Errorf("get invoice: %w", err)
		}
		conn, err = boundConnection(ctx, r, cur)
		return err
	})
	if err != nil {
		return nil, err
	}
	vp, err := s.Verify(ctx, conn, resetEnvelope(payment, resource), requirement)
	if err != nil {
		return nil, thirdParty(conn, err)
	}
	return s.settleInvoice(ctx, inv, vp)
}

// invoiceSettlements returns the settlements of inv in one of statuses,
// oldest first.
func (s *Service) invoiceSettlements(ctx context.Context, inv *invoice.Invoice, statuses ...x402.SettlementStatus) ([]*x402.Settlement, error) {
	var out []*x402.Settlement
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		all, err := r.X402Settlements.ListByInvoice(ctx, inv.OrganizationID, inv.ID)
		if err != nil {
			return fmt.Errorf("list x402 settlements of invoice: %w", err)
		}
		out = slices.DeleteFunc(all, func(st *x402.Settlement) bool { return !slices.Contains(statuses, st.Status) })
		return nil
	})
	return out, err
}

// invoiceRequirement is the challenge's requirement on the network the
// payment accepted, in the wire shape; on Solana it keeps the fee payer
// the payment's transaction was built for. Nil without one.
func invoiceRequirement(payment x402.Object, requirements []Requirement) x402.Object {
	accepted, ok := payment["accepted"].(map[string]any)
	if !ok {
		return nil
	}
	network, _ := accepted["network"].(string)
	i := slices.IndexFunc(requirements, func(r Requirement) bool { return string(r.Network) == network })
	if i < 0 {
		return nil
	}
	r := requirements[i]
	out := WireRequirement(r)
	if f, _ := r.Network.Family(); f == x402.FamilySVM {
		if extra, ok := accepted["extra"].(map[string]any); ok {
			out["extra"] = map[string]any{"feePayer": extra["feePayer"]}
		}
	}
	return out
}

// resetEnvelope is the payment with the challenge's resource and without
// a bazaar extension.
func resetEnvelope(payment, resource x402.Object) x402.Object {
	out := maps.Clone(payment)
	out["resource"] = resource
	if ext, ok := payment["extensions"].(map[string]any); ok {
		ext = maps.Clone(ext)
		delete(ext, "bazaar")
		out["extensions"] = ext
	}
	return out
}

// settleInvoice settles the verified payment of inv and records the
// payment of a settled one.
func (s *Service) settleInvoice(ctx context.Context, inv *invoice.Invoice, vp *VerifiedPayment) (*x402.Settlement, error) {
	res, err := s.Settle(ctx, SettleInput{Payment: vp, Kind: x402.SettlementKindInvoicePayment, Invoice: inv})
	if err != nil {
		return s.answerInvoiceFailure(ctx, inv, vp, err)
	}
	if res.Outcome != OutcomeSettled {
		return s.answerInvoice(res.Settlement)
	}
	finished, err := s.FinishPayment(ctx, res.Settlement, res.TransactionHash)
	if err != nil {
		// The reconciliation records the payment later: until then it is in
		// progress, as Lago answers a finish it rolled back.
		s.log.WarnContext(ctx, "x402 invoice payment failed", "organization_id", inv.OrganizationID.String(),
			"reason", "finish_failed", "network", vp.Network().String(), "error", err.Error())
		return nil, paymentPending()
	}
	return s.answerInvoice(finished.Settlement)
}

// answerInvoiceFailure answers a refused settle: a payment a concurrent
// call recorded is answered as a replay, a rebound link as unknown, a
// payment in progress as a conflict.
func (s *Service) answerInvoiceFailure(ctx context.Context, inv *invoice.Invoice, vp *VerifiedPayment, err error) (*x402.Settlement, error) {
	codes := make([]string, 0, 1)
	for _, fe := range core.FieldErrors(err) {
		codes = append(codes, fe.Code)
	}
	if slices.Contains(codes, raceCodes[x402.RulePaymentDigest]) || slices.Contains(codes, CodeInvoicePaymentPending) {
		live, lerr := s.invoiceSettlements(ctx, inv, x402.SettlementStatusPending, x402.SettlementStatusSettled)
		if lerr != nil {
			return nil, lerr
		}
		if i := slices.IndexFunc(live, func(st *x402.Settlement) bool { return st.PaymentDigest == vp.PaymentDigest }); i >= 0 {
			return s.answerInvoiceReplay(ctx, live[i])
		}
	}
	switch {
	case slices.Contains(codes, CodeX402ConnectionChanged):
		return nil, core.NotFound("invoice")
	case slices.Contains(codes, CodeInvoicePaymentPending):
		return nil, paymentPending()
	}
	return nil, thirdParty(vp.Connection, err)
}

// answerInvoiceReplay answers the settlement a payment already holds.
func (s *Service) answerInvoiceReplay(ctx context.Context, st *x402.Settlement) (*x402.Settlement, error) {
	s.log.InfoContext(ctx, "x402 invoice payment replay", "organization_id", st.OrganizationID.String(),
		"status", st.Status.String(), "network", st.Network.String())
	return s.answerInvoice(st)
}

// answerInvoice answers a settled settlement; any other is a payment in
// progress.
func (s *Service) answerInvoice(st *x402.Settlement) (*x402.Settlement, error) {
	if st.Status != x402.SettlementStatusSettled {
		return nil, paymentPending()
	}
	return st, nil
}
