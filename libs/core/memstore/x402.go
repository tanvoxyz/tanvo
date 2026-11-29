package memstore

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// x402Data holds x402 connections, settlements and sign-in nonces.
type x402Data struct {
	connections *table[core.X402ConnectionID, x402.Connection]
	settlements *table[core.X402SettlementID, x402.Settlement]
	nonces      *table[signInNonceKey, x402.SignInNonce]
}

// signInNonceKey is the unique key of a sign-in nonce.
type signInNonceKey struct{ org, address, nonce string }

func (k signInNonceKey) String() string { return k.org + "/" + k.address + "/" + k.nonce }

func (k signInNonceKey) Compare(o signInNonceKey) int { return strings.Compare(k.String(), o.String()) }

func newX402Data() *x402Data {
	return &x402Data{
		connections: newTable[core.X402ConnectionID](func(c x402.Connection) x402.Connection {
			c.Networks = slices.Clone(c.Networks)
			c.AllowedOrigins = slices.Clone(c.AllowedOrigins)
			c.PayoutAddresses = maps.Clone(c.PayoutAddresses)
			c.Secrets = slices.Clone(c.Secrets)
			c.DeletedAt = clonePtr(c.DeletedAt)
			return c
		}),
		settlements: newTable[core.X402SettlementID](func(s x402.Settlement) x402.Settlement {
			if s.SettledAmountAtomic != nil {
				s.SettledAmountAtomic = new(big.Int).Set(s.SettledAmountAtomic)
			}
			s.TransactionHash = clonePtr(s.TransactionHash)
			s.ReconcileAfter = clonePtr(s.ReconcileAfter)
			s.ErrorReason = clonePtr(s.ErrorReason)
			s.PurchaseSettings = cloneObject(s.PurchaseSettings)
			s.Payload = cloneObject(s.Payload)
			return s
		}),
		nonces: newTable[signInNonceKey, x402.SignInNonce](nil),
	}
}

func (d *x402Data) snapshot() *x402Data {
	return &x402Data{connections: d.connections.snapshot(), settlements: d.settlements.snapshot(), nonces: d.nonces.snapshot()}
}

// cloneObject deep-copies a JSON object.
func cloneObject(o x402.Object) x402.Object {
	if o == nil {
		return nil
	}
	c, _ := cloneJSONValue(o).(x402.Object)
	return c
}

func cloneJSONValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := make(map[string]any, len(v))
		for k, x := range v {
			c[k] = cloneJSONValue(x)
		}
		return c
	case []any:
		c := make([]any, len(v))
		for i, x := range v {
			c[i] = cloneJSONValue(x)
		}
		return c
	default:
		return v
	}
}

// x402ConnectionRepo implements x402.ConnectionRepository.
type x402ConnectionRepo struct{ d *x402Data }

var _ x402.ConnectionRepository = x402ConnectionRepo{}

func (r x402ConnectionRepo) check(c *x402.Connection) error {
	if c.DeletedAt == nil && r.d.connections.any(func(x *x402.Connection) bool {
		return x.ID != c.ID && x.OrganizationID == c.OrganizationID && x.DeletedAt == nil && x.Code == c.Code
	}) {
		return conflict("x402_connection", "code")
	}
	return nil
}

func (r x402ConnectionRepo) Create(_ context.Context, c *x402.Connection) error {
	if r.d.connections.has(c.ID) {
		return conflict("x402_connection", "id")
	}
	if err := r.check(c); err != nil {
		return err
	}
	r.d.connections.put(c.ID, *c)
	return nil
}

func (r x402ConnectionRepo) Update(_ context.Context, c *x402.Connection) error {
	cur, ok := r.d.connections.get(c.ID)
	if !ok || cur.OrganizationID != c.OrganizationID {
		return notFound("x402_connection", c.ID)
	}
	if err := r.check(c); err != nil {
		return err
	}
	r.d.connections.put(c.ID, *c)
	return nil
}

