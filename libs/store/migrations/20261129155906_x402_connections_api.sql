-- Modify "organizations" table
ALTER TABLE "organizations" ADD COLUMN "x402_mainnet" boolean NOT NULL DEFAULT false;
-- Modify "x402_connections" table
ALTER TABLE "x402_connections" ADD COLUMN "allowed_origins" text[] NOT NULL DEFAULT '{}';
