package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/tanvoxyz/tanvo/apps/server/internal/config"
	"github.com/tanvoxyz/tanvo/libs/billing"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/subscriptions"
	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/cache"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/jobs"
	x402prov "github.com/tanvoxyz/tanvo/providers/x402"
)

// newX402Reconciliation returns the x402 service of the workers: it reads
// pending settlements on chain through the JSON-RPC endpoints of
// cfg.X402RPCURLs, grants credit purchases with the billing engine's
// customers, wallets and subscriptions, and records invoice payments with
// pay.
func newX402Reconciliation(cfg config.Config, tx port.Transactor, clock core.Clock, engine *billing.Engine, pay x402pay.InvoicePayments, emitter port.WebhookEmitter,
	log *slog.Logger, tp trace.TracerProvider, mp metric.MeterProvider,
) (*x402pay.Service, error) {
	urls, err := x402prov.ParseRPCURLs(cfg.X402RPCURLs)
	if err != nil {
		return nil, fmt.Errorf("x402: %w", err)
	}
	deps := &kernel.Deps{
		Tx: tx, Clock: clock, IDs: core.UUIDv7Generator{}, Webhooks: emitter, Events: engine.Events(), Logger: log,
	}
	svc, err := x402pay.New(deps, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("x402: %w", err)
	}
	chains := x402prov.NewChainReaders(x402prov.WithRPCURLs(urls), x402prov.WithTracerProvider(tp),
		x402prov.WithMeterProvider(mp), x402prov.WithLogger(log))
	return svc.WithChainReaders(chains).WithPayments(pay).WithGrants(x402pay.Grants{
		Customers: engine.Customers, Wallets: engine.Wallets,
		Subscriptions: subscriptions.New(deps, engine.Lifecycle, engine.Usage, engine.Plans),
	}), nil
}

// x402Jobs registers the x402 settlement reconciliation, the sign-in
// nonce cleanup and their clock dispatches.
type x402Jobs struct {
	svc     *x402pay.Service
	billing billingJobs
	log     *slog.Logger
}

// x402Schedule is the x402 part of the clock schedule, with the lago-api
// clock job it ports (app/jobs/clock/).
func x402Schedule() []clockDispatch {
	return []clockDispatch{
		// reconcile_x402_settlements_job.rb
		{clock: jobs.KindReconcileX402Settlements, work: organization.WorkX402Reconciliation, kind: kernel.JobReconcileX402Settlements, args: instant},
		// x402_sign_in_nonces_cleanup_job.rb
		{clock: jobs.KindCleanX402SignInNonces, work: organization.WorkExpiredX402SignInNonces, kind: kernel.JobCleanX402SignInNonces, args: instant},
	}
}

// register registers the reconciliation kinds, retried as the payment
// kinds are, and their clock dispatch.
func (x x402Jobs) register(reg *jobs.Registry) error {
	for _, k := range kernel.X402JobKinds() {
		if err := jobs.Register(reg, jobs.Kind{Name: k, Retry: billingRetry()}, jobs.HandlerFunc[json.RawMessage](x.run)); err != nil {
			return err
		}
	}
	for _, d := range x402Schedule() {
		if err := jobs.Register(reg, jobs.Kind{Name: d.clock}, jobs.HandlerFunc[struct{}](func(ctx context.Context, j *jobs.Job[struct{}]) error {
			n, err := x.billing.dispatch(ctx, d, x.billing.tick(j.ScheduledAt))
			if err != nil {
				return err
			}
			if n > 0 {
				x.log.InfoContext(ctx, "x402: dispatched", "kind", d.kind, "organizations", n)
			}
			return nil
		})); err != nil {
			return err
		}
	}
	return nil
}