func (r x402ConnectionRepo) Get(_ context.Context, org core.OrganizationID, id core.X402ConnectionID) (*x402.Connection, error) {
	c, ok := r.d.connections.get(id)
	if !ok || c.OrganizationID != org {
		return nil, notFound("x402_connection", id)
	}
	return c, nil
}

func (r x402ConnectionRepo) Lock(ctx context.Context, org core.OrganizationID, id core.X402ConnectionID) (*x402.Connection, error) {
	return r.Get(ctx, org, id)
}

func (r x402ConnectionRepo) List(_ context.Context, org core.OrganizationID, page core.PageRequest) (core.Page[*x402.Connection], error) {
	rows := r.d.connections.find(func(x *x402.Connection) bool { return x.OrganizationID == org && x.DeletedAt == nil })
	return paginateRecent(rows, func(x *x402.Connection) (time.Time, uuid.UUID) { return x.CreatedAt, x.ID.UUID() }, page)
}

func (r x402ConnectionRepo) GetByCode(_ context.Context, org core.OrganizationID, code string) (*x402.Connection, error) {
	c, ok := r.d.connections.first(func(x *x402.Connection) bool {
		return x.OrganizationID == org && x.DeletedAt == nil && x.Code == code
	})
	if !ok {
		return nil, notFound("x402_connection", stringer(code))
	}
	return c, nil
}

// x402SettlementRepo implements x402.SettlementRepository.
type x402SettlementRepo struct{ d *x402Data }

var _ x402.SettlementRepository = x402SettlementRepo{}

// check enforces the unique rules of the x402_settlements indexes.
func (r x402SettlementRepo) check(s *x402.Settlement) error {
	other := func(pred func(x *x402.Settlement) bool) bool {
		return r.d.settlements.any(func(x *x402.Settlement) bool { return x.ID != s.ID && pred(x) })
	}
	live := func(x *x402.Settlement) bool {
		return x.Status == x402.SettlementStatusPending || x.Status == x402.SettlementStatusSettled
	}
	switch {
	case live(s) && other(func(x *x402.Settlement) bool { return live(x) && x.PaymentDigest == s.PaymentDigest }):
		return &x402.ConflictError{Rule: x402.RulePaymentDigest}
	case s.TransactionHash != nil && other(func(x *x402.Settlement) bool {
		return x.TransactionHash != nil && *x.TransactionHash == *s.TransactionHash && x.Network == s.Network
	}):
		return &x402.ConflictError{Rule: x402.RuleTransactionHash}
	case s.Kind == x402.SettlementKindCreditPurchase && s.Status == x402.SettlementStatusPending && other(func(x *x402.Settlement) bool {
		return x.OrganizationID == s.OrganizationID && x.Kind == x402.SettlementKindCreditPurchase &&
			x.Status == x402.SettlementStatusPending && x.PayerAddress == s.PayerAddress
	}):
		return &x402.ConflictError{Rule: x402.RulePendingCreditPurchasePayer}
	case s.Status == x402.SettlementStatusPending && !s.InvoiceID.IsZero() && other(func(x *x402.Settlement) bool {
		return x.OrganizationID == s.OrganizationID && x.Status == x402.SettlementStatusPending && x.InvoiceID == s.InvoiceID
	}):
		return &x402.ConflictError{Rule: x402.RulePendingInvoice}
	case !s.WalletTransactionID.IsZero() && other(func(x *x402.Settlement) bool {
		return x.OrganizationID == s.OrganizationID && x.WalletTransactionID == s.WalletTransactionID
	}):
		return &x402.ConflictError{Rule: x402.RuleWalletTransaction}
	case !s.PaymentID.IsZero() && other(func(x *x402.Settlement) bool {
		return x.OrganizationID == s.OrganizationID && x.PaymentID == s.PaymentID
	}):
		return &x402.ConflictError{Rule: x402.RulePayment}
	}
	return nil
}

