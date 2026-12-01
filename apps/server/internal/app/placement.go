package app

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/tanvoxyz/tanvo/apps/server/internal/config"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/store"
)

// SetOrganizationState sets the lifecycle of the organization org in this
// installation (`tanvo admin org set-state`), at epoch, or at its current
// epoch when epoch is 0 (cloud §7.2, §7.3). The servers see the change
// within [auth.DefaultPlacementTTL]. It returns the stored placement.
func SetOrganizationState(ctx context.Context, cfg config.Config, org core.OrganizationID, state organization.Lifecycle, epoch int64, tp trace.TracerProvider, mp metric.MeterProvider) (organization.Placement, error) {
	pool, err := openPool(ctx, cfg.DatabaseURL, poolOptions{MaxConns: 2, Name: "admin"}, tp, mp)
	if err != nil {
		return organization.Placement{}, err
	}
	defer pool.Close()
	if err := store.CheckSchema(ctx, pool); err != nil {
		return organization.Placement{}, fmt.Errorf("set organization state: %w", err)
	}
	var opts []store.Option
	if cfg.DatabaseRowLevelSecurity {
		opts = append(opts, store.WithRowLevelSecurity())
	}
	return setOrganizationState(ctx, store.New(pool, opts...), org, state, epoch)
}

// setOrganizationState is [SetOrganizationState] over tx.
func setOrganizationState(ctx context.Context, tx port.Transactor, org core.OrganizationID, state organization.Lifecycle, epoch int64) (organization.Placement, error) {
	var p organization.Placement
	err := tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, org)
		if err != nil {
			return err
		}
		p = organization.Placement{Lifecycle: state, Epoch: epoch}
		if epoch == 0 {
			p.Epoch = o.Placement.OrDefault().Epoch
		}
		return r.Organizations.SetPlacement(ctx, org, p)
	})
	if err != nil {
		return organization.Placement{}, fmt.Errorf("set organization state: %w", err)
	}
	return p, nil
}
