-- Modify "cached_aggregations" table
ALTER TABLE "cached_aggregations" ALTER COLUMN "charge_id" DROP NOT NULL, ADD COLUMN "subscription_id" uuid NULL, ADD COLUMN "product_id" uuid NULL, ADD COLUMN "product_filter_id" uuid NULL;
-- Add the identity check without scanning the table under the lock
ALTER TABLE "cached_aggregations" ADD CONSTRAINT "cached_aggregations_identity_check" CHECK (((charge_id IS NOT NULL) AND (subscription_id IS NULL) AND (product_id IS NULL) AND (product_filter_id IS NULL)) OR ((charge_id IS NULL) AND (charge_filter_id IS NULL) AND (subscription_id IS NOT NULL) AND (product_id IS NOT NULL))) NOT VALID;
ALTER TABLE "cached_aggregations" VALIDATE CONSTRAINT "cached_aggregations_identity_check";
