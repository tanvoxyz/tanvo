package x402pay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// Invoice payment refusals, the codes on base of an invoice an x402
// payment cannot pay.
const (
	// CodeInvoiceNotPayable is an invoice that is not finalized, is
	// already paid, or owes nothing.
	CodeInvoiceNotPayable = "invalid_invoice_status_or_payment_status"
	// CodeInvoiceCurrencyNotSupported is an invoice in another currency
	// than USD.
	CodeInvoiceCurrencyNotSupported = "invoice_currency_not_supported"
	// CodeInvoicePaymentPending is an invoice with an x402 payment in
	// progress.
	CodeInvoicePaymentPending = "invoice_payment_pending"
	// CodeX402ConnectionChanged is an invoice bound to another connection
	// than the one paid through.
	CodeX402ConnectionChanged = "x402_connection_changed"
	// CodeInvoiceBoundToMainnet is an invoice bound to a mainnet
	// connection that a testnet connection would take over.
	CodeInvoiceBoundToMainnet = "invoice_bound_to_mainnet"
)

// paymentTokenBytes is the length of a payment token before hex encoding
// (lago SecureRandom.hex(32)).
const paymentTokenBytes = 32

// InvoicePaymentRefusal returns why an x402 payment cannot pay inv, or ""
// when it can. In order: the invoice is not payable, it is not in USD,
// its customer has no active x402-enabled wallet, or a payment of it is in
// progress (a settlement that has not failed and records no payment, or
// a credit invoice with an x402 wallet transaction).
//
// source: app/models/invoice.rb x402_payment_refusal, x402_payment_in_progress?
func InvoicePaymentRefusal(ctx context.Context, r port.Repos, inv *invoice.Invoice) (string, error) {
	if inv.Status != invoice.StatusFinalized || inv.PaymentStatus == core.PaymentStatusSucceeded || inv.TotalDueAmount() <= 0 {
		return CodeInvoiceNotPayable, nil
	}
	if inv.Currency.String() != invoiceCurrency {
		return CodeInvoiceCurrencyNotSupported, nil
	}
	ws, err := r.Wallets.ListActiveForApplication(ctx, inv.OrganizationID, inv.CustomerID)
	if err != nil {
		return "", fmt.Errorf("list wallets: %w", err)
	}
	if !slices.ContainsFunc(ws, func(w *wallet.Wallet) bool { return w.X402Enabled }) {
		return CodeWalletNotX402Enabled, nil
	}
	pending, err := r.X402Settlements.UnpaidInvoicePaymentExists(ctx, inv.OrganizationID, inv.ID)
	if err != nil {
		return "", fmt.Errorf("x402 invoice payments: %w", err)
	}
	if pending {
		return CodeInvoicePaymentPending, nil
	}
	if inv.Type == invoice.TypeCredit {
		wts, err := r.WalletTransactions.ListByInvoice(ctx, inv.OrganizationID, inv.ID)
		if err != nil {
			return "", fmt.Errorf("list wallet transactions: %w", err)
		}
		if slices.ContainsFunc(wts, func(t *wallet.Transaction) bool { return t.Source == wallet.TransactionSourceX402 }) {
			return CodeInvoicePaymentPending, nil
		}
	}
	return "", nil
}

// MintPaymentLink binds invoice id of org to the live connection code and
// returns it with its payment token. A token already bound to that
// connection is kept; otherwise a new one is minted, so a link of
// another connection stops working.
//
// A blank code is value_is_mandatory on connection_code, an unknown one
// a *core.NotFoundError of connection, and one outside the
// organization's environment environment_not_enabled on connection_code.
// Under the invoice's lock, an invoice that [InvoicePaymentRefusal]
// refuses fails with the refusal on base, and a testnet connection
// taking over an invoice bound to a mainnet one, deleted or not, with
// invoice_bound_to_mainnet on connection_code; a missing or hidden
// invoice is a *core.NotFoundError of invoice.
//
// source: app/services/x402/invoices/mint_payment_link_service.rb
func (s *Service) MintPaymentLink(ctx context.Context, org core.OrganizationID, id core.InvoiceID, code string) (*invoice.Invoice, error) {
	if strings.TrimSpace(code) == "" {
		return nil, fieldError("connection_code", core.CodeRequired)
	}
	var out *invoice.Invoice
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if _, err := visibleInvoice(ctx, r, org, id); err != nil {
			return err
		}
		c, err := r.X402Connections.GetByCode(ctx, org, code)
		if errors.Is(err, core.ErrNotFound) {
			return core.NotFound("connection")
		}
		if err != nil {
			return fmt.Errorf("get x402 connection: %w", err)
		}
		o, err := r.Organizations.Get(ctx, org)
		if err != nil {
			return fmt.Errorf("get organization: %w", err)
		}
		if !c.EnvironmentEnabled(x402.EnvironmentOf(o.X402Mainnet)) {
			return fieldError("connection_code", x402.CodeEnvironmentNotEnabled)
		}
		if err := kernel.LockInvoice(ctx, r, org, id); err != nil {
			return err
		}
		// Read again under the lock: the invoice may have changed since.
		inv, err := visibleInvoice(ctx, r, org, id)
		if err != nil {
			return err
		}
		code, err := InvoicePaymentRefusal(ctx, r, inv)
		if err != nil {
			return err
		}
		if code != "" {
			return refusal(code)
		}
		down, err := downgrade(ctx, r, inv, c)
		if err != nil {
			return err
		}
		if down {
			return fieldError("connection_code", CodeInvoiceBoundToMainnet)
		}
		out = inv
		if inv.X402PaymentToken != nil && inv.X402ConnectionID == c.ID {
			return nil
		}
		token, err := newPaymentToken()
		if err != nil {
			return err
		}
		inv.X402PaymentToken, inv.X402ConnectionID = &token, c.ID
		inv.UpdatedAt = s.d.Clock.Now().UTC()
		if err := r.Invoices.Update(ctx, inv); err != nil {
			return fmt.Errorf("update invoice: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// visibleInvoice returns invoice id of org, or a *core.NotFoundError of
// invoice when it is missing or hidden.
func visibleInvoice(ctx context.Context, r port.Repos, org core.OrganizationID, id core.InvoiceID) (*invoice.Invoice, error) {
	inv, err := r.Invoices.Get(ctx, org, id)
	if errors.Is(err, core.ErrNotFound) || err == nil && !inv.Visible() {
		return nil, core.NotFound("invoice")
	}
	if err != nil {
		return nil, fmt.Errorf("get invoice: %w", err)
	}
	return inv, nil
}

// downgrade reports whether testnet connection c would take over inv
// from the mainnet connection it is bound to, deleted or not.
func downgrade(ctx context.Context, r port.Repos, inv *invoice.Invoice, c *x402.Connection) (bool, error) {
	if c.Mainnet() || inv.X402ConnectionID.IsZero() {
		return false, nil
	}
	bound, err := r.X402Connections.Get(ctx, inv.OrganizationID, inv.X402ConnectionID)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get bound x402 connection: %w", err)
	}
	return bound.Mainnet(), nil
}

// newPaymentToken returns 32 random bytes in lowercase hex.
func newPaymentToken() (string, error) {
	b := make([]byte, paymentTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("x402 payment token: %w", err)
	}
	return hex.EncodeToString(b), nil
}
