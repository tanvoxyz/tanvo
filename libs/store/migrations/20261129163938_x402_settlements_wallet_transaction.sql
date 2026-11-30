-- atlas:txmode none

-- Create index "x402_settlements_wallet_transaction_key" to table: "x402_settlements"
-- Each settlement grants its own wallet transaction, so the values are unique.
-- atlas:nolint MF101
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS "x402_settlements_wallet_transaction_key" ON "x402_settlements" ("organization_id", "wallet_transaction_id") WHERE (wallet_transaction_id IS NOT NULL);
