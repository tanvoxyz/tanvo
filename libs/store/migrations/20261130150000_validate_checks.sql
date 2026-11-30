-- Validate the checks the migrations of this release added NOT VALID, under
-- a lock that lets reads and writes go on.
ALTER TABLE wallet_transactions VALIDATE CONSTRAINT wallet_transactions_source_check;
ALTER TABLE x402_settlements VALIDATE CONSTRAINT x402_settlements_invoice_payment_no_request_key_check;
ALTER TABLE x402_settlements VALIDATE CONSTRAINT x402_settlements_request_key_digest_check;
ALTER TABLE fees VALIDATE CONSTRAINT fees_product_filter_values_check;
ALTER TABLE invoices VALIDATE CONSTRAINT invoices_invoice_type_check;
ALTER TABLE domain_events VALIDATE CONSTRAINT domain_events_event_type_check;
ALTER TABLE webhook_deliveries VALIDATE CONSTRAINT webhook_deliveries_event_type_check;
ALTER TABLE webhook_endpoints VALIDATE CONSTRAINT webhook_endpoints_event_types_check;
