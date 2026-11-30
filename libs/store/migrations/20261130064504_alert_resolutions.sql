-- Drop view "exports_triggered_alerts"
DROP VIEW exports_triggered_alerts;
-- Drop view "exports_alert_thresholds"
DROP VIEW exports_alert_thresholds;
-- Modify "alert_thresholds" table
ALTER TABLE "alert_thresholds" ADD COLUMN "notify_on" text[] NOT NULL DEFAULT '{triggered}';
-- Modify "triggered_alerts" table
ALTER TABLE "triggered_alerts" ADD COLUMN "kind" text NOT NULL DEFAULT 'triggered', ADD COLUMN "in_alarm_thresholds" jsonb NULL, ADD COLUMN "fully_resolved" boolean NULL, ADD COLUMN "resolution_reason" text NULL;
-- Create view "exports_alert_thresholds"
CREATE VIEW exports_alert_thresholds WITH (security_invoker=true) AS
SELECT th.organization_id,
    th.id,
    th.alert_id,
    th.code,
    th.value,
    th.recurring,
    th.notify_on,
    a.created_at,
    a.updated_at
   FROM (alert_thresholds th
     JOIN alerts a ON (((a.organization_id = th.organization_id) AND (a.id = th.alert_id))));
-- Create view "exports_triggered_alerts"
CREATE VIEW exports_triggered_alerts WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    alert_id,
    subscription_id,
    wallet_id,
    current_value,
    previous_value,
    crossed_thresholds,
    triggered_at,
    created_at,
    updated_at
   FROM triggered_alerts ta
  WHERE (kind = 'triggered'::text);
