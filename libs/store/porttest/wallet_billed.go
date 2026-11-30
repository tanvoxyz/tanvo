package porttest

import (
	"context"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// testWalletBilledMetricAmounts covers the per-metric billing split of
// outbound wallet transactions: stored as given, and summed per metric key
// and wallet for the invoices of a subscription since an instant.
//
// source: spec/services/event_destinations/wallet_amounts_service_spec.rb
func testWalletBilledMetricAmounts(t *testing.T, h Harness) {
	e := newEnv(t, h)
	_, be := e.org("Acme")
	p := invoiceFixtureParents(e, be)
	org, sub, otherSub := p.org, p.subscriptions[0], p.subscriptions[1]
	from := at(24 * time.Hour)

	var w1, w2, foreign *wallet.Wallet
	e.tx(func(ctx context.Context, r port.Repos) error {
		w1 = wallet.New(org, core.NewID[core.WalletID](e.ids), p.customers[0], invoiceEUR, money.MustParse("1"), now)
		w2 = wallet.New(org, core.NewID[core.WalletID](e.ids), p.customers[0], invoiceEUR, money.MustParse("1"), now)
		w2.Status, w2.TerminatedAt = wallet.StatusTerminated, ptr(now)
		foreign = wallet.New(org, core.NewID[core.WalletID](e.ids), p.customers[1], invoiceEUR, money.MustParse("1"), now)
		for _, w := range []*wallet.Wallet{w1, w2, foreign} {
			noErr(t, "Wallets.Create()", r.Wallets.Create(ctx, w))
		}
		return nil
	})
	metric := core.NewID[core.BillableMetricID](e.ids).String()
	targeted := wallet.MetricAmountKey(core.MustParseID[core.BillableMetricID](metric), "ops")

	// An invoice of sub with the given status, billing its charges from
	// charges or, for in_advance_charge, at the timestamp ts.
	invoiceOf := func(status invoice.Status, reason invoice.InvoicingReason, charges, ts time.Time) core.InvoiceID {
		inv := invoiceFixtureMinimal(e, p, now)
		inv.Status = status
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Invoices.Create()", r.Invoices.Create(ctx, inv))
			return r.InvoiceSubscriptions.Create(ctx, &invoice.Subscription{
				ID: core.NewID[core.InvoiceSubscriptionID](e.ids), OrganizationID: org, InvoiceID: inv.ID,
				SubscriptionID: sub, Reason: reason, Period: period.Period{From: charges, To: charges.Add(time.Hour)},
				ChargesPeriod: period.Period{From: charges, To: charges.Add(time.Hour)}, Timestamp: ts, CreatedAt: now,
			})
		})
		return inv.ID
	}
	periodic := invoiceOf(invoice.StatusFinalized, invoice.InvoicingReasonSubscriptionPeriodic, from, from)
	before := invoiceOf(invoice.StatusFinalized, invoice.InvoicingReasonSubscriptionPeriodic, at(time.Hour), at(2*time.Hour))
	// A pay-in-advance invoice records the previous period as its charges
	// period: it is matched on its timestamp.
	advance := invoiceOf(invoice.StatusFinalized, invoice.InvoicingReasonInAdvanceCharge, at(time.Hour), from.Add(time.Minute))
	voided := invoiceOf(invoice.StatusVoided, invoice.InvoicingReasonSubscriptionPeriodic, from, from)

	outbound := func(w *wallet.Wallet, inv core.InvoiceID, amounts wallet.BillableMetricAmounts) *wallet.Transaction {
		return &wallet.Transaction{
			ID: core.NewID[core.WalletTransactionID](e.ids), OrganizationID: org, WalletID: w.ID,
			TransactionType: wallet.TransactionTypeOutbound, TransactionStatus: wallet.TransactionStatusInvoiced,
			Status: wallet.SettlementStatusSettled, Source: wallet.TransactionSourceManual, Currency: invoiceEUR,
			Amount: 100, CreditAmount: money.MustParse("100"), Priority: 50, InvoiceID: inv, BillableMetricAmounts: amounts,
			CreatedAt: now, UpdatedAt: now,
		}
	}
	split := outbound(w1, periodic, wallet.BillableMetricAmounts{sub: {metric: 60, targeted: 15}, otherSub: {metric: 25}})
	txs := []*wallet.Transaction{
		split,
		outbound(w2, periodic, wallet.BillableMetricAmounts{sub: {metric: 7}}),
		outbound(w1, advance, wallet.BillableMetricAmounts{sub: {metric: 3}}),
		outbound(w1, before, wallet.BillableMetricAmounts{sub: {metric: 1000}}),
		outbound(w1, voided, wallet.BillableMetricAmounts{sub: {metric: 1000}}),
		outbound(foreign, periodic, wallet.BillableMetricAmounts{sub: {metric: 1000}}),
		outbound(w1, periodic, nil),
	}
	other, _ := e.org("Other")
	e.tx(func(ctx context.Context, r port.Repos) error {
		for _, x := range txs {
			noErr(t, "WalletTransactions.Create()", r.WalletTransactions.Create(ctx, x))
		}
		got, err := r.WalletTransactions.Get(ctx, org, split.ID)
		noErr(t, "Get()", err)
		equal(t, "Get() billable metric amounts", got.BillableMetricAmounts, split.BillableMetricAmounts)
		got, err = r.WalletTransactions.Get(ctx, org, txs[len(txs)-1].ID)
		noErr(t, "Get() without amounts", err)
		equal(t, "Get() without amounts", got.BillableMetricAmounts, wallet.BillableMetricAmounts(nil))

		sums, err := r.WalletTransactions.BilledMetricAmounts(ctx, org, p.customers[0], sub, from)
		noErr(t, "BilledMetricAmounts()", err)
		equal(t, "BilledMetricAmounts()", sums, map[string]map[core.WalletID]int64{
			metric:   {w1.ID: 63, w2.ID: 7},
			targeted: {w1.ID: 15},
		})
		sums, err = r.WalletTransactions.BilledMetricAmounts(ctx, org, p.customers[0], otherSub, from)
		noErr(t, "BilledMetricAmounts() of a subscription the invoices do not bill", err)
		equal(t, "BilledMetricAmounts() of a subscription the invoices do not bill", sums, map[string]map[core.WalletID]int64{})
		sums, err = r.WalletTransactions.BilledMetricAmounts(ctx, other.ID, p.customers[0], sub, from)
		noErr(t, "BilledMetricAmounts() of another organization", err)
		equal(t, "BilledMetricAmounts() of another organization", sums, map[string]map[core.WalletID]int64{})
		return nil
	})

	// The ongoing split of a wallet round-trips, empty by default.
	e.tx(func(ctx context.Context, r port.Repos) error {
		got, err := r.Wallets.Get(ctx, org, w1.ID)
		noErr(t, "Wallets.Get()", err)
		equal(t, "Wallets.Get() ongoing amounts by default", len(got.OngoingBillableMetricAmounts), 0)
		got.OngoingBillableMetricAmounts = wallet.OngoingBillableMetricAmounts{sub: {"2025-03-01T00:00:00Z": {metric: 12, targeted: 3}}}
		noErr(t, "Wallets.Update()", r.Wallets.Update(ctx, got))
		again, err := r.Wallets.Get(ctx, org, w1.ID)
		noErr(t, "Wallets.Get() after update", err)
		equal(t, "Wallets.Get() ongoing amounts", again.OngoingBillableMetricAmounts, got.OngoingBillableMetricAmounts)
		return nil
	})
}
