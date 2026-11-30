-- Drop constraint "invoices_invoice_type_check" of table "invoices"
ALTER TABLE invoices DROP CONSTRAINT invoices_invoice_type_check;
-- Create constraint "invoices_invoice_type_check" on table "invoices"
ALTER TABLE invoices ADD CONSTRAINT invoices_invoice_type_check CHECK ((invoice_type = ANY (ARRAY['subscription'::text, 'credit'::text, 'one_off'::text, 'advance_charges'::text, 'progressive_billing'::text, 'contract'::text]))) NOT VALID;
