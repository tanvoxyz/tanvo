package kernel

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core/alert"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// RecordAlert stores the alert record t and emits its webhook:
// alert.triggered for a triggered record, alert.resolved for a resolved
// one, none for a seeded one, which only remembers alarms that were never
// announced (domain §19.3).
//
// source: app/services/usage_monitoring/process_alert_service.rb:85-118
func RecordAlert(ctx context.Context, d *Deps, r port.Repos, t *alert.TriggeredAlert) error {
	if err := r.TriggeredAlerts.Create(ctx, t); err != nil {
		return fmt.Errorf("record %s alert of %s: %w", t.Kind, t.AlertID, err)
	}
	switch t.Kind {
	case alert.KindTriggered, "":
		return Emit(ctx, d, t.OrganizationID, webhook.EventTypeAlertTriggered, "triggered_alert", t.ID.UUID(), t)
	case alert.KindResolved:
		return Emit(ctx, d, t.OrganizationID, webhook.EventTypeAlertResolved, "resolved_alert", t.ID.UUID(), t)
	default:
		return nil
	}
}