func (r x402SettlementRepo) Create(_ context.Context, s *x402.Settlement) error {
	if r.d.settlements.has(s.ID) {
		return conflict("x402_settlement", "id")
	}
	if err := r.check(s); err != nil {
		return err
	}
	r.d.settlements.put(s.ID, *s)
	return nil
}

func (r x402SettlementRepo) Update(_ context.Context, s *x402.Settlement) error {
	cur, ok := r.d.settlements.get(s.ID)
	if !ok || cur.OrganizationID != s.OrganizationID {
		return notFound("x402_settlement", s.ID)
	}
	next := *cur
	next.CustomerID, next.SubscriptionID = s.CustomerID, s.SubscriptionID
	next.WalletTransactionID, next.PaymentID = s.WalletTransactionID, s.PaymentID
	next.Status, next.SettledBy = s.Status, s.SettledBy
	next.TransactionHash, next.ReconcileAfter = s.TransactionHash, s.ReconcileAfter
	next.Payload, next.ErrorReason, next.UpdatedAt = s.Payload, s.ErrorReason, s.UpdatedAt
	if err := r.check(&next); err != nil {
		return err
	}
	r.d.settlements.put(s.ID, next)
	return nil
}

func (r x402SettlementRepo) Get(_ context.Context, org core.OrganizationID, id core.X402SettlementID) (*x402.Settlement, error) {
	s, ok := r.d.settlements.get(id)
	if !ok || s.OrganizationID != org {
		return nil, notFound("x402_settlement", id)
	}
	return s, nil
}

// Lock is [x402SettlementRepo.Get]: memstore transactions are
// serialized.
func (r x402SettlementRepo) Lock(ctx context.Context, org core.OrganizationID, id core.X402SettlementID) (*x402.Settlement, error) {
	return r.Get(ctx, org, id)
}

func (r x402SettlementRepo) GetByWalletTransaction(_ context.Context, org core.OrganizationID, customer core.CustomerID, wt core.WalletTransactionID) (*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && s.CustomerID == customer && s.WalletTransactionID == wt
	})
	if len(rows) == 0 {
		return nil, notFound("x402_settlement", wt)
	}
	return rows[0], nil
}

func (r x402SettlementRepo) GetByPayment(_ context.Context, org core.OrganizationID, payment core.PaymentID) (*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && !payment.IsZero() && s.PaymentID == payment
	})
	if len(rows) == 0 {
		return nil, notFound("x402_settlement", payment)
	}
	return rows[0], nil
}

func (r x402SettlementRepo) GetByTransactionHash(_ context.Context, org core.OrganizationID, network x402.Network, hash string) (*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && s.Network == network && s.TransactionHash != nil && *s.TransactionHash == hash
	})
	if len(rows) == 0 {
		return nil, notFound("x402_settlement", stringer(hash))
	}
	return rows[0], nil
}

func (r x402SettlementRepo) GetLiveByDigest(_ context.Context, org core.OrganizationID, digest string) (*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && s.PaymentDigest == digest &&
			(s.Status == x402.SettlementStatusPending || s.Status == x402.SettlementStatusSettled)
	})
	if len(rows) == 0 {
		return nil, notFound("x402_settlement", stringer(digest))
	}
	return rows[0], nil
}

func (r x402SettlementRepo) PendingCreditPurchaseExists(_ context.Context, org core.OrganizationID, payer string) (bool, error) {
	return r.d.settlements.any(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && s.Kind == x402.SettlementKindCreditPurchase &&
			s.Status == x402.SettlementStatusPending && s.PayerAddress == payer
	}), nil
}

func (r x402SettlementRepo) ListByInvoice(_ context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool { return s.OrganizationID == org && s.InvoiceID == invoice })
	slices.SortStableFunc(rows, func(a, b *x402.Settlement) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	return rows, nil
}

