-- Create index "x402_settlements_wallet_transaction_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_wallet_transaction_key" ON "x402_settlements" ("organization_id", "wallet_transaction_id") WHERE (wallet_transaction_id IS NOT NULL);
