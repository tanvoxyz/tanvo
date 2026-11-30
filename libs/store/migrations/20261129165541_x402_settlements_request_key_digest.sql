-- Modify "x402_settlements" table
ALTER TABLE "x402_settlements" ADD CONSTRAINT "x402_settlements_invoice_payment_no_request_key_check" CHECK ((kind <> 'invoice_payment'::text) OR (request_key_digest IS NULL)) NOT VALID, ADD CONSTRAINT "x402_settlements_request_key_digest_check" CHECK (request_key_digest ~ '^[0-9a-f]{64}$'::text) NOT VALID, ADD COLUMN "request_key_digest" text NULL;
