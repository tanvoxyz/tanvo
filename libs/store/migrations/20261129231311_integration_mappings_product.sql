-- Drop constraint "integration_mappings_mappable_type_check" of table "integration_mappings"
ALTER TABLE integration_mappings DROP CONSTRAINT integration_mappings_mappable_type_check;
-- Create constraint "integration_mappings_mappable_type_check" on table "integration_mappings"
ALTER TABLE integration_mappings ADD CONSTRAINT integration_mappings_mappable_type_check CHECK ((mappable_type = ANY (ARRAY['add_on'::text, 'billable_metric'::text, 'product'::text]))) NOT VALID;
-- Validate it without blocking writes
ALTER TABLE integration_mappings VALIDATE CONSTRAINT integration_mappings_mappable_type_check;
