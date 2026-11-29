package app

import (
	"context"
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
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/jobs"
	x402prov "github.com/tanvoxyz/tanvo/providers/x402"
)

// newX402Reconciliation returns the x402 service of the workers: it reads
// pending settlements on chain through the JSON-RPC endpoints of
// cfg.X402RPCURLs and grants credit purchases with the billing engine's
// customers, wallets and subscriptions.
func newX402Reconciliation(cfg config.Config, tx port.Transactor, clock core.Clock, engine *billing.Engine, emitter port.WebhookEmitter,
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
	return svc.WithChainReaders(chains).WithGrants(x402pay.Grants{
		Customers: engine.Customers, Wallets: engine.Wallets,
		Subscriptions: subscriptions.New(deps, engine.Lifecycle, engine.Usage, engine.Plans),
	}), nil
}

// x402Jobs registers the x402 settlement reconciliation and its clock
// dispatch.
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
	case kernel.JobReconcileX402Settlement:
		return runWith(j, func(a kernel.X402SettlementArgs) error { return x.svc.ReconcileSettlement(ctx, j.OrganizationID, a) })
	}
	return jobs.Permanent(fmt.Errorf("x402: kind %s: %w", j.Kind, core.ErrNotFound))
}
