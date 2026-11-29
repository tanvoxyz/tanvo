package x402pay_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/core/x402/x402test"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// signedIn sets up the funded agent of the spec, signed in with a proof
// pinned for every check, and returns its subscription and nonce.
//
// source: spec/services/x402/gate_checks/check_service_spec.rb:40-44
func (g *gateEnv) signedIn() (*subscription.Subscription, string) {
	c := g.customer()
	g.funded(c)
	s := g.subscription(c)
	proof := g.key.SignIn(g.h.Now(), nil)
	g.pin(proof)
	return s, proof["nonce"].(string)
}

// recordNonce records nonce for agent in org as a concurrent call would.
func (g *gateEnv) recordNonce(org core.OrganizationID, agent, nonce string) {
	g.h.Do(func(ctx context.Context, r port.Repos) error {
		_, err := r.X402SignInNonces.Record(ctx, &x402.SignInNonce{OrganizationID: org, AgentAddress: agent, Nonce: nonce, CreatedAt: g.h.Now()})
		return err
	})
}

func TestGateCheckSignIn(t *testing.T) {
	// source: spec/services/x402/gate_checks/check_service_spec.rb:46-56
	t.Run("passes and records the nonce", func(t *testing.T) {
		g := newGate(t)
		s, nonce := g.signedIn()
		res, err := g.check()
		if err != nil {
			t.Fatalf("GateCheck: %v", err)
		}
		if res.Requirements != nil || res.SignInChains != nil || res.ExternalSubscriptionID != s.ExternalID {
			t.Errorf("got = %+v, want = a pass on %s", res, s.ExternalID)
		}
		if res.SubscriptionStartedAt == nil || !res.SubscriptionStartedAt.Equal(*s.StartedAt) {
			t.Errorf("subscription_started_at: got = %v, want = %v", res.SubscriptionStartedAt, s.StartedAt)
		}
		if res.BalanceCredits.Cmp(money.MustParse("13")) != 0 {
			t.Errorf("balance_credits: got = %s, want = 13", res.BalanceCredits)
		}
		if !g.nonceRecorded(g.agent, nonce) {
			t.Error("nonce: got = not recorded, want = recorded")
		}
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:83-93
	t.Run("with a replayed proof", func(t *testing.T) {
		g := newGate(t)
		s, _ := g.signedIn()
		g.want(t, gateWant{external: s.ExternalID})
		g.refused(t, "siwx: nonce_already_used")
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:109-122
	t.Run("with a passed proof re-sent with its address in lowercase", func(t *testing.T) {
		g := newGate(t)
		s, _ := g.signedIn()
		proof := g.siwx().(map[string]any)
		g.want(t, gateWant{external: s.ExternalID})
		lower := map[string]any{}
		for k, v := range proof {
			lower[k] = v
		}
		lower["address"] = strings.ToLower(g.agent)
		g.pin(lower)
		g.refused(t, "siwx: nonce_already_used")
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:124-132
	t.Run("with a replayed proof whose agent can no longer cover a call", func(t *testing.T) {
		g := newGate(t)
		s, _ := g.signedIn()
		g.want(t, gateWant{external: s.ExternalID})
		g.in.EstimatedCallCostCents = new(int64(2))
		g.refused(t, "siwx: nonce_already_used")
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:134-142
	t.Run("with the proof already used on another connection of the organization", func(t *testing.T) {
		g := newGate(t)
		s, _ := g.signedIn()
		other := g.connection
		g.connection = g.env.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: otherPayTo})
		g.in.ConnectionCode = g.connection.Code
		g.want(t, gateWant{external: s.ExternalID})
		g.in.ConnectionCode = other.Code
		g.refused(t, "siwx: nonce_already_used")
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:144-158
	t.Run("with the same nonce recorded for another address", func(t *testing.T) {
		g := newGate(t)
		s, nonce := g.signedIn()
		g.recordNonce(g.h.OrgID(), x402test.NewEVMKey().Address(), nonce)
		g.want(t, gateWant{external: s.ExternalID})
	})
	t.Run("with the same nonce recorded in another organization", func(t *testing.T) {
		g := newGate(t)
		s, nonce := g.signedIn()
		g.recordNonce(g.otherConnection().OrganizationID, g.agent, nonce)
		g.want(t, gateWant{external: s.ExternalID})
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:160-178
	t.Run("with a proof that got a challenge first", func(t *testing.T) {
		g := newGate(t)
		s, _ := g.signedIn()
		g.in.WalletCode = "other_wallet"
		g.want(t, gateWant{requirements: []x402pay.Requirement{evmRequirement}, external: s.ExternalID})
		g.in.WalletCode = "agent_credits"
		g.refused(t, "siwx: nonce_already_used")
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:181-201
	t.Run("with a proof 6 minutes old", func(t *testing.T) {
		g := newGate(t)
		res := &x402test.Reservations{}
		g.svc.WithReservations(res)
		g.signedIn()
		proof := g.key.SignIn(g.h.Now().Add(-6*time.Minute), nil)
		g.pin(proof)
		g.refused(t, "siwx: issued_at_too_old")
		if g.nonceRecorded(g.agent, proof["nonce"].(string)) {
			t.Error("nonce: got = recorded, want = none")
		}
		if got := res.Reserved(); len(got) != 0 {
			t.Errorf("reserved: got = %v, want = none", got)
		}
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:203-227
	t.Run("with a connection saved without allowed origins", func(t *testing.T) {
		g := newGate(t)
		g.h.Do(func(ctx context.Context, r port.Repos) error {
			c := *g.connection
			c.AllowedOrigins = nil
			return r.X402Connections.Update(ctx, &c)
		})
		_, nonce := g.signedIn()
		g.refused(t, "base: allowed_origins_not_configured")
		if g.nonceRecorded(g.agent, nonce) {
			t.Error("nonce: got = recorded, want = none")
		}
		g.stranger()
		g.want(t, gateWant{requirements: []x402pay.Requirement{evmRequirement}})
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:229-246
	t.Run("with the nonce recorded by a concurrent call", func(t *testing.T) {
		g := newGate(t)
		res := &x402test.Reservations{}
		g.svc.WithReservations(res)
		c := g.customer()
		w := g.funded(c)
		g.subscription(c)
		proof := g.key.SignIn(g.h.Now(), nil)
		g.pin(proof)
		g.recordNonce(g.h.OrgID(), g.agent, proof["nonce"].(string))
		res.Set(w.ID, 5)
		g.refused(t, "siwx: nonce_already_used")
		if got := res.Reserved()[w.ID]; got != 5 {
			t.Errorf("reserved: got = %d, want = 5", got)
		}
	})
	// source: spec/services/x402/gate_checks/check_service_spec.rb:860-890
	t.Run("on mainnet", func(t *testing.T) {
		base := x402.Network("eip155:8453")
		mainnet := func(t *testing.T) *gateEnv {
			t.Helper()
			g := newGate(t)
			g.mainnet()
			g.connection = g.env.connection([]x402.Network{base}, map[x402.Family]string{x402.FamilyEVM: otherPayTo})
			g.in.ConnectionCode = g.connection.Code
			return g
		}
		g := mainnet(t)
		c := g.customer()
		g.funded(c)
		s := g.subscription(c)
		g.signing(map[string]any{"chainId": string(base)})
		g.want(t, gateWant{external: s.ExternalID})

		g.signing(nil)
		g.refused(t, "siwx: unsupported_chain")

		g = mainnet(t)
		g.stranger()
		res, err := g.check()
		if err != nil {
			t.Fatalf("GateCheck: %v", err)
		}
		if diff := cmp.Diff([]x402.Network{base}, res.SignInChains); diff != "" {
			t.Errorf("sign_in_chains (-want +got):\n%s", diff)
		}
	})
}