func (r x402SettlementRepo) UnpaidInvoicePaymentExists(_ context.Context, org core.OrganizationID, invoice core.InvoiceID) (bool, error) {
	return r.d.settlements.any(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && s.InvoiceID == invoice && s.Status != x402.SettlementStatusFailed && s.PaymentID.IsZero()
	}), nil
}

func (r x402SettlementRepo) ListGrantRetryDue(_ context.Context, org core.OrganizationID, before time.Time) ([]*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && x402GrantRetry(s, before)
	})
	slices.SortStableFunc(rows, func(a, b *x402.Settlement) int {
		if c := a.UpdatedAt.Compare(b.UpdatedAt); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	return rows, nil
}

func (r x402SettlementRepo) ListPaymentRetryDue(_ context.Context, org core.OrganizationID, before time.Time) ([]*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && x402PaymentRetry(s, before)
	})
	slices.SortStableFunc(rows, func(a, b *x402.Settlement) int {
		if c := a.UpdatedAt.Compare(b.UpdatedAt); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	return rows, nil
}

func (r x402SettlementRepo) ListPendingReconciliation(_ context.Context, org core.OrganizationID, now time.Time) ([]*x402.Settlement, error) {
	rows := r.d.settlements.find(func(s *x402.Settlement) bool {
		return s.OrganizationID == org && x402ReconcileDue(s, now)
	})
	slices.SortStableFunc(rows, func(a, b *x402.Settlement) int {
		if c := a.ReconcileAfter.Compare(*b.ReconcileAfter); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	return rows, nil
}

// x402GrantRetry reports whether s is a settled credit purchase with no
// wallet transaction, last changed at or before before.
func x402GrantRetry(s *x402.Settlement, before time.Time) bool {
	return s.Kind == x402.SettlementKindCreditPurchase && s.Status == x402.SettlementStatusSettled &&
		s.WalletTransactionID.IsZero() && !s.UpdatedAt.After(before)
}

// x402PaymentRetry reports whether s is a settled invoice payment without
// its payment, last changed at or before before, and not given up.
func x402PaymentRetry(s *x402.Settlement, before time.Time) bool {
	return s.Kind == x402.SettlementKindInvoicePayment && s.Status == x402.SettlementStatusSettled &&
		s.PaymentID.IsZero() && (s.ErrorReason == nil || *s.ErrorReason != x402.ReasonPaymentNotRecorded) &&
		!s.UpdatedAt.After(before)
}

// x402ReconcileDue reports whether s is pending with its reconciliation
// time at or before now.
func x402ReconcileDue(s *x402.Settlement, now time.Time) bool {
	return s.Status == x402.SettlementStatusPending && s.ReconcileAfter != nil && !s.ReconcileAfter.After(now)
}

// x402SignInNonceRepo implements x402.SignInNonceRepository.
type x402SignInNonceRepo struct{ d *x402Data }

var _ x402.SignInNonceRepository = x402SignInNonceRepo{}

func (r x402SignInNonceRepo) Record(_ context.Context, n *x402.SignInNonce) (bool, error) {
	k := signInNonceKey{n.OrganizationID.String(), n.AgentAddress, n.Nonce}
	if r.d.nonces.has(k) {
		return false, nil
	}
	r.d.nonces.put(k, *n)
	return true, nil
}

func (r x402SignInNonceRepo) DeleteCreatedBefore(_ context.Context, org core.OrganizationID, before time.Time, limit int) (int, error) {
	expired := r.d.nonces.find(func(n *x402.SignInNonce) bool { return n.OrganizationID == org && n.CreatedAt.Before(before) })
	n := 0
	for _, x := range expired[:min(limit, len(expired))] {
		if r.d.nonces.del(signInNonceKey{x.OrganizationID.String(), x.AgentAddress, x.Nonce}) {
			n++
		}
	}
	return n, nil
}
