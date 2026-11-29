package wallets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/core/x402/x402test"
)

// usageThen is a usage source without fees that runs during on each call.
type usageThen struct{ during func() }

func (u usageThen) OngoingUsage(context.Context, port.Repos, *customer.Customer) ([]wallets.UsageFee, error) {
	if u.during != nil {
		u.during()
	}
	return nil, nil
}

func x402Enabled(w *wallet.Wallet) { w.X402Enabled = true }

// TestRefreshReservations ports the reservation counter of
// Customers::RefreshWalletsService: the refresh captures the reservations
// of the x402 wallets under the customer's claim before it reads the
// usage, and releases them once the refreshed balances are saved.
//
// source: spec/services/customers/refresh_wallets_service_spec.rb:680-944
func TestRefreshReservations(t *testing.T) {
	type fixture struct {
		h   *billingtest.Harness
		s   *wallets.Service
		res *x402test.Reservations
		c   *customer.Customer
		w   *wallet.Wallet
	}
	setupRes := func(t *testing.T, held int64, opts ...func(*wallet.Wallet)) fixture {
		t.Helper()
		h, s := setup(t, t0)
		res := &x402test.Reservations{}
		c := h.Customer()
		w := h.Wallet(c, "10", append([]func(*wallet.Wallet){x402Enabled}, opts...)...)
		if held != 0 {
			res.Set(w.ID, held)
		}
		return fixture{h: h, s: s.WithReservations(res), res: res, c: c, w: w}
	}
	refresh := func(t *testing.T, f fixture, s *wallets.Service) error {
		t.Helper()
		_, err := s.RefreshOngoingBalances(f.h.Ctx, f.h.OrgID(), f.c.ID)
		return err
	}
	reserved := func(t *testing.T, f fixture, want int64, counted bool) {
		t.Helper()
		got, ok := f.res.Reserved()[f.w.ID]
		if ok != counted || got != want {
			t.Errorf("reserved: got = %d (counted %v), want = %d (counted %v)", got, ok, want, counted)
		}
	}
	claimed := func(t *testing.T, f fixture, want bool) {
		t.Helper()
		if got := f.res.Claimed(f.c.ID); got != want {
			t.Errorf("claimed: got = %v, want = %v", got, want)
		}
	}

	// source: spec/services/customers/refresh_wallets_service_spec.rb:696-706
	t.Run("with a reservation releases the captured amount and the claim", func(t *testing.T) {
		f := setupRes(t, 30)
		if err := refresh(t, f, f.s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 0, true)
		claimed(t, f, false)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:708-722
	t.Run("when another refresh holds the claim", func(t *testing.T) {
		f := setupRes(t, 30)
		f.res.Hold(f.c.ID)
		if err := refresh(t, f, f.s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 30, true)
		claimed(t, f, true)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:724-743
	t.Run("with an overlapping refresh", func(t *testing.T) {
		f := setupRes(t, 30)
		// The other refresh runs once the usage was read, between the
		// transactions of this one.
		read := false
		d := *f.h.Deps
		d.Tx = &betweenTx{inner: f.h.Deps.Tx, ready: func() bool { return read }, then: func() {
			if err := refresh(t, f, f.s); err != nil {
				t.Error(err)
			}
		}}
		s := wallets.New(&d).WithReservations(f.res).WithUsage(usageThen{during: func() { read = true }})
		if err := refresh(t, f, s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 0, true)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:745-758
	t.Run("with a reservation made during the refresh", func(t *testing.T) {
		f := setupRes(t, 30)
		s := f.s.WithUsage(usageThen{during: func() {
			if _, err := f.res.Reserve(f.h.Ctx, f.c.ID, f.w.ID, 7); err != nil {
				t.Error(err)
			}
		}})
		if err := refresh(t, f, s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 7, true)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:760-773
	t.Run("with a wallet not enabled for x402", func(t *testing.T) {
		f := setupRes(t, 30, func(w *wallet.Wallet) { w.X402Enabled = false })
		probe := &claimProbe{Reservations: f.res}
		if err := refresh(t, f, f.s.WithReservations(probe)); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 30, true)
		if probe.claims != 0 {
			t.Errorf("claims: got = %d, want = 0", probe.claims)
		}
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:860-924
	t.Run("when the refresh fails", func(t *testing.T) {
		f := setupRes(t, 30)
		calls := 0
		err := refresh(t, f, f.s.WithUsage(failingUsage{err: errors.New("usage failed"), calls: &calls}))
		if err == nil {
			t.Fatal("RefreshOngoingBalances: got = nil, want = the usage error")
		}
		reserved(t, f, 30, true)
		claimed(t, f, false)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:926-934
	t.Run("with a negative reservation", func(t *testing.T) {
		f := setupRes(t, -5)
		if err := refresh(t, f, f.s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 0, true)
	})
	// source: spec/services/customers/refresh_wallets_service_spec.rb:936-942
	t.Run("without reservations", func(t *testing.T) {
		f := setupRes(t, 0)
		if err := refresh(t, f, f.s); err != nil {
			t.Fatal(err)
		}
		reserved(t, f, 0, false)
		claimed(t, f, false)
	})
	t.Run("when the counter is unavailable", func(t *testing.T) {
		f := setupRes(t, 30)
		f.res.Err = errors.New("connection refused")
		if err := refresh(t, f, f.s); err != nil {
			t.Fatal(err)
		}
		f.res.Err = nil
		reserved(t, f, 30, true)
		if got := f.h.ReloadWallet(f.w.ID).OngoingBalanceAmount; got != 1000 {
			t.Errorf("ongoing balance: got = %d, want = 1000", got)
		}
	})
}

// claimProbe counts the refresh claims taken.
type claimProbe struct {
	*x402test.Reservations
	claims int
}

func (p *claimProbe) ClaimRefresh(ctx context.Context, c core.CustomerID) (x402.RefreshClaim, error) {
	p.claims++
	return p.Reservations.ClaimRefresh(ctx, c)
}

// betweenTx runs then once, after the first transaction that ends with
// ready reporting true.
type betweenTx struct {
	inner port.Transactor
	ready func() bool
	then  func()
	done  bool
}

func (b *betweenTx) InTx(ctx context.Context, fn func(ctx context.Context, r port.Repos) error) error {
	err := b.inner.InTx(ctx, fn)
	if !b.done && b.ready() {
		b.done = true
		b.then()
	}
	return err
}
