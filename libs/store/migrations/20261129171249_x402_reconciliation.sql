-- atlas:txmode none

-- Create index "x402_settlements_reconcile_due_idx" to table: "x402_settlements"
CREATE INDEX CONCURRENTLY IF NOT EXISTS "x402_settlements_reconcile_due_idx" ON "x402_settlements" ("reconcile_after") WHERE (status = 'pending'::text);
-- Create index "x402_settlements_ungranted_idx" to table: "x402_settlements"
CREATE INDEX CONCURRENTLY IF NOT EXISTS "x402_settlements_ungranted_idx" ON "x402_settlements" ("organization_id", "updated_at") WHERE ((kind = 'credit_purchase'::text) AND (status = 'settled'::text) AND (wallet_transaction_id IS NULL));
