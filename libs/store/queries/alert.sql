-- Alerts, their thresholds and triggered alerts.

-- name: CreateAlert :execrows
INSERT INTO alerts (
  organization_id, id, code, name, alert_type, subscription_external_id, wallet_id, billable_metric_id,
  direction, previous_value, last_processed_at, created_at, updated_at
) VALUES (
  @organization_id, @id, @code, @name, @alert_type, @subscription_external_id, @wallet_id, @billable_metric_id,
  @direction, @previous_value, @last_processed_at, @created_at, @updated_at
)
ON CONFLICT DO NOTHING;

-- name: UpdateAlert :execrows
UPDATE alerts SET
  organization_id = @organization_id, id = @id, code = @code, name = @name, alert_type = @alert_type,
  subscription_external_id = @subscription_external_id, wallet_id = @wallet_id,
  billable_metric_id = @billable_metric_id, direction = @direction, previous_value = @previous_value,
  last_processed_at = @last_processed_at, created_at = @created_at, updated_at = @updated_at
WHERE organization_id = @organization_id AND id = @id AND deleted_at IS NULL;

-- name: DeleteAlertThresholds :exec
DELETE FROM alert_thresholds WHERE organization_id = @organization_id AND alert_id = @alert_id;

-- name: InsertAlertThresholds :exec
-- The thresholds in their order; codes are '' for none (a code is never
-- empty).
-- notify_on is one comma-separated list per threshold.
INSERT INTO alert_thresholds (organization_id, alert_id, position, id, code, value, recurring, notify_on)
SELECT @organization_id, @alert_id, i.ord, i.id, NULLIF(c.code, ''), v.value::numeric, r.recurring, string_to_array(n.notify_on, ',')
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS i(id, ord)
JOIN unnest(@codes::text[]) WITH ORDINALITY AS c(code, ord) ON c.ord = i.ord
JOIN unnest(@threshold_values::text[]) WITH ORDINALITY AS v(value, ord) ON v.ord = i.ord
JOIN unnest(@recurrings::boolean[]) WITH ORDINALITY AS r(recurring, ord) ON r.ord = i.ord
JOIN unnest(@notify_ons::text[]) WITH ORDINALITY AS n(notify_on, ord) ON n.ord = i.ord;

-- name: ListAlertThresholds :many
SELECT * FROM alert_thresholds
WHERE organization_id = @organization_id AND alert_id = ANY(@alert_ids::uuid[])
ORDER BY alert_id, position;

-- name: GetAlert :one
SELECT * FROM alerts WHERE organization_id = @organization_id AND id = @id AND deleted_at IS NULL;

-- name: GetAlertBySubscriptionCode :one
SELECT * FROM alerts
WHERE organization_id = @organization_id AND wallet_id IS NULL
  AND subscription_external_id = @subscription_external_id AND code = @code AND deleted_at IS NULL;

-- name: GetAlertByWalletCode :one
SELECT * FROM alerts
WHERE organization_id = @organization_id AND wallet_id = @wallet_id AND code = @code AND deleted_at IS NULL;

-- name: ListAlertsBySubscription :many
SELECT * FROM alerts
WHERE organization_id = @organization_id AND wallet_id IS NULL AND subscription_external_id = @subscription_external_id
  AND deleted_at IS NULL
ORDER BY id;

-- name: ListAlertsByWallet :many
SELECT * FROM alerts
WHERE organization_id = @organization_id AND wallet_id = @wallet_id AND deleted_at IS NULL
ORDER BY id;

-- name: ListAlertsByBillableMetric :many
SELECT * FROM alerts
WHERE organization_id = @organization_id AND billable_metric_id = @billable_metric_id AND deleted_at IS NULL
ORDER BY id;

-- name: ListAlerts :many
-- Newest first, then by id (alerts_query.rb:9-10); the cursor is (@after_at, @after).
SELECT * FROM alerts
WHERE organization_id = @organization_id AND deleted_at IS NULL
  AND (sqlc.narg(subscription_external_id)::text IS NULL OR subscription_external_id = sqlc.narg(subscription_external_id))
  AND (sqlc.narg(wallet_id)::uuid IS NULL OR wallet_id = sqlc.narg(wallet_id))
  AND (cardinality(@alert_types::text[]) = 0 OR alert_type = ANY(@alert_types::text[]))
  AND (sqlc.narg(after)::uuid IS NULL
       OR created_at < sqlc.narg(after_at)::timestamptz
       OR (created_at = sqlc.narg(after_at)::timestamptz AND id > sqlc.narg(after)))
ORDER BY created_at DESC, id
LIMIT @lim;

-- name: DiscardAlert :execrows
-- Soft-deletes a kept alert (lago alert.discard!, destroy_alert_service.rb:17);
-- the caller deletes its thresholds first.
UPDATE alerts SET deleted_at = @deleted_at, updated_at = @deleted_at
WHERE organization_id = @organization_id AND id = @id AND deleted_at IS NULL;

-- name: DiscardAlertsByBillableMetric :execrows
-- Soft-deletes the kept alerts watching a metric, keeping their thresholds
-- (lago metric.alerts.update_all(deleted_at:), billable_metrics/destroy_service.rb:35).
UPDATE alerts SET deleted_at = @deleted_at, updated_at = @deleted_at
WHERE organization_id = @organization_id AND billable_metric_id = @billable_metric_id AND deleted_at IS NULL;

-- name: CreateTriggeredAlert :execrows
INSERT INTO triggered_alerts (
  organization_id, id, alert_id, subscription_id, wallet_id, current_value, previous_value,
  crossed_thresholds, kind, in_alarm_thresholds, fully_resolved, resolution_reason,
  triggered_at, created_at, updated_at
) VALUES (
  @organization_id, @id, @alert_id, @subscription_id, @wallet_id, @current_value, @previous_value,
  @crossed_thresholds, @kind, @in_alarm_thresholds, @fully_resolved, @resolution_reason,
  @triggered_at, @created_at, @updated_at
)
ON CONFLICT DO NOTHING;

-- name: ListAlertAlarmCodes :many
-- The codes of the thresholds an alert's triggered and seeded records
-- announced (lago recorded_alarm_codes).
SELECT DISTINCT t.code::text AS code
FROM triggered_alerts AS ta,
  jsonb_array_elements(ta.crossed_thresholds) AS c(th),
  LATERAL (SELECT c.th->>'code' AS code) AS t
WHERE ta.organization_id = @organization_id AND ta.alert_id = @alert_id
  AND ta.kind IN ('triggered', 'seeded') AND COALESCE(t.code, '') <> ''
ORDER BY 1;

-- name: GetTriggeredAlert :one
SELECT * FROM triggered_alerts WHERE organization_id = @organization_id AND id = @id;

-- name: ListTriggeredAlerts :many
SELECT * FROM triggered_alerts
WHERE organization_id = @organization_id
  AND (sqlc.narg(alert_id)::uuid IS NULL OR alert_id = sqlc.narg(alert_id))
  AND (sqlc.narg(subscription_id)::uuid IS NULL OR subscription_id = sqlc.narg(subscription_id))
  AND (sqlc.narg(wallet_id)::uuid IS NULL OR wallet_id = sqlc.narg(wallet_id))
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after))
ORDER BY id
LIMIT @lim;
