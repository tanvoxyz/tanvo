-- Modify "fees" table
ALTER TABLE "fees" ADD CONSTRAINT "fees_product_filter_values_check" CHECK ((product_filter_values IS NULL) OR (jsonb_typeof(product_filter_values) = 'object'::text)) NOT VALID, ADD COLUMN "product_filter_values" jsonb NULL;