func (x x402Jobs) run(ctx context.Context, j *jobs.Job[json.RawMessage]) error {
	switch j.Kind {
	case kernel.JobReconcileX402Settlements:
		return runWith(j, func(a kernel.InstantArgs) error {
			if a.At.IsZero() {
				return jobs.Permanent(fmt.Errorf("%s: %w: no instant", j.Kind, core.ErrInvalidValue))
			}
			return x.svc.ReconcileSettlements(ctx, j.OrganizationID, a)
		})
	case kernel.JobCleanX402SignInNonces:
		return runWith(j, func(a kernel.InstantArgs) error {
			if a.At.IsZero() {
				return jobs.Permanent(fmt.Errorf("%s: %w: no instant", j.Kind, core.ErrInvalidValue))
			}
			n, err := x.svc.CleanSignInNonces(ctx, j.OrganizationID, a)
			if n > 0 {
				x.log.InfoContext(ctx, "x402: sign-in nonces deleted", "organization_id", j.OrganizationID.String(), "count", n)
			}
			return err
		})
	case kernel.JobReconcileX402Settlement:
		return runWith(j, func(a kernel.X402SettlementArgs) error { return x.svc.ReconcileSettlement(ctx, j.OrganizationID, a) })
	}
	return jobs.Permanent(fmt.Errorf("x402: kind %s: %w", j.Kind, core.ErrNotFound))
}

// x402Reservations returns the reservation counter of the x402 gate
// checks on the shared server; nil without one, which leaves the gate
// checks to their headroom of calls, as lago's are without a Redis cache.
func (c *caches) x402Reservations() x402.Reservations {
	if c == nil || c.shared == nil {
		return nil
	}
	return valkeyReservations{v: c.shared}
}

// valkeyReservations keeps the x402 reservations on the shared server: a
// counter per wallet and a claim per customer, under keys tagged with the
// customer so that a claim and its counters share a cluster slot.
//
// source: app/services/x402/reservation_counter.rb, app/services/x402/refresh_claim.rb
type valkeyReservations struct{ v *cache.Valkey }

// reservedKey is the counter of wallet w of customer c.
func reservedKey(c core.CustomerID, w core.WalletID) string {
	return "x402:{" + c.String() + "}:reserved:" + w.String()
}

// claimKey is the refresh claim of customer c.
func claimKey(c core.CustomerID) string { return "x402:{" + c.String() + "}:refreshing" }

func (r valkeyReservations) Reserve(ctx context.Context, c core.CustomerID, w core.WalletID, cents int64) (int64, error) {
	return r.v.IncrBy(ctx, reservedKey(c, w), cents, x402.ReservationTTL)
}

func (r valkeyReservations) Release(ctx context.Context, c core.CustomerID, w core.WalletID, cents int64) error {
	_, err := r.v.IncrBy(ctx, reservedKey(c, w), -cents, x402.ReservationTTL)
	return err
}

func (r valkeyReservations) Capture(ctx context.Context, c core.CustomerID, w core.WalletID) (int64, error) {
	return r.v.Counter(ctx, reservedKey(c, w))
}

func (r valkeyReservations) ClaimRefresh(ctx context.Context, c core.CustomerID) (x402.RefreshClaim, error) {
	token := rand.Text()
	ok, err := r.v.Claim(ctx, claimKey(c), token, x402.RefreshClaimTTL)
	if err != nil || !ok {
		return nil, err
	}
	return valkeyClaim{v: r.v, customer: c, token: token}, nil
}

// valkeyClaim is a refresh claim of [valkeyReservations].
type valkeyClaim struct {
	v        *cache.Valkey
	customer core.CustomerID
	token    string
}

func (c valkeyClaim) Release(ctx context.Context, captured map[core.WalletID]int64) error {
	decrements := make(map[string]int64, len(captured))
	for w, n := range captured {
		decrements[reservedKey(c.customer, w)] = n
	}
	_, err := c.v.ReleaseClaim(ctx, claimKey(c.customer), c.token, decrements, x402.ReservationTTL)
	return err
}

func (c valkeyClaim) Drop(ctx context.Context) error { return c.Release(ctx, nil) }
