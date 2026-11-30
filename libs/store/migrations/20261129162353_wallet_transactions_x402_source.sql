-- Drop constraint "wallet_transactions_source_check" of table "wallet_transactions"
ALTER TABLE wallet_transactions DROP CONSTRAINT wallet_transactions_source_check;
-- Create constraint "wallet_transactions_source_check" on table "wallet_transactions"
ALTER TABLE wallet_transactions ADD CONSTRAINT wallet_transactions_source_check CHECK ((source = ANY (ARRAY['manual'::text, 'interval'::text, 'threshold'::text, 'x402'::text]))) NOT VALID;
