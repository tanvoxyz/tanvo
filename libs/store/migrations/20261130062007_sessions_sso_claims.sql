-- Modify "sessions" table
ALTER TABLE "sessions" ADD COLUMN "sso_organization_id" uuid NULL, ADD COLUMN "sso_issuer" text NOT NULL DEFAULT '';
