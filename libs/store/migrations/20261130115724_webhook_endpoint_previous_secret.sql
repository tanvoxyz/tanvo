-- Modify "webhook_endpoints" table
ALTER TABLE "webhook_endpoints" ADD COLUMN "previous_secret" text NULL, ADD COLUMN "previous_secret_expires_at" timestamptz NULL;
ALTER TABLE "webhook_endpoints" ADD CONSTRAINT "webhook_endpoints_previous_secret_check" CHECK ((previous_secret IS NULL) = (previous_secret_expires_at IS NULL)) NOT VALID;
ALTER TABLE "webhook_endpoints" VALIDATE CONSTRAINT "webhook_endpoints_previous_secret_check";
