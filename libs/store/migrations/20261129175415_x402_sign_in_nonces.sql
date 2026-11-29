-- Create "x402_sign_in_nonces" table
CREATE TABLE "x402_sign_in_nonces" ("organization_id" uuid NOT NULL, "agent_address" text NOT NULL, "nonce" text NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "agent_address", "nonce"), CONSTRAINT "x402_sign_in_nonces_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "x402_sign_in_nonces_created_at_idx" to table: "x402_sign_in_nonces"
CREATE INDEX "x402_sign_in_nonces_created_at_idx" ON "x402_sign_in_nonces" ("organization_id", "created_at");
-- Enable row-level security on table "x402_sign_in_nonces"
ALTER TABLE x402_sign_in_nonces ENABLE ROW LEVEL SECURITY;
-- Create policy "tenant_isolation" on table "x402_sign_in_nonces"
CREATE POLICY tenant_isolation ON x402_sign_in_nonces AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
