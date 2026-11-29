package wallets_test

import (
	"context"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402/x402test"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// TestUpdateX402 ports Wallets::ValidateX402Service: turning x402 on needs
// a USD wallet, the reservation counter and no recurring transaction
// rules after the update; an x402 wallet takes no new rules.
//
// source: spec/services/wallets/validate_x402_service_spec.rb
func TestUpdateX402(t *testing.T) {
	on, off := true, false
	monthly := []wallets.RuleInput{{Trigger: wallet.RecurringTriggerInterval, Interval: period.Monthly, PaidCredits: dec("20")}}
	eur := func(w *wallet.Wallet) { w.Currency = money.MustCurrency("EUR") }
	tests := []struct {
		name, source string
		// noCounter leaves the service without a reservation counter.
		noCounter bool
		wallet    []func(*wallet.Wallet)
		rule      bool
		in        wallets.UpdateInput
		want      []string
		enabled   bool
	}{
		{name: "accepts an eligible wallet", source: "24-26", in: wallets.UpdateInput{X402Enabled: &on}, enabled: true},
		{
			name: "with a non-USD wallet", source: "28-35", wallet: []func(*wallet.Wallet){eur}, in: wallets.UpdateInput{X402Enabled: &on},
			want: []string{"x402_enabled/currency_not_supported"},
		},
		{
			name: "without a shared cache", source: "37-53", noCounter: true, in: wallets.UpdateInput{X402Enabled: &on},
			want: []string{"x402_enabled/wallet_refresh_unavailable"},
		},
		{
			name: "with an active recurring transaction rule", source: "72-78", rule: true, in: wallets.UpdateInput{X402Enabled: &on},
			want: []string{"x402_enabled/recurring_transaction_rules_not_supported"},
		},
		{
			name: "when the update terminates every rule", source: "80-86", rule: true,
			in: wallets.UpdateInput{X402Enabled: &on, RecurringTransactionRules: wallets.To([]wallets.RuleInput{})}, enabled: true,
		},
		{
			name: "with recurring transaction rules sent", source: "105-112",
			in:   wallets.UpdateInput{X402Enabled: &on, RecurringTransactionRules: wallets.To(monthly)},
			want: []string{"x402_enabled/recurring_transaction_rules_not_supported"},
		},
		{
			name: "with every rule broken", source: "114-126", noCounter: true, wallet: []func(*wallet.Wallet){eur}, rule: true,
			in: wallets.UpdateInput{X402Enabled: &on},
			want: []string{
				"x402_enabled/currency_not_supported", "x402_enabled/wallet_refresh_unavailable",
				"x402_enabled/recurring_transaction_rules_not_supported",
			},
		},
		{name: "when x402_enabled is false", source: "128-135", wallet: []func(*wallet.Wallet){eur}, in: wallets.UpdateInput{X402Enabled: &off}},
		{
			name: "with an x402 wallet sent x402_enabled again", source: "146-154", noCounter: true,
			wallet: []func(*wallet.Wallet){eur, x402Enabled}, in: wallets.UpdateInput{X402Enabled: &on}, enabled: true,
		},
		{
			name: "with rules sent to an x402 wallet", source: "156-163", wallet: []func(*wallet.Wallet){x402Enabled},
			in:   wallets.UpdateInput{RecurringTransactionRules: wallets.To(monthly)},
			want: []string{"recurring_transaction_rules/not_supported_for_x402_wallet"}, enabled: true,
		},
		{
			name: "when the update turns x402 off with rules", source: "165-171", wallet: []func(*wallet.Wallet){x402Enabled},
			in: wallets.UpdateInput{X402Enabled: &off, RecurringTransactionRules: wallets.To(monthly)},
		},
		{
			name: "with an empty rule list on an x402 wallet", source: "174-180", wallet: []func(*wallet.Wallet){x402Enabled},
			in: wallets.UpdateInput{RecurringTransactionRules: wallets.To([]wallets.RuleInput{})}, enabled: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// source: spec/services/wallets/validate_x402_service_spec.rb:{tt.source}
			h, s := setup(t, t0)
			if !tt.noCounter {
				s = s.WithReservations(&x402test.Reservations{})
			}
			w := h.Wallet(h.Customer(), "10", tt.wallet...)
			if tt.rule {
				h.Rule(w.ID)
			}
			_, err := s.Update(h.Ctx, h.OrgID(), w.ID, tt.in)
			wantCodes(t, err, tt.want...)
			if got := h.ReloadWallet(w.ID).X402Enabled; got != tt.enabled {
				t.Errorf("x402_enabled: got = %v, want = %v", got, tt.enabled)
			}
		})
	}
	// source: spec/services/wallets/validate_x402_service_spec.rb:96-102
	t.Run("with a terminated recurring transaction rule", func(t *testing.T) {
		h, s := setup(t, t0)
		s = s.WithReservations(&x402test.Reservations{})
		w := h.Wallet(h.Customer(), "10")
		rule := h.Rule(w.ID)
		rule.Status = wallet.RuleStatusTerminated
		h.Do(func(ctx context.Context, r port.Repos) error { return r.RecurringTransactionRules.Update(ctx, rule) })
		if _, err := s.Update(h.Ctx, h.OrgID(), w.ID, wallets.UpdateInput{X402Enabled: &on}); err != nil {
			t.Fatalf("Update: %v", err)
		}
	})
}
