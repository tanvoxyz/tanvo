-- Modify "wallet_transactions" table
ALTER TABLE "wallet_transactions" ADD COLUMN "billable_metric_amounts" jsonb NULL;
-- Modify "wallets" table
ALTER TABLE "wallets" ADD COLUMN "ongoing_billable_metric_amounts" jsonb NOT NULL DEFAULT '{}';
