-- Modify "organizations" table
ALTER TABLE "organizations" ADD COLUMN "customer_portal_locked_fields" text[] NOT NULL DEFAULT '{country,zipcode,tax_identification_number}';
ALTER TABLE "organizations" ADD CONSTRAINT "organizations_customer_portal_locked_fields_check" CHECK ((customer_portal_locked_fields <@ ARRAY['customer_type'::text, 'document_locale'::text, 'email'::text, 'firstname'::text, 'lastname'::text, 'legal_name'::text, 'name'::text, 'tax_identification_number'::text, 'address_line1'::text, 'address_line2'::text, 'city'::text, 'country'::text, 'state'::text, 'zipcode'::text, 'shipping_address'::text])) NOT VALID;
ALTER TABLE "organizations" VALIDATE CONSTRAINT "organizations_customer_portal_locked_fields_check";
