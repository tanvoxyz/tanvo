-- Create "oidc_states" table
CREATE TABLE "oidc_states" ("key_hash" bytea NOT NULL, "method" text NOT NULL, "intent" text NOT NULL, "connection_id" text NOT NULL, "email" text NOT NULL DEFAULT '', "invite_token_hash" bytea NULL, "organization_name" text NOT NULL DEFAULT '', "nonce" text NOT NULL, "verifier" text NOT NULL, "expires_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("key_hash"), CONSTRAINT "oidc_states_intent_check" CHECK (intent = ANY (ARRAY['login'::text, 'sign_up'::text, 'accept_invite'::text])), CONSTRAINT "oidc_states_method_check" CHECK (method = ANY (ARRAY['google_oauth'::text, 'okta'::text, 'entra_id'::text, 'oidc'::text])));
-- Create index "oidc_states_expires_at_idx" to table: "oidc_states"
CREATE INDEX "oidc_states_expires_at_idx" ON "oidc_states" ("expires_at");
-- Create "job_outbox" table
CREATE TABLE "job_outbox" ("id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY, "organization_id" uuid NOT NULL, "kind" text NOT NULL, "queue" text NOT NULL, "args" json NULL, "run_at" timestamptz NULL, "unique_key" text NULL, "max_attempts" integer NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL DEFAULT now(), PRIMARY KEY ("id"), CONSTRAINT "job_outbox_kind_check" CHECK (kind <> ''::text), CONSTRAINT "job_outbox_max_attempts_check" CHECK (max_attempts >= 0), CONSTRAINT "job_outbox_queue_check" CHECK (queue = ANY (ARRAY['billing'::text, 'payments'::text, 'webhooks'::text, 'documents'::text, 'integrations'::text, 'exports'::text, 'alerts'::text, 'alerts_high_priority'::text, 'wallets'::text, 'default'::text])));
-- Create index "job_outbox_unique_key" to table: "job_outbox"
CREATE UNIQUE INDEX "job_outbox_unique_key" ON "job_outbox" ("organization_id", "kind", "unique_key") WHERE (unique_key IS NOT NULL);
-- Create "concurrency_slots" table
CREATE TABLE "concurrency_slots" ("name" text NOT NULL, "slot" integer NOT NULL, "holder" uuid NOT NULL, "expires_at" timestamptz NOT NULL, PRIMARY KEY ("name", "slot"), CONSTRAINT "concurrency_slots_name_check" CHECK (name <> ''::text), CONSTRAINT "concurrency_slots_slot_check" CHECK (slot >= 0));
-- Create "organizations" table
CREATE TABLE "organizations" ("id" uuid NOT NULL, "name" text NOT NULL, "slug" text NOT NULL, "email" text NULL, "logo" text NULL, "address_line1" text NOT NULL DEFAULT '', "address_line2" text NOT NULL DEFAULT '', "address_city" text NOT NULL DEFAULT '', "address_state" text NOT NULL DEFAULT '', "address_zipcode" text NOT NULL DEFAULT '', "address_country" text NOT NULL DEFAULT '', "authentication_methods" text[] NOT NULL, "from_email_enabled" boolean NOT NULL DEFAULT false, "x402_mainnet" boolean NOT NULL DEFAULT false, "customer_portal_locked_fields" text[] NOT NULL DEFAULT '{country,zipcode,tax_identification_number}', "audit_logs_retention_days" integer NOT NULL, "max_wallets_per_customer" integer NOT NULL, "document_number_prefix" text NOT NULL, "lifecycle_state" text NOT NULL DEFAULT 'active', "epoch" bigint NOT NULL DEFAULT 1, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "organizations_slug_key" UNIQUE ("slug"), CONSTRAINT "organizations_audit_logs_retention_days_check" CHECK (audit_logs_retention_days > 0), CONSTRAINT "organizations_authentication_methods_check" CHECK ((authentication_methods <@ ARRAY['email_password'::text, 'google_oauth'::text, 'okta'::text, 'entra_id'::text, 'oidc'::text])), CONSTRAINT "organizations_customer_portal_locked_fields_check" CHECK ((customer_portal_locked_fields <@ ARRAY['customer_type'::text, 'document_locale'::text, 'email'::text, 'firstname'::text, 'lastname'::text, 'legal_name'::text, 'name'::text, 'tax_identification_number'::text, 'address_line1'::text, 'address_line2'::text, 'city'::text, 'country'::text, 'state'::text, 'zipcode'::text, 'shipping_address'::text])), CONSTRAINT "organizations_document_number_prefix_check" CHECK ((char_length(document_number_prefix) >= 1) AND (char_length(document_number_prefix) <= 10)), CONSTRAINT "organizations_epoch_check" CHECK (epoch > 0), CONSTRAINT "organizations_lifecycle_state_check" CHECK (lifecycle_state = ANY (ARRAY['active'::text, 'read_only'::text, 'moved'::text])), CONSTRAINT "organizations_max_wallets_per_customer_check" CHECK (max_wallets_per_customer > 0));
-- Create "activity_logs" table
CREATE TABLE "activity_logs" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "user_id" uuid NULL, "api_key_id" uuid NULL, "activity_type" text NOT NULL, "activity_source" text NOT NULL, "activity_object" jsonb NULL, "activity_object_changes" jsonb NULL, "resource_id" uuid NOT NULL, "resource_type" text NOT NULL, "external_customer_id" text NULL, "external_subscription_id" text NULL, "logged_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "activity_logs_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "activity_logs_activity_source_check" CHECK (activity_source = ANY (ARRAY['api'::text, 'front'::text, 'system'::text])));
-- Create index "activity_logs_logged_at_idx" to table: "activity_logs"
CREATE INDEX "activity_logs_logged_at_idx" ON "activity_logs" ("organization_id", "logged_at" DESC, "id");
-- Create "add_ons" table
CREATE TABLE "add_ons" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "invoice_display_name" text NULL, "description" text NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "add_ons_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "add_ons_code_key" to table: "add_ons"
CREATE UNIQUE INDEX "add_ons_code_key" ON "add_ons" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "taxes" table
CREATE TABLE "taxes" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "rate" numeric NOT NULL, "description" text NULL, "auto_generated" boolean NOT NULL DEFAULT false, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "taxes_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "taxes_rate_check" CHECK ((rate >= (0)::numeric) AND (rate <= (100)::numeric)));
-- Create index "taxes_code_key" to table: "taxes"
CREATE UNIQUE INDEX "taxes_code_key" ON "taxes" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "add_on_taxes" table
CREATE TABLE "add_on_taxes" ("organization_id" uuid NOT NULL, "add_on_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "add_on_id", "tax_id"), CONSTRAINT "add_on_taxes_add_on_fkey" FOREIGN KEY ("organization_id", "add_on_id") REFERENCES "add_ons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "add_on_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "add_on_taxes_tax_idx" to table: "add_on_taxes"
CREATE INDEX "add_on_taxes_tax_idx" ON "add_on_taxes" ("organization_id", "tax_id");
-- Create "dunning_campaigns" table
CREATE TABLE "dunning_campaigns" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "days_between_attempts" integer NOT NULL, "max_attempts" integer NOT NULL, "bcc_emails" text[] NOT NULL DEFAULT '{}', "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "dunning_campaigns_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "dunning_campaigns_days_between_attempts_check" CHECK (days_between_attempts >= 1), CONSTRAINT "dunning_campaigns_max_attempts_check" CHECK (max_attempts >= 1));
-- Create index "dunning_campaigns_code_live_key" to table: "dunning_campaigns"
CREATE UNIQUE INDEX "dunning_campaigns_code_live_key" ON "dunning_campaigns" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "billing_entities" table
CREATE TABLE "billing_entities" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "legal_name" text NULL, "legal_number" text NULL, "tax_id" text NULL, "email" text NULL, "phone" text NULL, "address_line1" text NOT NULL DEFAULT '', "address_line2" text NOT NULL DEFAULT '', "address_city" text NOT NULL DEFAULT '', "address_state" text NOT NULL DEFAULT '', "address_zipcode" text NOT NULL DEFAULT '', "address_country" text NOT NULL DEFAULT '', "logo" text NULL, "timezone" text NULL, "default_currency" text NULL, "document_locale" text NOT NULL, "document_numbering" text NOT NULL, "document_number_prefix" text NOT NULL, "invoice_footer" text NULL, "invoice_grace_period_days" integer NOT NULL DEFAULT 0, "net_payment_term_days" integer NOT NULL DEFAULT 0, "finalize_zero_amount_invoice" boolean NOT NULL, "skip_credit_invoice_payment_delay" boolean NOT NULL DEFAULT false, "issuing_date_anchor" text NOT NULL, "issuing_date_adjustment" text NOT NULL, "email_settings" text[] NOT NULL DEFAULT '{}', "eu_tax_management" boolean NOT NULL DEFAULT false, "einvoicing" boolean NOT NULL DEFAULT false, "is_default" boolean NOT NULL DEFAULT false, "applied_dunning_campaign_id" uuid NULL, "archived_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "billing_entities_applied_dunning_campaign_fkey" FOREIGN KEY ("organization_id", "applied_dunning_campaign_id") REFERENCES "dunning_campaigns" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_entities_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_entities_document_numbering_check" CHECK (document_numbering = ANY (ARRAY['per_customer'::text, 'per_billing_entity'::text])), CONSTRAINT "billing_entities_email_settings_check" CHECK ((email_settings <@ ARRAY['invoice.finalized'::text, 'credit_note.created'::text, 'payment_receipt.created'::text])), CONSTRAINT "billing_entities_invoice_grace_period_days_check" CHECK (invoice_grace_period_days >= 0), CONSTRAINT "billing_entities_issuing_date_adjustment_check" CHECK (issuing_date_adjustment = ANY (ARRAY['keep_anchor'::text, 'align_with_finalization_date'::text])), CONSTRAINT "billing_entities_issuing_date_anchor_check" CHECK (issuing_date_anchor = ANY (ARRAY['current_period_end'::text, 'next_period_start'::text])), CONSTRAINT "billing_entities_net_payment_term_days_check" CHECK (net_payment_term_days >= 0));
-- Create index "billing_entities_applied_dunning_campaign_idx" to table: "billing_entities"
CREATE INDEX "billing_entities_applied_dunning_campaign_idx" ON "billing_entities" ("organization_id", "applied_dunning_campaign_id") WHERE (applied_dunning_campaign_id IS NOT NULL);
-- Create index "billing_entities_code_live_key" to table: "billing_entities"
CREATE UNIQUE INDEX "billing_entities_code_live_key" ON "billing_entities" ("organization_id", "code") WHERE (archived_at IS NULL);
-- Create index "billing_entities_default_key" to table: "billing_entities"
CREATE UNIQUE INDEX "billing_entities_default_key" ON "billing_entities" ("organization_id") WHERE is_default;
-- Create "customers" table
CREATE TABLE "customers" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "external_id" text NOT NULL, "billing_entity_id" uuid NOT NULL, "customer_type" text NULL, "account_type" text NOT NULL, "name" text NULL, "firstname" text NULL, "lastname" text NULL, "legal_name" text NULL, "legal_number" text NULL, "tax_identification_number" text NULL, "email" text NULL, "phone" text NULL, "url" text NULL, "logo_url" text NULL, "billing_address_line1" text NOT NULL DEFAULT '', "billing_address_line2" text NOT NULL DEFAULT '', "billing_address_city" text NOT NULL DEFAULT '', "billing_address_state" text NOT NULL DEFAULT '', "billing_address_zipcode" text NOT NULL DEFAULT '', "billing_address_country" text NOT NULL DEFAULT '', "shipping_address_line1" text NOT NULL DEFAULT '', "shipping_address_line2" text NOT NULL DEFAULT '', "shipping_address_city" text NOT NULL DEFAULT '', "shipping_address_state" text NOT NULL DEFAULT '', "shipping_address_zipcode" text NOT NULL DEFAULT '', "shipping_address_country" text NOT NULL DEFAULT '', "currency" text NULL, "timezone" text NULL, "document_locale" text NULL, "invoice_grace_period_days" integer NULL, "net_payment_term_days" integer NULL, "finalize_zero_amount_invoice" text NOT NULL, "issuing_date_anchor" text NULL, "issuing_date_adjustment" text NULL, "skip_invoice_custom_sections" boolean NOT NULL DEFAULT false, "applied_dunning_campaign_id" uuid NULL, "exclude_from_dunning_campaign" boolean NOT NULL DEFAULT false, "dunning_campaign_attempts" jsonb NOT NULL DEFAULT '{}', "last_dunning_campaign_attempt_at" timestamptz NULL, "sequential_id" bigint NOT NULL DEFAULT 0, "slug" text NOT NULL DEFAULT '', "payment_receipt_counter" bigint NOT NULL DEFAULT 0, "metadata" jsonb NOT NULL DEFAULT '[]', "x402_agent_address" text NULL, "awaiting_wallet_refresh" boolean NOT NULL DEFAULT false, "wallet_refresh_generation" bigint NOT NULL DEFAULT 0, "wallet_refresh_claimed" bigint NOT NULL DEFAULT 0, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "customers_applied_dunning_campaign_fkey" FOREIGN KEY ("organization_id", "applied_dunning_campaign_id") REFERENCES "dunning_campaigns" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "customers_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "customers_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "customers_account_type_check" CHECK (account_type = ANY (ARRAY['customer'::text, 'partner'::text])), CONSTRAINT "customers_customer_type_check" CHECK (customer_type = ANY (ARRAY['company'::text, 'individual'::text])), CONSTRAINT "customers_dunning_campaign_attempts_check" CHECK (jsonb_typeof(dunning_campaign_attempts) = 'object'::text), CONSTRAINT "customers_finalize_zero_amount_invoice_check" CHECK (finalize_zero_amount_invoice = ANY (ARRAY['inherit'::text, 'skip'::text, 'finalize'::text])), CONSTRAINT "customers_invoice_grace_period_days_check" CHECK (invoice_grace_period_days >= 0), CONSTRAINT "customers_issuing_date_adjustment_check" CHECK (issuing_date_adjustment = ANY (ARRAY['keep_anchor'::text, 'align_with_finalization_date'::text])), CONSTRAINT "customers_issuing_date_anchor_check" CHECK (issuing_date_anchor = ANY (ARRAY['current_period_end'::text, 'next_period_start'::text])), CONSTRAINT "customers_metadata_check" CHECK (jsonb_typeof(metadata) = 'array'::text), CONSTRAINT "customers_net_payment_term_days_check" CHECK (net_payment_term_days >= 0));
-- Create index "customers_applied_dunning_campaign_idx" to table: "customers"
CREATE INDEX "customers_applied_dunning_campaign_idx" ON "customers" ("organization_id", "applied_dunning_campaign_id") WHERE (applied_dunning_campaign_id IS NOT NULL);
-- Create index "customers_awaiting_wallet_refresh_idx" to table: "customers"
CREATE INDEX "customers_awaiting_wallet_refresh_idx" ON "customers" ("organization_id", "id") WHERE awaiting_wallet_refresh;
-- Create index "customers_billing_entity_idx" to table: "customers"
CREATE INDEX "customers_billing_entity_idx" ON "customers" ("organization_id", "billing_entity_id");
-- Create index "customers_external_id_live_key" to table: "customers"
CREATE UNIQUE INDEX "customers_external_id_live_key" ON "customers" ("organization_id", "external_id") WHERE (deleted_at IS NULL);
-- Create index "customers_x402_agent_address_live_key" to table: "customers"
CREATE UNIQUE INDEX "customers_x402_agent_address_live_key" ON "customers" ("organization_id", "x402_agent_address") WHERE ((deleted_at IS NULL) AND (x402_agent_address IS NOT NULL));
-- Create "integrations" table
CREATE TABLE "integrations" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "category" text NOT NULL, "provider" text NOT NULL, "is_default" boolean NOT NULL DEFAULT false, "settings" jsonb NULL, "secrets" bytea NULL, "sync_invoices" boolean NOT NULL DEFAULT false, "sync_credit_notes" boolean NOT NULL DEFAULT false, "sync_payments" boolean NOT NULL DEFAULT false, "sync_subscriptions" boolean NOT NULL DEFAULT false, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integrations_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integrations_category_check" CHECK (category = ANY (ARRAY['payment'::text, 'accounting'::text, 'tax'::text, 'crm'::text, 'auth'::text])), CONSTRAINT "integrations_provider_check" CHECK (provider = ANY (ARRAY['stripe'::text, 'adyen'::text, 'gocardless'::text, 'cashfree'::text, 'moneyhash'::text, 'flutterwave'::text, 'netsuite'::text, 'xero'::text, 'anrok'::text, 'avalara'::text, 'hubspot'::text, 'salesforce'::text, 'okta'::text, 'entra_id'::text, 'oidc'::text])));
-- Create index "integrations_auth_domain_idx" to table: "integrations"
CREATE INDEX "integrations_auth_domain_idx" ON "integrations" ("provider", (lower((settings ->> 'domain'::text)))) WHERE (category = 'auth'::text);
-- Create index "integrations_default_key" to table: "integrations"
CREATE UNIQUE INDEX "integrations_default_key" ON "integrations" ("organization_id", "category") WHERE (is_default AND (deleted_at IS NULL));
-- Create index "integrations_other_code_key" to table: "integrations"
CREATE UNIQUE INDEX "integrations_other_code_key" ON "integrations" ("organization_id", "code") WHERE (category <> 'payment'::text);
-- Create index "integrations_payment_code_key" to table: "integrations"
CREATE UNIQUE INDEX "integrations_payment_code_key" ON "integrations" ("organization_id", "code") WHERE ((category = 'payment'::text) AND (deleted_at IS NULL));
-- Create index "integrations_provider_idx" to table: "integrations"
CREATE INDEX "integrations_provider_idx" ON "integrations" ("organization_id", "provider");
-- Create "payment_provider_customers" table
CREATE TABLE "payment_provider_customers" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "integration_id" uuid NOT NULL, "provider_customer_id" text NULL, "sync_with_provider" boolean NOT NULL DEFAULT false, "provider_payment_methods" text[] NOT NULL DEFAULT '{}', "is_default" boolean NOT NULL DEFAULT false, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payment_provider_customers_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_provider_customers_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_provider_customers_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "payment_provider_customers_customer_integration_live_key" to table: "payment_provider_customers"
CREATE UNIQUE INDEX "payment_provider_customers_customer_integration_live_key" ON "payment_provider_customers" ("organization_id", "customer_id", "integration_id") WHERE (deleted_at IS NULL);
-- Create index "payment_provider_customers_default_live_key" to table: "payment_provider_customers"
CREATE UNIQUE INDEX "payment_provider_customers_default_live_key" ON "payment_provider_customers" ("organization_id", "customer_id") WHERE (is_default AND (deleted_at IS NULL));
-- Create index "payment_provider_customers_integration_idx" to table: "payment_provider_customers"
CREATE INDEX "payment_provider_customers_integration_idx" ON "payment_provider_customers" ("organization_id", "integration_id") WHERE (deleted_at IS NULL);
-- Create index "payment_provider_customers_provider_customer_idx" to table: "payment_provider_customers"
CREATE INDEX "payment_provider_customers_provider_customer_idx" ON "payment_provider_customers" ("organization_id", "integration_id", "provider_customer_id") WHERE (deleted_at IS NULL);
-- Create "payment_methods" table
CREATE TABLE "payment_methods" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "integration_id" uuid NULL, "payment_provider_customer_id" uuid NULL, "provider_method_id" text NOT NULL, "details" jsonb NOT NULL, "is_default" boolean NOT NULL DEFAULT false, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payment_methods_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_methods_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_methods_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_methods_provider_customer_fkey" FOREIGN KEY ("organization_id", "payment_provider_customer_id") REFERENCES "payment_provider_customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_methods_provider_method_id_check" CHECK (provider_method_id <> ''::text));
-- Create index "payment_methods_customer_idx" to table: "payment_methods"
CREATE INDEX "payment_methods_customer_idx" ON "payment_methods" ("organization_id", "customer_id");
-- Create index "payment_methods_default_live_key" to table: "payment_methods"
CREATE UNIQUE INDEX "payment_methods_default_live_key" ON "payment_methods" ("organization_id", "customer_id") WHERE (is_default AND (deleted_at IS NULL));
-- Create index "payment_methods_provider_customer_idx" to table: "payment_methods"
CREATE INDEX "payment_methods_provider_customer_idx" ON "payment_methods" ("organization_id", "payment_provider_customer_id");
-- Create index "payment_methods_provider_method_idx" to table: "payment_methods"
CREATE INDEX "payment_methods_provider_method_idx" ON "payment_methods" ("organization_id", "integration_id", "provider_method_id") WHERE (deleted_at IS NULL);
-- Create index "payment_methods_provider_method_live_key" to table: "payment_methods"
CREATE UNIQUE INDEX "payment_methods_provider_method_live_key" ON "payment_methods" ("organization_id", "payment_provider_customer_id", "provider_method_id") WHERE (deleted_at IS NULL);
-- Create "x402_connections" table
CREATE TABLE "x402_connections" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "facilitator" text NOT NULL DEFAULT 'coinbase_cdp', "asset" text NOT NULL DEFAULT 'usdc', "networks" text[] NOT NULL DEFAULT '{}', "payout_addresses" jsonb NOT NULL, "auto_create_customers" boolean NOT NULL DEFAULT true, "allowed_origins" text[] NOT NULL DEFAULT '{}', "secrets" bytea NOT NULL, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "x402_connections_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_connections_asset_check" CHECK (asset = 'usdc'::text), CONSTRAINT "x402_connections_facilitator_check" CHECK (facilitator = 'coinbase_cdp'::text), CONSTRAINT "x402_connections_payout_addresses_check" CHECK (jsonb_typeof(payout_addresses) = 'object'::text));
-- Create index "x402_connections_code_live_key" to table: "x402_connections"
CREATE UNIQUE INDEX "x402_connections_code_live_key" ON "x402_connections" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "invoices" table
CREATE TABLE "invoices" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "billing_entity_id" uuid NOT NULL, "invoice_type" text NOT NULL, "status" text NOT NULL, "payment_status" text NOT NULL, "tax_status" text NULL, "number" text NOT NULL, "sequential_id" bigint NULL, "billing_entity_sequential_id" bigint NULL, "currency" text NOT NULL, "fees_amount" bigint NOT NULL, "progressive_billing_credit_amount" bigint NOT NULL, "coupons_amount" bigint NOT NULL, "sub_total_excluding_taxes_amount" bigint NOT NULL, "taxes_amount" bigint NOT NULL, "taxes_rate" numeric NOT NULL, "sub_total_including_taxes_amount" bigint NOT NULL, "credit_notes_amount" bigint NOT NULL, "prepaid_credit_amount" bigint NOT NULL, "prepaid_granted_credit_amount" bigint NOT NULL, "prepaid_purchased_credit_amount" bigint NOT NULL, "total_amount" bigint NOT NULL, "total_paid_amount" bigint NOT NULL, "offsetted_amount" bigint NOT NULL, "issuing_date" date NULL, "payment_due_date" date NULL, "expected_finalization_date" date NULL, "applied_grace_period_days" integer NOT NULL, "net_payment_term_days" integer NOT NULL, "payment_overdue" boolean NOT NULL, "payment_dispute_lost_at" timestamptz NULL, "self_billed" boolean NOT NULL, "voided_invoice_id" uuid NULL, "skip_automatic_payment" boolean NOT NULL, "payment_method_type" text NULL, "payment_method_id" uuid NULL, "purchase_order_number" text NULL, "x402_connection_id" uuid NULL, "x402_payment_token" text NULL, "metadata" jsonb NOT NULL, "file" text NULL, "xml_file" text NULL, "ready_for_payment_processing" boolean NOT NULL, "refresh_requested" boolean NOT NULL, "finalized_at" timestamptz NULL, "voided_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "payment_attempts" integer NOT NULL DEFAULT 0, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoices_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_voided_invoice_fkey" FOREIGN KEY ("organization_id", "voided_invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_x402_connection_fkey" FOREIGN KEY ("organization_id", "x402_connection_id") REFERENCES "x402_connections" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoices_currency_check" CHECK (currency <> ''::text), CONSTRAINT "invoices_invoice_type_check" CHECK (invoice_type = ANY (ARRAY['subscription'::text, 'credit'::text, 'one_off'::text, 'advance_charges'::text, 'progressive_billing'::text, 'contract'::text])), CONSTRAINT "invoices_payment_attempts_check" CHECK (payment_attempts >= 0), CONSTRAINT "invoices_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "invoices_payment_status_check" CHECK (payment_status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text])), CONSTRAINT "invoices_status_check" CHECK (status = ANY (ARRAY['generating'::text, 'draft'::text, 'open'::text, 'finalized'::text, 'closed'::text, 'voided'::text, 'failed'::text, 'deleted'::text])), CONSTRAINT "invoices_tax_status_check" CHECK (tax_status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "invoices_billing_entity_idx" to table: "invoices"
CREATE INDEX "invoices_billing_entity_idx" ON "invoices" ("organization_id", "billing_entity_id");
-- Create index "invoices_customer_idx" to table: "invoices"
CREATE INDEX "invoices_customer_idx" ON "invoices" ("organization_id", "customer_id", "billing_entity_id");
-- Create index "invoices_drafts_idx" to table: "invoices"
CREATE INDEX "invoices_drafts_idx" ON "invoices" ("organization_id", "expected_finalization_date") WHERE (status = 'draft'::text);
-- Create index "invoices_finalized_at_idx" to table: "invoices"
CREATE INDEX "invoices_finalized_at_idx" ON "invoices" ("organization_id", "finalized_at") WHERE (finalized_at IS NOT NULL);
-- Create index "invoices_generating_idx" to table: "invoices"
CREATE INDEX "invoices_generating_idx" ON "invoices" ("organization_id", "created_at") WHERE (status = 'generating'::text);
-- Create index "invoices_number_key" to table: "invoices"
CREATE UNIQUE INDEX "invoices_number_key" ON "invoices" ("organization_id", "number") WHERE ((number <> ''::text) AND (number !~~ '%-DRAFT'::text));
-- Create index "invoices_overdue_idx" to table: "invoices"
CREATE INDEX "invoices_overdue_idx" ON "invoices" ("organization_id", "payment_due_date") WHERE ((status = 'finalized'::text) AND (NOT payment_overdue));
-- Create index "invoices_payment_method_idx" to table: "invoices"
CREATE INDEX "invoices_payment_method_idx" ON "invoices" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "invoices_purchase_order_number_idx" to table: "invoices"
CREATE INDEX "invoices_purchase_order_number_idx" ON "invoices" ("organization_id", (lower(purchase_order_number))) WHERE (purchase_order_number IS NOT NULL);
-- Create index "invoices_voided_invoice_idx" to table: "invoices"
CREATE INDEX "invoices_voided_invoice_idx" ON "invoices" ("organization_id", "voided_invoice_id") WHERE (voided_invoice_id IS NOT NULL);
-- Create index "invoices_x402_connection_idx" to table: "invoices"
CREATE INDEX "invoices_x402_connection_idx" ON "invoices" ("organization_id", "x402_connection_id") WHERE (x402_connection_id IS NOT NULL);
-- Create index "invoices_x402_payment_token_key" to table: "invoices"
CREATE UNIQUE INDEX "invoices_x402_payment_token_key" ON "invoices" ("x402_payment_token") WHERE (x402_payment_token IS NOT NULL);
-- Create "plans" table
CREATE TABLE "plans" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "invoice_display_name" text NULL, "description" text NULL, "billing_interval" text NOT NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "pay_in_advance" boolean NOT NULL DEFAULT false, "trial_period_days" integer NOT NULL DEFAULT 0, "bill_charges_monthly" boolean NULL, "bill_fixed_charges_monthly" boolean NULL, "parent_id" uuid NULL, "metadata" jsonb NULL, "status" text NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "plans_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "plans_parent_fkey" FOREIGN KEY ("organization_id", "parent_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "plans_amount_check" CHECK (amount >= 0), CONSTRAINT "plans_billing_interval_check" CHECK (billing_interval = ANY (ARRAY['weekly'::text, 'monthly'::text, 'quarterly'::text, 'semiannual'::text, 'yearly'::text])), CONSTRAINT "plans_parent_id_check" CHECK (parent_id <> id), CONSTRAINT "plans_status_check" CHECK (status = ANY (ARRAY['active'::text, 'pending_deletion'::text, 'deleted'::text])), CONSTRAINT "plans_trial_period_days_check" CHECK (trial_period_days >= 0));
-- Create index "plans_code_key" to table: "plans"
CREATE UNIQUE INDEX "plans_code_key" ON "plans" ("organization_id", "code") WHERE ((parent_id IS NULL) AND (status <> 'deleted'::text));
-- Create index "plans_parent_idx" to table: "plans"
CREATE INDEX "plans_parent_idx" ON "plans" ("organization_id", "parent_id") WHERE (parent_id IS NOT NULL);
-- Create "subscriptions" table
CREATE TABLE "subscriptions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "external_id" text NOT NULL, "customer_id" uuid NOT NULL, "plan_id" uuid NULL, "contract" boolean NOT NULL DEFAULT false, "billing_anchor_date" date NULL, "name" text NULL, "billing_time" text NOT NULL, "status" text NOT NULL, "subscription_at" timestamptz NOT NULL, "started_at" timestamptz NULL, "ending_at" timestamptz NULL, "terminated_at" timestamptz NULL, "canceled_at" timestamptz NULL, "trial_ended_at" timestamptz NULL, "cancellation_reason" text NULL, "previous_subscription_id" uuid NULL, "on_termination_credit_note" text NULL, "on_termination_invoice" text NOT NULL, "payment_method_type" text NOT NULL, "payment_method_id" uuid NULL, "progressive_billing_disabled" boolean NOT NULL, "consolidate_invoice" boolean NOT NULL, "purchase_order_number" text NULL, "billing_entity_id" uuid NULL, "skip_invoice_custom_sections" boolean NOT NULL, "next_billing_at" timestamptz NULL, "skip_daily_usage" boolean NOT NULL DEFAULT false, "last_received_event_on" date NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "subscriptions_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_previous_subscription_fkey" FOREIGN KEY ("organization_id", "previous_subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscriptions_billing_anchor_date_check" CHECK (contract OR (billing_anchor_date IS NULL)), CONSTRAINT "subscriptions_billing_time_check" CHECK (billing_time = ANY (ARRAY['calendar'::text, 'anniversary'::text])), CONSTRAINT "subscriptions_cancellation_reason_check" CHECK (cancellation_reason = ANY (ARRAY['payment_failed'::text, 'timeout'::text, 'manual'::text])), CONSTRAINT "subscriptions_on_termination_credit_note_check" CHECK (on_termination_credit_note = ANY (ARRAY['credit'::text, 'refund'::text, 'offset'::text, 'skip'::text])), CONSTRAINT "subscriptions_on_termination_invoice_check" CHECK (on_termination_invoice = ANY (ARRAY['generate'::text, 'skip'::text])), CONSTRAINT "subscriptions_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "subscriptions_plan_check" CHECK (contract OR (plan_id IS NOT NULL)), CONSTRAINT "subscriptions_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'incomplete'::text, 'active'::text, 'terminated'::text, 'canceled'::text])));
-- Create index "subscriptions_billing_entity_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_billing_entity_idx" ON "subscriptions" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "subscriptions_customer_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_customer_idx" ON "subscriptions" ("organization_id", "customer_id");
-- Create index "subscriptions_ending_at_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_ending_at_idx" ON "subscriptions" ("organization_id", "ending_at") WHERE ((status = 'active'::text) AND (ending_at IS NOT NULL));
-- Create index "subscriptions_external_id_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_external_id_idx" ON "subscriptions" ("organization_id", "external_id");
-- Create index "subscriptions_external_id_key" to table: "subscriptions"
CREATE UNIQUE INDEX "subscriptions_external_id_key" ON "subscriptions" ("organization_id", "external_id", "status") WHERE (status = ANY (ARRAY['pending'::text, 'incomplete'::text, 'active'::text]));
-- Create index "subscriptions_next_billing_at_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_next_billing_at_idx" ON "subscriptions" ("organization_id", "next_billing_at") WHERE ((status = 'active'::text) AND (next_billing_at IS NOT NULL));
-- Create index "subscriptions_payment_method_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_payment_method_idx" ON "subscriptions" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "subscriptions_plan_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_plan_idx" ON "subscriptions" ("organization_id", "plan_id");
-- Create index "subscriptions_previous_subscription_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_previous_subscription_idx" ON "subscriptions" ("organization_id", "previous_subscription_id") WHERE (previous_subscription_id IS NOT NULL);
-- Create index "subscriptions_subscription_at_idx" to table: "subscriptions"
CREATE INDEX "subscriptions_subscription_at_idx" ON "subscriptions" ("organization_id", "subscription_at") WHERE ((status = 'pending'::text) AND (previous_subscription_id IS NULL));
-- Create "adjusted_fees" table
CREATE TABLE "adjusted_fees" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "fee_id" uuid NULL, "subscription_id" uuid NULL, "charge_id" uuid NULL, "charge_filter_id" uuid NULL, "fixed_charge_id" uuid NULL, "fee_type" text NOT NULL, "grouped_by" jsonb NOT NULL, "charges_from_datetime" timestamptz NOT NULL, "charges_to_datetime" timestamptz NOT NULL, "fixed_charges_from_datetime" timestamptz NOT NULL, "fixed_charges_to_datetime" timestamptz NOT NULL, "mode" text NOT NULL, "invoice_display_name" text NULL, "units" numeric NOT NULL, "unit_precise_amount" numeric NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "adjusted_fees_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "adjusted_fees_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "adjusted_fees_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "adjusted_fees_fee_type_check" CHECK (fee_type = ANY (ARRAY['subscription'::text, 'charge'::text, 'fixed_charge'::text, 'add_on'::text, 'credit'::text, 'commitment'::text, 'product'::text])), CONSTRAINT "adjusted_fees_grouped_by_check" CHECK (jsonb_typeof(grouped_by) = 'object'::text), CONSTRAINT "adjusted_fees_mode_check" CHECK (mode = ANY (ARRAY['display_name'::text, 'units'::text, 'units_and_unit_price'::text])));
-- Create index "adjusted_fees_fee_key" to table: "adjusted_fees"
CREATE UNIQUE INDEX "adjusted_fees_fee_key" ON "adjusted_fees" ("organization_id", "fee_id") WHERE (fee_id IS NOT NULL);
-- Create index "adjusted_fees_invoice_idx" to table: "adjusted_fees"
CREATE INDEX "adjusted_fees_invoice_idx" ON "adjusted_fees" ("organization_id", "invoice_id");
-- Create index "adjusted_fees_subscription_idx" to table: "adjusted_fees"
CREATE INDEX "adjusted_fees_subscription_idx" ON "adjusted_fees" ("organization_id", "subscription_id") WHERE (subscription_id IS NOT NULL);
-- Create "billable_metrics" table
CREATE TABLE "billable_metrics" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "aggregation_type" text NOT NULL, "field_name" text NULL, "weighted_interval" text NULL, "recurring" boolean NOT NULL DEFAULT false, "expression" text NULL, "rounding_function" text NULL, "rounding_precision" integer NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "billable_metrics_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billable_metrics_aggregation_type_check" CHECK (aggregation_type = ANY (ARRAY['count'::text, 'sum'::text, 'max'::text, 'unique_count'::text, 'weighted_sum'::text, 'latest'::text])), CONSTRAINT "billable_metrics_rounding_function_check" CHECK (rounding_function = ANY (ARRAY['round'::text, 'floor'::text, 'ceil'::text])), CONSTRAINT "billable_metrics_weighted_interval_check" CHECK (weighted_interval = 'seconds'::text));
-- Create index "billable_metrics_code_key" to table: "billable_metrics"
CREATE UNIQUE INDEX "billable_metrics_code_key" ON "billable_metrics" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "wallets" table
CREATE TABLE "wallets" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "code" text NULL, "name" text NULL, "status" text NOT NULL, "currency" text NOT NULL, "rate_amount" numeric NOT NULL, "priority" integer NOT NULL, "expiration_at" timestamptz NULL, "balance_amount" bigint NOT NULL DEFAULT 0, "credits_balance" numeric NOT NULL DEFAULT 0, "ongoing_balance_amount" bigint NOT NULL DEFAULT 0, "credits_ongoing_balance" numeric NOT NULL DEFAULT 0, "ongoing_usage_balance_amount" bigint NOT NULL DEFAULT 0, "credits_ongoing_usage_balance" numeric NOT NULL DEFAULT 0, "ongoing_billable_metric_amounts" jsonb NOT NULL DEFAULT '{}', "consumed_amount" bigint NOT NULL DEFAULT 0, "consumed_credits" numeric NOT NULL DEFAULT 0, "paid_top_up_min_amount" bigint NULL, "paid_top_up_max_amount" bigint NULL, "invoice_requires_successful_payment" boolean NOT NULL DEFAULT false, "allowed_fee_types" text[] NOT NULL DEFAULT '{}', "traceable" boolean NOT NULL DEFAULT false, "purchase_order_number" text NULL, "x402_enabled" boolean NOT NULL DEFAULT false, "billing_entity_id" uuid NULL, "payment_method_type" text NULL, "payment_method_id" uuid NULL, "last_balance_sync_at" timestamptz NULL, "last_consumed_credit_at" timestamptz NULL, "depleted_ongoing_balance" boolean NOT NULL DEFAULT false, "metadata" jsonb NULL, "skip_invoice_custom_sections" boolean NOT NULL DEFAULT false, "invoice_custom_section_ids" uuid[] NOT NULL DEFAULT '{}', "terminated_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "wallets_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallets_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallets_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallets_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallets_allowed_fee_types_check" CHECK ((allowed_fee_types <@ ARRAY['subscription'::text, 'charge'::text, 'fixed_charge'::text, 'add_on'::text, 'credit'::text, 'commitment'::text, 'product'::text])), CONSTRAINT "wallets_metadata_check" CHECK (jsonb_typeof(metadata) = 'array'::text), CONSTRAINT "wallets_paid_top_up_max_amount_check" CHECK (paid_top_up_max_amount > 0), CONSTRAINT "wallets_paid_top_up_min_amount_check" CHECK (paid_top_up_min_amount > 0), CONSTRAINT "wallets_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "wallets_priority_check" CHECK ((priority >= 1) AND (priority <= 50)), CONSTRAINT "wallets_rate_amount_check" CHECK (rate_amount > (0)::numeric), CONSTRAINT "wallets_status_check" CHECK (status = ANY (ARRAY['active'::text, 'terminated'::text])));
-- Create index "wallets_billing_entity_idx" to table: "wallets"
CREATE INDEX "wallets_billing_entity_idx" ON "wallets" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "wallets_code_active_key" to table: "wallets"
CREATE UNIQUE INDEX "wallets_code_active_key" ON "wallets" ("organization_id", "customer_id", "code") WHERE ((status = 'active'::text) AND (code IS NOT NULL));
-- Create index "wallets_customer_idx" to table: "wallets"
CREATE INDEX "wallets_customer_idx" ON "wallets" ("organization_id", "customer_id");
-- Create index "wallets_expiration_idx" to table: "wallets"
CREATE INDEX "wallets_expiration_idx" ON "wallets" ("organization_id", "expiration_at") WHERE ((status = 'active'::text) AND (expiration_at IS NOT NULL));
-- Create index "wallets_payment_method_idx" to table: "wallets"
CREATE INDEX "wallets_payment_method_idx" ON "wallets" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "wallets_x402_enabled_idx" to table: "wallets"
CREATE INDEX "wallets_x402_enabled_idx" ON "wallets" ("organization_id", "customer_id") WHERE x402_enabled;
-- Create "alerts" table
CREATE TABLE "alerts" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NULL, "alert_type" text NOT NULL, "subscription_external_id" text NULL, "wallet_id" uuid NULL, "billable_metric_id" uuid NULL, "direction" text NOT NULL, "previous_value" numeric NOT NULL, "last_processed_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "alerts_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "alerts_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "alerts_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "alerts_alert_type_check" CHECK (alert_type = ANY (ARRAY['current_usage_amount'::text, 'billable_metric_current_usage_amount'::text, 'billable_metric_current_usage_units'::text, 'lifetime_usage_amount'::text, 'billable_metric_lifetime_usage_units'::text, 'wallet_balance_amount'::text, 'wallet_credits_balance'::text, 'wallet_ongoing_balance_amount'::text, 'wallet_credits_ongoing_balance'::text])), CONSTRAINT "alerts_direction_check" CHECK (direction = ANY (ARRAY['increasing'::text, 'decreasing'::text])));
-- Create index "alerts_billable_metric_idx" to table: "alerts"
CREATE INDEX "alerts_billable_metric_idx" ON "alerts" ("organization_id", "billable_metric_id") WHERE ((billable_metric_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "alerts_subscription_code_key" to table: "alerts"
CREATE UNIQUE INDEX "alerts_subscription_code_key" ON "alerts" ("organization_id", "subscription_external_id", "code") WHERE ((wallet_id IS NULL) AND (deleted_at IS NULL));
-- Create index "alerts_wallet_alert_type_key" to table: "alerts"
CREATE UNIQUE INDEX "alerts_wallet_alert_type_key" ON "alerts" ("organization_id", "wallet_id", "alert_type") WHERE ((wallet_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "alerts_wallet_code_key" to table: "alerts"
CREATE UNIQUE INDEX "alerts_wallet_code_key" ON "alerts" ("organization_id", "wallet_id", "code") WHERE ((wallet_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create "alert_thresholds" table
CREATE TABLE "alert_thresholds" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "alert_id" uuid NOT NULL, "position" integer NOT NULL, "code" text NULL, "value" numeric NOT NULL, "recurring" boolean NOT NULL, "notify_on" text[] NOT NULL DEFAULT '{triggered}', PRIMARY KEY ("organization_id", "alert_id", "position"), CONSTRAINT "alert_thresholds_alert_fkey" FOREIGN KEY ("organization_id", "alert_id") REFERENCES "alerts" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create "api_keys" table
CREATE TABLE "api_keys" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "name" text NULL, "token_hash" bytea NOT NULL, "prefix" text NOT NULL, "permissions" jsonb NOT NULL DEFAULT '{}', "expires_at" timestamptz NULL, "last_used_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "api_keys_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "api_keys_permissions_check" CHECK (jsonb_typeof(permissions) = 'object'::text), CONSTRAINT "api_keys_prefix_check" CHECK (prefix <> ''::text));
-- Create index "api_keys_token_hash_key" to table: "api_keys"
CREATE UNIQUE INDEX "api_keys_token_hash_key" ON "api_keys" ("token_hash");
-- Create "api_key_uses" table
CREATE TABLE "api_key_uses" ("organization_id" uuid NOT NULL, "api_key_id" uuid NOT NULL, "last_used_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "api_key_id"), CONSTRAINT "api_key_uses_api_key_fkey" FOREIGN KEY ("organization_id", "api_key_id") REFERENCES "api_keys" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "api_key_uses_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create "api_logs" table
CREATE TABLE "api_logs" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "api_key_id" uuid NOT NULL, "client" text NOT NULL, "http_method" text NOT NULL, "http_status" integer NOT NULL, "request_origin" text NOT NULL, "request_path" text NOT NULL, "request_body" jsonb NULL, "request_response" jsonb NULL, "api_version" text NOT NULL, "logged_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "api_logs_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "api_logs_http_method_check" CHECK (http_method = ANY (ARRAY['get'::text, 'post'::text, 'put'::text, 'delete'::text, 'patch'::text])));
-- Create index "api_logs_logged_at_idx" to table: "api_logs"
CREATE INDEX "api_logs_logged_at_idx" ON "api_logs" ("organization_id", "logged_at" DESC, "id");
-- Create "coupons" table
CREATE TABLE "coupons" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "coupon_type" text NOT NULL, "amount" bigint NULL, "amount_currency" text NULL, "percentage_rate" numeric NULL, "frequency" text NOT NULL, "frequency_duration" integer NULL, "reusable" boolean NOT NULL DEFAULT true, "expiration" text NOT NULL, "expiration_at" timestamptz NULL, "status" text NOT NULL, "terminated_at" timestamptz NULL, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "coupons_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "coupons_coupon_type_check" CHECK (coupon_type = ANY (ARRAY['fixed_amount'::text, 'percentage'::text])), CONSTRAINT "coupons_expiration_check" CHECK (expiration = ANY (ARRAY['no_expiration'::text, 'time_limit'::text])), CONSTRAINT "coupons_frequency_check" CHECK (frequency = ANY (ARRAY['once'::text, 'recurring'::text, 'forever'::text])), CONSTRAINT "coupons_status_check" CHECK (status = ANY (ARRAY['active'::text, 'terminated'::text])));
-- Create index "coupons_code_kept_key" to table: "coupons"
CREATE UNIQUE INDEX "coupons_code_kept_key" ON "coupons" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create index "coupons_expiration_at_idx" to table: "coupons"
CREATE INDEX "coupons_expiration_at_idx" ON "coupons" ("expiration_at") WHERE ((status = 'active'::text) AND (expiration = 'time_limit'::text) AND (deleted_at IS NULL));
-- Create "applied_coupons" table
CREATE TABLE "applied_coupons" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "coupon_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "amount" bigint NULL, "amount_currency" text NULL, "percentage_rate" numeric NULL, "frequency" text NOT NULL, "frequency_duration" integer NULL, "frequency_duration_remaining" integer NULL, "remaining_amount" bigint NULL, "status" text NOT NULL, "terminated_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "applied_coupons_coupon_fkey" FOREIGN KEY ("organization_id", "coupon_id") REFERENCES "coupons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "applied_coupons_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "applied_coupons_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "applied_coupons_frequency_check" CHECK (frequency = ANY (ARRAY['once'::text, 'recurring'::text, 'forever'::text])), CONSTRAINT "applied_coupons_status_check" CHECK (status = ANY (ARRAY['active'::text, 'terminated'::text])));
-- Create index "applied_coupons_coupon_idx" to table: "applied_coupons"
CREATE INDEX "applied_coupons_coupon_idx" ON "applied_coupons" ("organization_id", "coupon_id");
-- Create index "applied_coupons_customer_idx" to table: "applied_coupons"
CREATE INDEX "applied_coupons_customer_idx" ON "applied_coupons" ("organization_id", "customer_id", "created_at");
-- Create "applied_invoice_custom_sections" table
CREATE TABLE "applied_invoice_custom_sections" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "display_name" text NULL, "details" text NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "applied_invoice_custom_sections_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "applied_invoice_custom_sections_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "applied_invoice_custom_sections_invoice_idx" to table: "applied_invoice_custom_sections"
CREATE INDEX "applied_invoice_custom_sections_invoice_idx" ON "applied_invoice_custom_sections" ("organization_id", "invoice_id");
-- Create "usage_thresholds" table
CREATE TABLE "usage_thresholds" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_id" uuid NULL, "subscription_id" uuid NULL, "amount" bigint NOT NULL, "recurring" boolean NOT NULL DEFAULT false, "threshold_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "usage_thresholds_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_thresholds_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_thresholds_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_thresholds_amount_check" CHECK (amount > 0), CONSTRAINT "usage_thresholds_owner_check" CHECK ((plan_id IS NULL) <> (subscription_id IS NULL)));
-- Create index "usage_thresholds_plan_amount_key" to table: "usage_thresholds"
CREATE UNIQUE INDEX "usage_thresholds_plan_amount_key" ON "usage_thresholds" ("organization_id", "plan_id", "amount") WHERE ((plan_id IS NOT NULL) AND (NOT recurring) AND (deleted_at IS NULL));
-- Create index "usage_thresholds_plan_idx" to table: "usage_thresholds"
CREATE INDEX "usage_thresholds_plan_idx" ON "usage_thresholds" ("organization_id", "plan_id") WHERE ((plan_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "usage_thresholds_plan_recurring_key" to table: "usage_thresholds"
CREATE UNIQUE INDEX "usage_thresholds_plan_recurring_key" ON "usage_thresholds" ("organization_id", "plan_id") WHERE ((plan_id IS NOT NULL) AND recurring AND (deleted_at IS NULL));
-- Create index "usage_thresholds_subscription_amount_key" to table: "usage_thresholds"
CREATE UNIQUE INDEX "usage_thresholds_subscription_amount_key" ON "usage_thresholds" ("organization_id", "subscription_id", "amount") WHERE ((subscription_id IS NOT NULL) AND (NOT recurring) AND (deleted_at IS NULL));
-- Create index "usage_thresholds_subscription_idx" to table: "usage_thresholds"
CREATE INDEX "usage_thresholds_subscription_idx" ON "usage_thresholds" ("organization_id", "subscription_id") WHERE ((subscription_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "usage_thresholds_subscription_recurring_key" to table: "usage_thresholds"
CREATE UNIQUE INDEX "usage_thresholds_subscription_recurring_key" ON "usage_thresholds" ("organization_id", "subscription_id") WHERE ((subscription_id IS NOT NULL) AND recurring AND (deleted_at IS NULL));
-- Create "applied_usage_thresholds" table
CREATE TABLE "applied_usage_thresholds" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "usage_threshold_id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "lifetime_usage_amount" bigint NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "applied_usage_thresholds_invoice_threshold_key" UNIQUE ("organization_id", "invoice_id", "usage_threshold_id"), CONSTRAINT "applied_usage_thresholds_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "applied_usage_thresholds_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "applied_usage_thresholds_usage_threshold_fkey" FOREIGN KEY ("organization_id", "usage_threshold_id") REFERENCES "usage_thresholds" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "applied_usage_thresholds_lifetime_usage_amount_check" CHECK (lifetime_usage_amount >= 0));
-- Create index "applied_usage_thresholds_subscription_idx" to table: "applied_usage_thresholds"
CREATE INDEX "applied_usage_thresholds_subscription_idx" ON "applied_usage_thresholds" ("organization_id", "subscription_id");
-- Create index "applied_usage_thresholds_usage_threshold_idx" to table: "applied_usage_thresholds"
CREATE INDEX "applied_usage_thresholds_usage_threshold_idx" ON "applied_usage_thresholds" ("organization_id", "usage_threshold_id");
-- Create "billable_metric_filters" table
CREATE TABLE "billable_metric_filters" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "billable_metric_id" uuid NOT NULL, "key" text NOT NULL, "filter_values" text[] NOT NULL, "position" integer NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "billable_metric_filters_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "billable_metric_filters_key_idx" to table: "billable_metric_filters"
CREATE UNIQUE INDEX "billable_metric_filters_key_idx" ON "billable_metric_filters" ("organization_id", "billable_metric_id", "key") WHERE (deleted_at IS NULL);
-- Create "invoice_custom_sections" table
CREATE TABLE "invoice_custom_sections" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "display_name" text NULL, "details" text NULL, "description" text NULL, "section_type" text NOT NULL, "deleted_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_custom_sections_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_custom_sections_section_type_check" CHECK (section_type = ANY (ARRAY['manual'::text, 'system_generated'::text])));
-- Create index "invoice_custom_sections_code_key" to table: "invoice_custom_sections"
CREATE UNIQUE INDEX "invoice_custom_sections_code_key" ON "invoice_custom_sections" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "billing_entity_invoice_custom_sections" table
CREATE TABLE "billing_entity_invoice_custom_sections" ("organization_id" uuid NOT NULL, "billing_entity_id" uuid NOT NULL, "invoice_custom_section_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "billing_entity_id", "invoice_custom_section_id"), CONSTRAINT "billing_entity_invoice_custom_sections_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_entity_invoice_custom_sections_section_fkey" FOREIGN KEY ("organization_id", "invoice_custom_section_id") REFERENCES "invoice_custom_sections" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "billing_entity_invoice_custom_sections_section_idx" to table: "billing_entity_invoice_custom_sections"
CREATE INDEX "billing_entity_invoice_custom_sections_section_idx" ON "billing_entity_invoice_custom_sections" ("organization_id", "invoice_custom_section_id");
-- Create "billing_entity_taxes" table
CREATE TABLE "billing_entity_taxes" ("organization_id" uuid NOT NULL, "billing_entity_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "billing_entity_id", "tax_id"), CONSTRAINT "billing_entity_taxes_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_entity_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "billing_entity_taxes_tax_idx" to table: "billing_entity_taxes"
CREATE INDEX "billing_entity_taxes_tax_idx" ON "billing_entity_taxes" ("organization_id", "tax_id");
-- Create "integration_customers" table
CREATE TABLE "integration_customers" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "integration_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "category" text NOT NULL, "external_customer_id" text NOT NULL DEFAULT '', "subsidiary_id" text NULL, "sync_with_provider" boolean NOT NULL DEFAULT false, "is_default" boolean NOT NULL DEFAULT false, "settings" jsonb NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integration_customers_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_customers_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_customers_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_customers_category_check" CHECK (category = ANY (ARRAY['payment'::text, 'accounting'::text, 'tax'::text, 'crm'::text, 'auth'::text])));
-- Create index "integration_customers_customer_idx" to table: "integration_customers"
CREATE INDEX "integration_customers_customer_idx" ON "integration_customers" ("organization_id", "customer_id", "id");
-- Create index "integration_customers_default_key" to table: "integration_customers"
CREATE UNIQUE INDEX "integration_customers_default_key" ON "integration_customers" ("organization_id", "customer_id", "category") WHERE is_default;
-- Create index "integration_customers_external_customer_idx" to table: "integration_customers"
CREATE INDEX "integration_customers_external_customer_idx" ON "integration_customers" ("organization_id", "integration_id", "external_customer_id") WHERE (external_customer_id <> ''::text);
-- Create index "integration_customers_integration_idx" to table: "integration_customers"
CREATE INDEX "integration_customers_integration_idx" ON "integration_customers" ("organization_id", "integration_id");
-- Create index "integration_customers_tax_key" to table: "integration_customers"
CREATE UNIQUE INDEX "integration_customers_tax_key" ON "integration_customers" ("organization_id", "customer_id") WHERE (category = 'tax'::text);
-- Create "recurring_transaction_rules" table
CREATE TABLE "recurring_transaction_rules" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "wallet_id" uuid NOT NULL, "trigger" text NOT NULL, "interval" text NULL, "threshold_credits" numeric NULL, "method" text NOT NULL, "paid_credits" numeric NOT NULL DEFAULT 0, "granted_credits" numeric NOT NULL DEFAULT 0, "target_ongoing_balance" numeric NULL, "grants_target_top_up" boolean NOT NULL DEFAULT false, "started_at" timestamptz NULL, "expiration_at" timestamptz NULL, "status" text NOT NULL, "invoice_requires_successful_payment" boolean NOT NULL DEFAULT false, "transaction_metadata" jsonb NOT NULL DEFAULT '[]', "transaction_name" text NULL, "ignore_paid_top_up_limits" boolean NOT NULL DEFAULT false, "purchase_order_number" text NULL, "payment_method_type" text NULL, "payment_method_id" uuid NULL, "skip_invoice_custom_sections" boolean NOT NULL DEFAULT false, "invoice_custom_section_ids" uuid[] NOT NULL DEFAULT '{}', "terminated_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "recurring_transaction_rules_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "recurring_transaction_rules_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "recurring_transaction_rules_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "recurring_transaction_rules_granted_credits_check" CHECK (granted_credits >= (0)::numeric), CONSTRAINT "recurring_transaction_rules_interval_check" CHECK ("interval" = ANY (ARRAY['weekly'::text, 'monthly'::text, 'quarterly'::text, 'semiannual'::text, 'yearly'::text])), CONSTRAINT "recurring_transaction_rules_method_check" CHECK (method = ANY (ARRAY['fixed'::text, 'target'::text])), CONSTRAINT "recurring_transaction_rules_paid_credits_check" CHECK (paid_credits >= (0)::numeric), CONSTRAINT "recurring_transaction_rules_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "recurring_transaction_rules_status_check" CHECK (status = ANY (ARRAY['active'::text, 'terminated'::text])), CONSTRAINT "recurring_transaction_rules_threshold_credits_check" CHECK (threshold_credits >= (0)::numeric), CONSTRAINT "recurring_transaction_rules_trigger_check" CHECK (trigger = ANY (ARRAY['interval'::text, 'threshold'::text])));
-- Create index "recurring_transaction_rules_active_idx" to table: "recurring_transaction_rules"
CREATE INDEX "recurring_transaction_rules_active_idx" ON "recurring_transaction_rules" ("organization_id", "trigger") WHERE (status = 'active'::text);
-- Create index "recurring_transaction_rules_payment_method_idx" to table: "recurring_transaction_rules"
CREATE INDEX "recurring_transaction_rules_payment_method_idx" ON "recurring_transaction_rules" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "recurring_transaction_rules_wallet_idx" to table: "recurring_transaction_rules"
CREATE INDEX "recurring_transaction_rules_wallet_idx" ON "recurring_transaction_rules" ("organization_id", "wallet_id");
-- Create "billing_object_connections" table
CREATE TABLE "billing_object_connections" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NULL, "wallet_id" uuid NULL, "recurring_transaction_rule_id" uuid NULL, "category" text NOT NULL, "behavior" text NOT NULL, "payment_provider_customer_id" uuid NULL, "integration_customer_id" uuid NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "billing_object_connections_integration_customer_fkey" FOREIGN KEY ("organization_id", "integration_customer_id") REFERENCES "integration_customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_object_connections_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_object_connections_payment_provider_customer_fkey" FOREIGN KEY ("organization_id", "payment_provider_customer_id") REFERENCES "payment_provider_customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_object_connections_rule_fkey" FOREIGN KEY ("organization_id", "recurring_transaction_rule_id") REFERENCES "recurring_transaction_rules" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_object_connections_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_object_connections_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_object_connections_behavior_check" CHECK (behavior = ANY (ARRAY['specific'::text, 'skip'::text])), CONSTRAINT "billing_object_connections_category_check" CHECK (category = ANY (ARRAY['payment'::text, 'tax'::text, 'accounting'::text, 'crm'::text])), CONSTRAINT "billing_object_connections_connection_check" CHECK (((payment_provider_customer_id IS NOT NULL) = ((behavior = 'specific'::text) AND (category = 'payment'::text))) AND ((integration_customer_id IS NOT NULL) = ((behavior = 'specific'::text) AND (category <> 'payment'::text)))), CONSTRAINT "billing_object_connections_owner_check" CHECK (num_nonnulls(subscription_id, wallet_id, recurring_transaction_rule_id) = 1));
-- Create index "billing_object_connections_integration_customer_idx" to table: "billing_object_connections"
CREATE INDEX "billing_object_connections_integration_customer_idx" ON "billing_object_connections" ("organization_id", "integration_customer_id") WHERE (integration_customer_id IS NOT NULL);
-- Create index "billing_object_connections_payment_provider_customer_idx" to table: "billing_object_connections"
CREATE INDEX "billing_object_connections_payment_provider_customer_idx" ON "billing_object_connections" ("organization_id", "payment_provider_customer_id") WHERE (payment_provider_customer_id IS NOT NULL);
-- Create index "billing_object_connections_rule_key" to table: "billing_object_connections"
CREATE UNIQUE INDEX "billing_object_connections_rule_key" ON "billing_object_connections" ("organization_id", "recurring_transaction_rule_id", "category") WHERE (recurring_transaction_rule_id IS NOT NULL);
-- Create index "billing_object_connections_subscription_key" to table: "billing_object_connections"
CREATE UNIQUE INDEX "billing_object_connections_subscription_key" ON "billing_object_connections" ("organization_id", "subscription_id", "category") WHERE (subscription_id IS NOT NULL);
-- Create index "billing_object_connections_wallet_key" to table: "billing_object_connections"
CREATE UNIQUE INDEX "billing_object_connections_wallet_key" ON "billing_object_connections" ("organization_id", "wallet_id", "category") WHERE (wallet_id IS NOT NULL);
-- Create "pricing_units" table
CREATE TABLE "pricing_units" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "short_name" text NOT NULL, "description" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "pricing_units_code_key" UNIQUE ("organization_id", "code"), CONSTRAINT "pricing_units_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create "product_categories" table
CREATE TABLE "product_categories" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "invoice_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "product_categories_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "product_categories_code_idx" to table: "product_categories"
CREATE UNIQUE INDEX "product_categories_code_idx" ON "product_categories" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "products" table
CREATE TABLE "products" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "product_category_id" uuid NULL, "billable_metric_id" uuid NULL, "product_type" text NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "invoice_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "products_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "products_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "products_product_category_fkey" FOREIGN KEY ("organization_id", "product_category_id") REFERENCES "product_categories" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "products_billable_metric_check" CHECK ((product_type = 'metered'::text) = (billable_metric_id IS NOT NULL)), CONSTRAINT "products_product_type_check" CHECK (product_type = ANY (ARRAY['metered'::text, 'fixed'::text])));
-- Create index "products_billable_metric_idx" to table: "products"
CREATE INDEX "products_billable_metric_idx" ON "products" ("organization_id", "billable_metric_id");
-- Create index "products_code_idx" to table: "products"
CREATE UNIQUE INDEX "products_code_idx" ON "products" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create index "products_product_category_idx" to table: "products"
CREATE INDEX "products_product_category_idx" ON "products" ("organization_id", "product_category_id");
-- Create "product_filters" table
CREATE TABLE "product_filters" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "product_id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "invoice_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "product_filters_product_fkey" FOREIGN KEY ("organization_id", "product_id") REFERENCES "products" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "product_filters_code_idx" to table: "product_filters"
CREATE UNIQUE INDEX "product_filters_code_idx" ON "product_filters" ("organization_id", "product_id", "code") WHERE (deleted_at IS NULL);
-- Create "rate_cards" table
CREATE TABLE "rate_cards" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "product_id" uuid NOT NULL, "product_filter_id" uuid NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "currency" text NOT NULL, "billing_timing" text NOT NULL, "proration" boolean NOT NULL, "display_on_invoice" boolean NOT NULL, "regroup_paid_fees" text NULL, "pricing_unit_id" uuid NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "rate_cards_pricing_unit_fkey" FOREIGN KEY ("organization_id", "pricing_unit_id") REFERENCES "pricing_units" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "rate_cards_product_filter_fkey" FOREIGN KEY ("organization_id", "product_filter_id") REFERENCES "product_filters" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "rate_cards_product_fkey" FOREIGN KEY ("organization_id", "product_id") REFERENCES "products" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "rate_cards_billing_timing_check" CHECK (billing_timing = ANY (ARRAY['arrears'::text, 'advance'::text])), CONSTRAINT "rate_cards_regroup_paid_fees_check" CHECK (regroup_paid_fees = 'invoice'::text));
-- Create index "rate_cards_code_idx" to table: "rate_cards"
CREATE UNIQUE INDEX "rate_cards_code_idx" ON "rate_cards" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create index "rate_cards_product_filter_idx" to table: "rate_cards"
CREATE INDEX "rate_cards_product_filter_idx" ON "rate_cards" ("organization_id", "product_filter_id");
-- Create index "rate_cards_product_idx" to table: "rate_cards"
CREATE INDEX "rate_cards_product_idx" ON "rate_cards" ("organization_id", "product_id");
-- Create "subscription_rate_cards" table
CREATE TABLE "subscription_rate_cards" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "rate_card_id" uuid NOT NULL, "units" numeric NULL, "effective_date" date NOT NULL, "billing_anchor_date" date NOT NULL, "next_billing_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "subscription_rate_cards_rate_card_fkey" FOREIGN KEY ("organization_id", "rate_card_id") REFERENCES "rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "subscription_rate_cards_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "subscription_rate_cards_units_check" CHECK (units >= (0)::numeric));
-- Create index "subscription_rate_cards_next_billing_at_idx" to table: "subscription_rate_cards"
CREATE INDEX "subscription_rate_cards_next_billing_at_idx" ON "subscription_rate_cards" ("organization_id", "next_billing_at") WHERE (deleted_at IS NULL);
-- Create index "subscription_rate_cards_rate_card_idx" to table: "subscription_rate_cards"
CREATE INDEX "subscription_rate_cards_rate_card_idx" ON "subscription_rate_cards" ("organization_id", "rate_card_id");
-- Create index "subscription_rate_cards_rate_card_key_idx" to table: "subscription_rate_cards"
CREATE UNIQUE INDEX "subscription_rate_cards_rate_card_key_idx" ON "subscription_rate_cards" ("organization_id", "subscription_id", "rate_card_id") WHERE (deleted_at IS NULL);
-- Create "rate_card_rates" table
CREATE TABLE "rate_card_rates" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "rate_card_id" uuid NOT NULL, "code" text NOT NULL, "effective_from" timestamptz NOT NULL, "rate_model" text NOT NULL, "properties" json NOT NULL, "min_amount" bigint NOT NULL, "billing_interval_count" integer NOT NULL, "billing_interval_unit" text NOT NULL, "pricing_unit_conversion_rate" numeric NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "rate_card_rates_rate_card_fkey" FOREIGN KEY ("organization_id", "rate_card_id") REFERENCES "rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "rate_card_rates_billing_interval_count_check" CHECK (billing_interval_count >= 1), CONSTRAINT "rate_card_rates_billing_interval_unit_check" CHECK (billing_interval_unit = ANY (ARRAY['day'::text, 'week'::text, 'month'::text, 'year'::text])), CONSTRAINT "rate_card_rates_min_amount_check" CHECK (min_amount >= 0), CONSTRAINT "rate_card_rates_pricing_unit_conversion_rate_check" CHECK (pricing_unit_conversion_rate > (0)::numeric), CONSTRAINT "rate_card_rates_rate_model_check" CHECK (rate_model = ANY (ARRAY['standard'::text, 'graduated'::text, 'graduated_percentage'::text, 'package'::text, 'percentage'::text, 'volume'::text, 'dynamic'::text])));
-- Create index "rate_card_rates_code_idx" to table: "rate_card_rates"
CREATE UNIQUE INDEX "rate_card_rates_code_idx" ON "rate_card_rates" ("organization_id", "rate_card_id", "code") WHERE (deleted_at IS NULL);
-- Create index "rate_card_rates_effective_from_idx" to table: "rate_card_rates"
CREATE UNIQUE INDEX "rate_card_rates_effective_from_idx" ON "rate_card_rates" ("organization_id", "rate_card_id", "effective_from") WHERE (deleted_at IS NULL);
-- Create "subscription_rate_phases" table
CREATE TABLE "subscription_rate_phases" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_rate_card_id" uuid NOT NULL, "code" text NOT NULL, "position" integer NOT NULL, "name" text NULL, "billing_interval_cycle_count" integer NULL, "override_rate_model" text NULL, "override_properties" json NULL, "override_min_amount" bigint NULL, "override_billing_interval_count" integer NULL, "override_billing_interval_unit" text NULL, "override_pricing_unit_conversion_rate" numeric NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "subscription_rate_phases_card_fkey" FOREIGN KEY ("organization_id", "subscription_rate_card_id") REFERENCES "subscription_rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "subscription_rate_phases_billing_interval_cycle_count_check" CHECK (billing_interval_cycle_count > 0), CONSTRAINT "subscription_rate_phases_override_billing_interval_unit_check" CHECK (override_billing_interval_unit = ANY (ARRAY['day'::text, 'week'::text, 'month'::text, 'year'::text])), CONSTRAINT "subscription_rate_phases_override_check" CHECK ((override_rate_model IS NULL) = (override_properties IS NULL)), CONSTRAINT "subscription_rate_phases_override_rate_model_check" CHECK (override_rate_model = ANY (ARRAY['standard'::text, 'graduated'::text, 'graduated_percentage'::text, 'package'::text, 'percentage'::text, 'volume'::text, 'dynamic'::text])), CONSTRAINT "subscription_rate_phases_position_check" CHECK ("position" > 0));
-- Create index "subscription_rate_phases_code_idx" to table: "subscription_rate_phases"
CREATE UNIQUE INDEX "subscription_rate_phases_code_idx" ON "subscription_rate_phases" ("organization_id", "subscription_rate_card_id", "code") WHERE (deleted_at IS NULL);
-- Create index "subscription_rate_phases_position_idx" to table: "subscription_rate_phases"
CREATE UNIQUE INDEX "subscription_rate_phases_position_idx" ON "subscription_rate_phases" ("organization_id", "subscription_rate_card_id", "position") WHERE (deleted_at IS NULL);
-- Create "billing_segments" table
CREATE TABLE "billing_segments" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "subscription_rate_card_id" uuid NOT NULL, "invoice_id" uuid NULL, "rate_card_rate_id" uuid NULL, "rate_phase_id" uuid NULL, "pricing_unit_id" uuid NULL, "cycle_started_at" timestamptz NOT NULL, "started_at" timestamptz NOT NULL, "ended_at" timestamptz NOT NULL, "billing_at" timestamptz NOT NULL, "rate_model" text NOT NULL, "rate_properties" json NOT NULL, "currency" text NOT NULL, "proration_ratio" numeric NOT NULL, "status" text NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "billing_segments_card_fkey" FOREIGN KEY ("organization_id", "subscription_rate_card_id") REFERENCES "subscription_rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_segments_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_segments_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE SET NULL, CONSTRAINT "billing_segments_rate_card_rate_fkey" FOREIGN KEY ("organization_id", "rate_card_rate_id") REFERENCES "rate_card_rates" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_segments_rate_phase_fkey" FOREIGN KEY ("organization_id", "rate_phase_id") REFERENCES "subscription_rate_phases" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "billing_segments_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "billing_segments_currency_check" CHECK (currency <> ''::text), CONSTRAINT "billing_segments_period_check" CHECK ((started_at <= ended_at) AND (cycle_started_at <= started_at)), CONSTRAINT "billing_segments_proration_ratio_check" CHECK ((proration_ratio >= (0)::numeric) AND (proration_ratio <= (1)::numeric)), CONSTRAINT "billing_segments_rate_check" CHECK ((rate_card_rate_id IS NOT NULL) OR (rate_phase_id IS NOT NULL)), CONSTRAINT "billing_segments_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'processing'::text, 'done'::text, 'failed'::text])));
-- Create index "billing_segments_customer_status_idx" to table: "billing_segments"
CREATE INDEX "billing_segments_customer_status_idx" ON "billing_segments" ("organization_id", "customer_id", "status");
-- Create index "billing_segments_invoice_idx" to table: "billing_segments"
CREATE INDEX "billing_segments_invoice_idx" ON "billing_segments" ("organization_id", "invoice_id") WHERE (invoice_id IS NOT NULL);
-- Create index "billing_segments_started_at_key_idx" to table: "billing_segments"
CREATE UNIQUE INDEX "billing_segments_started_at_key_idx" ON "billing_segments" ("organization_id", "subscription_rate_card_id", "started_at");
-- Create index "billing_segments_subscription_idx" to table: "billing_segments"
CREATE INDEX "billing_segments_subscription_idx" ON "billing_segments" ("organization_id", "subscription_id");
-- Create "cached_aggregations" table
CREATE TABLE "cached_aggregations" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "external_subscription_id" text NOT NULL, "charge_id" uuid NULL, "charge_filter_id" uuid NULL, "subscription_id" uuid NULL, "product_id" uuid NULL, "product_filter_id" uuid NULL, "timestamp" timestamptz NOT NULL, "event_transaction_id" text NULL, "grouped_by" jsonb NOT NULL, "current_aggregation" numeric NULL, "max_aggregation" numeric NULL, "max_aggregation_with_proration" numeric NULL, "presentation_breakdowns" jsonb NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "cached_aggregations_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "cached_aggregations_external_subscription_id_check" CHECK (external_subscription_id <> ''::text), CONSTRAINT "cached_aggregations_grouped_by_check" CHECK (jsonb_typeof(grouped_by) = 'object'::text), CONSTRAINT "cached_aggregations_identity_check" CHECK (((charge_id IS NOT NULL) AND (subscription_id IS NULL) AND (product_id IS NULL) AND (product_filter_id IS NULL)) OR ((charge_id IS NULL) AND (charge_filter_id IS NULL) AND (subscription_id IS NOT NULL) AND (product_id IS NOT NULL))), CONSTRAINT "cached_aggregations_presentation_breakdowns_check" CHECK (jsonb_typeof(presentation_breakdowns) = 'array'::text));
-- Create index "cached_aggregations_contract_lookup_idx" to table: "cached_aggregations"
CREATE INDEX "cached_aggregations_contract_lookup_idx" ON "cached_aggregations" ("organization_id", "external_subscription_id", "subscription_id", "product_id", "product_filter_id", "timestamp" DESC, "created_at" DESC) WHERE (subscription_id IS NOT NULL);
-- Create index "cached_aggregations_lookup_idx" to table: "cached_aggregations"
CREATE INDEX "cached_aggregations_lookup_idx" ON "cached_aggregations" ("organization_id", "external_subscription_id", "charge_id", "timestamp" DESC, "created_at" DESC);
-- Create "charges" table
CREATE TABLE "charges" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_id" uuid NOT NULL, "parent_id" uuid NULL, "code" text NOT NULL, "billable_metric_id" uuid NOT NULL, "charge_model" text NOT NULL, "properties" json NOT NULL, "pay_in_advance" boolean NOT NULL DEFAULT false, "invoiceable" boolean NOT NULL DEFAULT true, "regroup_paid_fees" text NULL, "prorated" boolean NOT NULL DEFAULT false, "accepts_target_wallet" boolean NOT NULL DEFAULT false, "min_amount" bigint NOT NULL DEFAULT 0, "invoice_display_name" text NULL, "applied_pricing_unit_id" uuid NULL, "conversion_rate" numeric NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "charges_applied_pricing_unit_fkey" FOREIGN KEY ("organization_id", "applied_pricing_unit_id") REFERENCES "pricing_units" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "charges_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "charges_parent_fkey" FOREIGN KEY ("organization_id", "parent_id") REFERENCES "charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "charges_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "charges_applied_pricing_unit_check" CHECK ((applied_pricing_unit_id IS NULL) = (conversion_rate IS NULL)), CONSTRAINT "charges_charge_model_check" CHECK (charge_model = ANY (ARRAY['standard'::text, 'graduated'::text, 'graduated_percentage'::text, 'package'::text, 'percentage'::text, 'volume'::text, 'dynamic'::text])), CONSTRAINT "charges_conversion_rate_check" CHECK (conversion_rate > (0)::numeric), CONSTRAINT "charges_min_amount_check" CHECK (min_amount >= 0), CONSTRAINT "charges_parent_id_check" CHECK (parent_id <> id), CONSTRAINT "charges_regroup_paid_fees_check" CHECK (regroup_paid_fees = 'invoice'::text));
-- Create index "charges_applied_pricing_unit_idx" to table: "charges"
CREATE INDEX "charges_applied_pricing_unit_idx" ON "charges" ("organization_id", "applied_pricing_unit_id") WHERE (applied_pricing_unit_id IS NOT NULL);
-- Create index "charges_billable_metric_idx" to table: "charges"
CREATE INDEX "charges_billable_metric_idx" ON "charges" ("organization_id", "billable_metric_id") WHERE (deleted_at IS NULL);
-- Create index "charges_code_key" to table: "charges"
CREATE UNIQUE INDEX "charges_code_key" ON "charges" ("organization_id", "plan_id", "code") WHERE ((parent_id IS NULL) AND (deleted_at IS NULL));
-- Create index "charges_parent_idx" to table: "charges"
CREATE INDEX "charges_parent_idx" ON "charges" ("organization_id", "parent_id") WHERE ((parent_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "charges_plan_idx" to table: "charges"
CREATE INDEX "charges_plan_idx" ON "charges" ("organization_id", "plan_id") WHERE (deleted_at IS NULL);
-- Create "charge_filters" table
CREATE TABLE "charge_filters" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "charge_id" uuid NOT NULL, "filter_values" jsonb NOT NULL, "properties" json NOT NULL, "invoice_display_name" text NULL, "code" text NOT NULL DEFAULT '', "position" integer NOT NULL, "created_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "charge_filters_charge_fkey" FOREIGN KEY ("organization_id", "charge_id") REFERENCES "charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "charge_filters_charge_idx" to table: "charge_filters"
CREATE INDEX "charge_filters_charge_idx" ON "charge_filters" ("organization_id", "charge_id", "position") WHERE (deleted_at IS NULL);
-- Create index "charge_filters_code_key" to table: "charge_filters"
CREATE UNIQUE INDEX "charge_filters_code_key" ON "charge_filters" ("organization_id", "charge_id", "code") WHERE ((code <> ''::text) AND (deleted_at IS NULL));
-- Create "charge_taxes" table
CREATE TABLE "charge_taxes" ("organization_id" uuid NOT NULL, "charge_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "charge_id", "tax_id"), CONSTRAINT "charge_taxes_charge_fkey" FOREIGN KEY ("organization_id", "charge_id") REFERENCES "charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "charge_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "charge_taxes_tax_idx" to table: "charge_taxes"
CREATE INDEX "charge_taxes_tax_idx" ON "charge_taxes" ("organization_id", "tax_id");
-- Create "commitments" table
CREATE TABLE "commitments" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_id" uuid NOT NULL, "commitment_type" text NOT NULL, "amount" bigint NOT NULL, "invoice_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "commitments_plan_type_key" UNIQUE ("organization_id", "plan_id", "commitment_type"), CONSTRAINT "commitments_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "commitments_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "commitments_amount_check" CHECK (amount > 0), CONSTRAINT "commitments_commitment_type_check" CHECK (commitment_type = 'minimum_commitment'::text));
-- Create "commitment_taxes" table
CREATE TABLE "commitment_taxes" ("organization_id" uuid NOT NULL, "commitment_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "commitment_id", "tax_id"), CONSTRAINT "commitment_taxes_commitment_fkey" FOREIGN KEY ("organization_id", "commitment_id") REFERENCES "commitments" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "commitment_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "commitment_taxes_tax_idx" to table: "commitment_taxes"
CREATE INDEX "commitment_taxes_tax_idx" ON "commitment_taxes" ("organization_id", "tax_id");
-- Create "counters" table
CREATE TABLE "counters" ("organization_id" uuid NOT NULL, "name" text NOT NULL, "scope" uuid NOT NULL, "value" bigint NOT NULL, PRIMARY KEY ("organization_id", "name", "scope"), CONSTRAINT "counters_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "counters_name_check" CHECK (name <> ''::text), CONSTRAINT "counters_value_check" CHECK (value > 0));
-- Create "coupon_billable_metrics" table
CREATE TABLE "coupon_billable_metrics" ("organization_id" uuid NOT NULL, "coupon_id" uuid NOT NULL, "billable_metric_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "coupon_id", "billable_metric_id"), CONSTRAINT "coupon_billable_metrics_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "coupon_billable_metrics_coupon_fkey" FOREIGN KEY ("organization_id", "coupon_id") REFERENCES "coupons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "coupon_billable_metrics_billable_metric_idx" to table: "coupon_billable_metrics"
CREATE INDEX "coupon_billable_metrics_billable_metric_idx" ON "coupon_billable_metrics" ("organization_id", "billable_metric_id");
-- Create "coupon_plans" table
CREATE TABLE "coupon_plans" ("organization_id" uuid NOT NULL, "coupon_id" uuid NOT NULL, "plan_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "coupon_id", "plan_id"), CONSTRAINT "coupon_plans_coupon_fkey" FOREIGN KEY ("organization_id", "coupon_id") REFERENCES "coupons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "coupon_plans_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "coupon_plans_plan_idx" to table: "coupon_plans"
CREATE INDEX "coupon_plans_plan_idx" ON "coupon_plans" ("organization_id", "plan_id");
-- Create "credit_notes" table
CREATE TABLE "credit_notes" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "number" text NOT NULL, "sequential_id" bigint NOT NULL, "status" text NOT NULL, "credit_status" text NULL, "refund_status" text NULL, "reason" text NOT NULL, "description" text NULL, "credit_amount" bigint NOT NULL, "refund_amount" bigint NOT NULL, "offset_amount" bigint NOT NULL, "balance_amount" bigint NOT NULL, "sub_total_excluding_taxes_amount" bigint NOT NULL, "coupons_adjustment_amount" bigint NOT NULL, "precise_coupons_adjustment_amount" numeric NOT NULL, "taxes_amount" bigint NOT NULL, "precise_taxes_amount" numeric NOT NULL, "taxes_rate" numeric NOT NULL, "total_amount" bigint NOT NULL, "currency" text NOT NULL, "issuing_date" date NULL, "metadata" jsonb NULL, "file" text NULL, "xml_file" text NULL, "refunded_at" timestamptz NULL, "voided_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "credit_notes_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "credit_notes_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "credit_notes_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "credit_notes_credit_status_check" CHECK (credit_status = ANY (ARRAY['available'::text, 'consumed'::text, 'voided'::text])), CONSTRAINT "credit_notes_currency_check" CHECK (currency <> ''::text), CONSTRAINT "credit_notes_reason_check" CHECK (reason = ANY (ARRAY['duplicated_charge'::text, 'product_unsatisfactory'::text, 'order_change'::text, 'order_cancellation'::text, 'fraudulent_charge'::text, 'other'::text])), CONSTRAINT "credit_notes_refund_status_check" CHECK (refund_status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text])), CONSTRAINT "credit_notes_status_check" CHECK (status = ANY (ARRAY['draft'::text, 'finalized'::text, 'deleted'::text])));
-- Create index "credit_notes_available_idx" to table: "credit_notes"
CREATE INDEX "credit_notes_available_idx" ON "credit_notes" ("organization_id", "customer_id", "currency", "created_at") WHERE ((status = 'finalized'::text) AND (credit_status = 'available'::text) AND (balance_amount > 0));
-- Create index "credit_notes_customer_idx" to table: "credit_notes"
CREATE INDEX "credit_notes_customer_idx" ON "credit_notes" ("organization_id", "customer_id");
-- Create index "credit_notes_invoice_idx" to table: "credit_notes"
CREATE INDEX "credit_notes_invoice_idx" ON "credit_notes" ("organization_id", "invoice_id", "sequential_id");
-- Create index "credit_notes_number_key" to table: "credit_notes"
CREATE UNIQUE INDEX "credit_notes_number_key" ON "credit_notes" ("organization_id", "number") WHERE (number <> ''::text);
-- Create "credit_note_applied_taxes" table
CREATE TABLE "credit_note_applied_taxes" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "credit_note_id" uuid NOT NULL, "position" integer NOT NULL, "tax_id" uuid NULL, "tax_code" text NOT NULL, "tax_name" text NOT NULL, "tax_description" text NULL, "tax_rate" numeric NOT NULL, "base_amount" bigint NOT NULL, "amount" bigint NOT NULL, "precise_amount" numeric NOT NULL, PRIMARY KEY ("organization_id", "credit_note_id", "position"), CONSTRAINT "credit_note_applied_taxes_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "credit_note_applied_taxes_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create "credit_note_error_details" table
CREATE TABLE "credit_note_error_details" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "credit_note_id" uuid NOT NULL, "error_code" text NOT NULL, "details" jsonb NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "credit_note_error_details_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "credit_note_error_details_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "credit_note_error_details_error_code_check" CHECK (error_code = 'tax_error'::text));
-- Create index "credit_note_error_details_credit_note_idx" to table: "credit_note_error_details"
CREATE INDEX "credit_note_error_details_credit_note_idx" ON "credit_note_error_details" ("organization_id", "credit_note_id");
-- Create "wallet_transactions" table
CREATE TABLE "wallet_transactions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "wallet_id" uuid NOT NULL, "transaction_type" text NOT NULL, "transaction_status" text NOT NULL, "status" text NOT NULL, "source" text NOT NULL, "currency" text NOT NULL, "amount" bigint NOT NULL, "credit_amount" numeric NOT NULL, "remaining_amount" bigint NULL, "priority" integer NOT NULL, "name" text NULL, "invoice_id" uuid NULL, "credit_note_id" uuid NULL, "recurring_transaction_rule_id" uuid NULL, "metadata" jsonb NOT NULL DEFAULT '[]', "payment_method_type" text NULL, "payment_method_id" uuid NULL, "invoice_requires_successful_payment" boolean NOT NULL DEFAULT false, "purchase_order_number" text NULL, "voided_invoice_id" uuid NULL, "billing_entity_id" uuid NULL, "skip_invoice_custom_sections" boolean NOT NULL DEFAULT false, "invoice_custom_section_ids" uuid[] NOT NULL DEFAULT '{}', "billable_metric_amounts" jsonb NULL, "settled_at" timestamptz NULL, "failed_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "wallet_transactions_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_voided_invoice_fkey" FOREIGN KEY ("organization_id", "voided_invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transactions_amount_check" CHECK (amount >= 0), CONSTRAINT "wallet_transactions_credit_amount_check" CHECK (credit_amount >= (0)::numeric), CONSTRAINT "wallet_transactions_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "wallet_transactions_priority_check" CHECK ((priority >= 1) AND (priority <= 50)), CONSTRAINT "wallet_transactions_remaining_amount_check" CHECK ((remaining_amount IS NULL) OR ((transaction_type = 'inbound'::text) AND (remaining_amount >= 0))), CONSTRAINT "wallet_transactions_source_check" CHECK (source = ANY (ARRAY['manual'::text, 'interval'::text, 'threshold'::text, 'x402'::text])), CONSTRAINT "wallet_transactions_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'settled'::text, 'failed'::text])), CONSTRAINT "wallet_transactions_transaction_status_check" CHECK (((transaction_type = 'inbound'::text) AND (transaction_status = ANY (ARRAY['purchased'::text, 'granted'::text]))) OR ((transaction_type = 'outbound'::text) AND (transaction_status = ANY (ARRAY['invoiced'::text, 'voided'::text])))), CONSTRAINT "wallet_transactions_transaction_type_check" CHECK (transaction_type = ANY (ARRAY['inbound'::text, 'outbound'::text])));
-- Create index "wallet_transactions_available_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_available_idx" ON "wallet_transactions" ("organization_id", "wallet_id", "priority") WHERE ((transaction_type = 'inbound'::text) AND (status = 'settled'::text) AND (remaining_amount > 0));
-- Create index "wallet_transactions_billing_entity_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_billing_entity_idx" ON "wallet_transactions" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "wallet_transactions_credit_note_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_credit_note_idx" ON "wallet_transactions" ("organization_id", "credit_note_id") WHERE (credit_note_id IS NOT NULL);
-- Create index "wallet_transactions_invoice_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_invoice_idx" ON "wallet_transactions" ("organization_id", "invoice_id") WHERE (invoice_id IS NOT NULL);
-- Create index "wallet_transactions_payment_method_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_payment_method_idx" ON "wallet_transactions" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "wallet_transactions_pending_rule_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_pending_rule_idx" ON "wallet_transactions" ("organization_id", "recurring_transaction_rule_id") WHERE ((status = 'pending'::text) AND (recurring_transaction_rule_id IS NOT NULL));
-- Create index "wallet_transactions_voided_invoice_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_voided_invoice_idx" ON "wallet_transactions" ("organization_id", "voided_invoice_id") WHERE (voided_invoice_id IS NOT NULL);
-- Create index "wallet_transactions_wallet_idx" to table: "wallet_transactions"
CREATE INDEX "wallet_transactions_wallet_idx" ON "wallet_transactions" ("organization_id", "wallet_id");
-- Create "fees" table
CREATE TABLE "fees" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NULL, "subscription_id" uuid NULL, "fee_type" text NOT NULL, "charge_id" uuid NULL, "charge_filter_id" uuid NULL, "fixed_charge_id" uuid NULL, "add_on_id" uuid NULL, "commitment_id" uuid NULL, "wallet_transaction_id" uuid NULL, "subscription_rate_card_id" uuid NULL, "product_id" uuid NULL, "product_filter_id" uuid NULL, "rate_card_rate_id" uuid NULL, "rate_phase_id" uuid NULL, "grouped_by" jsonb NOT NULL, "invoice_display_name" text NULL, "description" text NULL, "amount" bigint NOT NULL, "precise_amount" numeric NOT NULL, "unit_amount" bigint NOT NULL, "precise_unit_amount" numeric NOT NULL, "units" numeric NOT NULL, "total_aggregated_units" numeric NOT NULL, "events_count" bigint NOT NULL, "amount_details" jsonb NULL, "taxes_amount" bigint NOT NULL, "taxes_precise_amount" numeric NOT NULL, "taxes_rate" numeric NOT NULL, "taxes_base_rate" numeric NOT NULL, "precise_coupons_amount" numeric NOT NULL, "precise_credit_notes_amount" numeric NOT NULL, "currency" text NOT NULL, "pay_in_advance" boolean NOT NULL, "invoiceable" boolean NOT NULL, "payment_status" text NULL, "from_datetime" timestamptz NOT NULL, "to_datetime" timestamptz NOT NULL, "charges_from_datetime" timestamptz NOT NULL, "charges_to_datetime" timestamptz NOT NULL, "billing_timestamp" timestamptz NOT NULL, "charges_duration_days" integer NOT NULL, "fixed_charges_from_datetime" timestamptz NOT NULL, "fixed_charges_to_datetime" timestamptz NOT NULL, "fixed_charges_duration_days" integer NOT NULL, "product_filter_values" jsonb NULL, "true_up_parent_fee_id" uuid NULL, "original_fee_id" uuid NULL, "pricing_unit_usage" jsonb NULL, "applied_taxes" jsonb NOT NULL, "presentation_breakdowns" jsonb NOT NULL, "pay_in_advance_event_id" uuid NULL, "pay_in_advance_event_transaction_id" text NULL, "succeeded_at" timestamptz NULL, "failed_at" timestamptz NULL, "refunded_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "fees_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fees_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fees_original_fee_fkey" FOREIGN KEY ("organization_id", "original_fee_id") REFERENCES "fees" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE SET NULL, CONSTRAINT "fees_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fees_true_up_parent_fee_fkey" FOREIGN KEY ("organization_id", "true_up_parent_fee_id") REFERENCES "fees" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fees_wallet_transaction_fkey" FOREIGN KEY ("organization_id", "wallet_transaction_id") REFERENCES "wallet_transactions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fees_applied_taxes_check" CHECK (jsonb_typeof(applied_taxes) = 'array'::text), CONSTRAINT "fees_currency_check" CHECK (currency <> ''::text), CONSTRAINT "fees_fee_type_check" CHECK (fee_type = ANY (ARRAY['subscription'::text, 'charge'::text, 'fixed_charge'::text, 'add_on'::text, 'credit'::text, 'commitment'::text, 'product'::text])), CONSTRAINT "fees_grouped_by_check" CHECK (jsonb_typeof(grouped_by) = 'object'::text), CONSTRAINT "fees_payment_status_check" CHECK (payment_status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text, 'refunded'::text])), CONSTRAINT "fees_presentation_breakdowns_check" CHECK (jsonb_typeof(presentation_breakdowns) = 'array'::text), CONSTRAINT "fees_product_filter_values_check" CHECK ((product_filter_values IS NULL) OR (jsonb_typeof(product_filter_values) = 'object'::text)));
-- Create index "fees_charge_idx" to table: "fees"
CREATE INDEX "fees_charge_idx" ON "fees" ("organization_id", "charge_id") WHERE (charge_id IS NOT NULL);
-- Create index "fees_event_transaction_idx" to table: "fees"
CREATE INDEX "fees_event_transaction_idx" ON "fees" ("organization_id", "subscription_id", "pay_in_advance_event_transaction_id") WHERE (pay_in_advance_event_transaction_id IS NOT NULL);
-- Create index "fees_in_advance_charge_event_key" to table: "fees"
CREATE UNIQUE INDEX "fees_in_advance_charge_event_key" ON "fees" ("organization_id", "subscription_id", "pay_in_advance_event_transaction_id", "charge_id") WHERE (pay_in_advance AND (pay_in_advance_event_transaction_id IS NOT NULL) AND (charge_filter_id IS NULL) AND (original_fee_id IS NULL) AND (deleted_at IS NULL));
-- Create index "fees_in_advance_charge_filter_event_key" to table: "fees"
CREATE UNIQUE INDEX "fees_in_advance_charge_filter_event_key" ON "fees" ("organization_id", "subscription_id", "pay_in_advance_event_transaction_id", "charge_id", "charge_filter_id") WHERE (pay_in_advance AND (pay_in_advance_event_transaction_id IS NOT NULL) AND (charge_filter_id IS NOT NULL) AND (original_fee_id IS NULL) AND (deleted_at IS NULL));
-- Create index "fees_in_advance_rate_card_event_key" to table: "fees"
CREATE UNIQUE INDEX "fees_in_advance_rate_card_event_key" ON "fees" ("organization_id", "subscription_id", "pay_in_advance_event_transaction_id", "subscription_rate_card_id") WHERE (pay_in_advance AND (pay_in_advance_event_transaction_id IS NOT NULL) AND (charge_id IS NULL) AND (subscription_rate_card_id IS NOT NULL) AND (original_fee_id IS NULL) AND (deleted_at IS NULL));
-- Create index "fees_invoice_idx" to table: "fees"
CREATE INDEX "fees_invoice_idx" ON "fees" ("organization_id", "invoice_id") WHERE (invoice_id IS NOT NULL);
-- Create index "fees_original_fee_idx" to table: "fees"
CREATE INDEX "fees_original_fee_idx" ON "fees" ("organization_id", "original_fee_id") WHERE (original_fee_id IS NOT NULL);
-- Create index "fees_subscription_idx" to table: "fees"
CREATE INDEX "fees_subscription_idx" ON "fees" ("organization_id", "subscription_id", "from_datetime") WHERE (subscription_id IS NOT NULL);
-- Create index "fees_subscription_rate_card_idx" to table: "fees"
CREATE INDEX "fees_subscription_rate_card_idx" ON "fees" ("organization_id", "subscription_rate_card_id") WHERE (subscription_rate_card_id IS NOT NULL);
-- Create index "fees_true_up_parent_fee_idx" to table: "fees"
CREATE INDEX "fees_true_up_parent_fee_idx" ON "fees" ("organization_id", "true_up_parent_fee_id") WHERE (true_up_parent_fee_id IS NOT NULL);
-- Create index "fees_unbilled_in_advance_idx" to table: "fees"
CREATE INDEX "fees_unbilled_in_advance_idx" ON "fees" ("organization_id", "created_at") WHERE ((invoice_id IS NULL) AND pay_in_advance AND invoiceable AND (payment_status = 'succeeded'::text) AND (deleted_at IS NULL));
-- Create index "fees_wallet_transaction_idx" to table: "fees"
CREATE INDEX "fees_wallet_transaction_idx" ON "fees" ("organization_id", "wallet_transaction_id") WHERE (wallet_transaction_id IS NOT NULL);
-- Create "credit_note_items" table
CREATE TABLE "credit_note_items" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "credit_note_id" uuid NOT NULL, "position" integer NOT NULL, "fee_id" uuid NULL, "amount" bigint NOT NULL, "precise_amount" numeric NOT NULL, PRIMARY KEY ("organization_id", "credit_note_id", "position"), CONSTRAINT "credit_note_items_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "credit_note_items_fee_fkey" FOREIGN KEY ("organization_id", "fee_id") REFERENCES "fees" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "credit_note_items_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "credit_note_items_fee_idx" to table: "credit_note_items"
CREATE INDEX "credit_note_items_fee_idx" ON "credit_note_items" ("organization_id", "fee_id");
-- Create "customer_error_details" table
CREATE TABLE "customer_error_details" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "error_code" text NOT NULL, "details" jsonb NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "customer_error_details_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "customer_error_details_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "customer_error_details_error_code_check" CHECK (error_code = 'tax_error'::text));
-- Create index "customer_error_details_customer_idx" to table: "customer_error_details"
CREATE INDEX "customer_error_details_customer_idx" ON "customer_error_details" ("organization_id", "customer_id", "error_code");
-- Create "customer_invoice_custom_sections" table
CREATE TABLE "customer_invoice_custom_sections" ("organization_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "system" boolean NOT NULL, "invoice_custom_section_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "customer_id", "system", "invoice_custom_section_id"), CONSTRAINT "customer_invoice_custom_sections_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "customer_invoice_custom_sections_section_fkey" FOREIGN KEY ("organization_id", "invoice_custom_section_id") REFERENCES "invoice_custom_sections" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "customer_invoice_custom_sections_section_idx" to table: "customer_invoice_custom_sections"
CREATE INDEX "customer_invoice_custom_sections_section_idx" ON "customer_invoice_custom_sections" ("organization_id", "invoice_custom_section_id");
-- Create "customer_taxes" table
CREATE TABLE "customer_taxes" ("organization_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "customer_id", "tax_id"), CONSTRAINT "customer_taxes_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "customer_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "customer_taxes_tax_idx" to table: "customer_taxes"
CREATE INDEX "customer_taxes_tax_idx" ON "customer_taxes" ("organization_id", "tax_id");
-- Create "daily_usages" table
CREATE TABLE "daily_usages" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "external_subscription_id" text NOT NULL, "usage" jsonb NOT NULL, "usage_diff" jsonb NOT NULL, "from_datetime" timestamptz NOT NULL, "to_datetime" timestamptz NOT NULL, "refreshed_at" timestamptz NOT NULL, "usage_date" date NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "daily_usages_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "daily_usages_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "daily_usages_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "daily_usages_customer_idx" to table: "daily_usages"
CREATE INDEX "daily_usages_customer_idx" ON "daily_usages" ("organization_id", "customer_id");
-- Create index "daily_usages_external_subscription_id_idx" to table: "daily_usages"
CREATE INDEX "daily_usages_external_subscription_id_idx" ON "daily_usages" ("organization_id", "external_subscription_id");
-- Create index "daily_usages_subscription_usage_date_idx" to table: "daily_usages"
CREATE INDEX "daily_usages_subscription_usage_date_idx" ON "daily_usages" ("organization_id", "subscription_id", "usage_date");
-- Create index "daily_usages_usage_date_idx" to table: "daily_usages"
CREATE INDEX "daily_usages_usage_date_idx" ON "daily_usages" ("organization_id", "usage_date");
-- Create "users" table
CREATE TABLE "users" ("id" uuid NOT NULL, "email" text NOT NULL, "password_hash" bytea NULL, "name" text NULL, "last_sign_in_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "users_email_check" CHECK (email <> ''::text));
-- Create index "users_email_key" to table: "users"
CREATE UNIQUE INDEX "users_email_key" ON "users" ((lower(email)));
-- Create "memberships" table
CREATE TABLE "memberships" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "user_id" uuid NOT NULL, "status" text NOT NULL, "revoked_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "memberships_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "memberships_user_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "memberships_status_check" CHECK (status = ANY (ARRAY['active'::text, 'revoked'::text])));
-- Create index "memberships_user_active_key" to table: "memberships"
CREATE UNIQUE INDEX "memberships_user_active_key" ON "memberships" ("organization_id", "user_id") WHERE (status = 'active'::text);
-- Create index "memberships_user_idx" to table: "memberships"
CREATE INDEX "memberships_user_idx" ON "memberships" ("user_id") WHERE (status = 'active'::text);
-- Create "data_exports" table
CREATE TABLE "data_exports" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "membership_id" uuid NOT NULL, "format" text NOT NULL, "resource_type" text NOT NULL, "resource_query" json NULL, "status" text NOT NULL, "file" text NULL, "started_at" timestamptz NULL, "completed_at" timestamptz NULL, "expires_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "data_exports_membership_fkey" FOREIGN KEY ("organization_id", "membership_id") REFERENCES "memberships" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_exports_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_exports_format_check" CHECK (format = 'csv'::text), CONSTRAINT "data_exports_resource_type_check" CHECK (resource_type = ANY (ARRAY['invoices'::text, 'invoice_fees'::text, 'credit_notes'::text, 'credit_note_items'::text])), CONSTRAINT "data_exports_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'processing'::text, 'completed'::text, 'failed'::text])));
-- Create index "data_exports_expires_at_idx" to table: "data_exports"
CREATE INDEX "data_exports_expires_at_idx" ON "data_exports" ("expires_at") WHERE ((status = 'completed'::text) AND (file IS NOT NULL));
-- Create index "data_exports_membership_idx" to table: "data_exports"
CREATE INDEX "data_exports_membership_idx" ON "data_exports" ("organization_id", "membership_id");
-- Create "data_export_parts" table
CREATE TABLE "data_export_parts" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "data_export_id" uuid NOT NULL, "index" integer NOT NULL, "object_ids" uuid[] NOT NULL, "completed" boolean NOT NULL DEFAULT false, "csv_lines" text NOT NULL DEFAULT '', "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "data_export_parts_index_key" UNIQUE ("organization_id", "data_export_id", "index"), CONSTRAINT "data_export_parts_data_export_fkey" FOREIGN KEY ("organization_id", "data_export_id") REFERENCES "data_exports" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "data_export_parts_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_export_parts_index_check" CHECK (index >= 0));
-- Create "domain_events" table
CREATE TABLE "domain_events" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "event_type" text NOT NULL, "object_type" text NOT NULL, "object_id" uuid NOT NULL, "payload" json NOT NULL, "occurred_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "domain_events_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "domain_events_event_type_check" CHECK (event_type = ANY (ARRAY['alert.resolved'::text, 'alert.triggered'::text, 'billable_metric.created'::text, 'billable_metric.updated'::text, 'billable_metric.deleted'::text, 'coupon.created'::text, 'coupon.updated'::text, 'coupon.deleted'::text, 'coupon.terminated'::text, 'add_on.created'::text, 'add_on.updated'::text, 'add_on.deleted'::text, 'plan.created'::text, 'plan.updated'::text, 'plan.deleted'::text, 'feature.created'::text, 'feature.updated'::text, 'feature.deleted'::text, 'customer.created'::text, 'customer.updated'::text, 'customer.vies_check'::text, 'customer.accounting_provider_created'::text, 'customer.accounting_provider_error'::text, 'customer.crm_provider_created'::text, 'customer.crm_provider_error'::text, 'customer.payment_provider_created'::text, 'customer.payment_provider_error'::text, 'customer.checkout_url_generated'::text, 'customer.tax_provider_error'::text, 'subscription.started'::text, 'subscription.incomplete'::text, 'subscription.updated'::text, 'subscription.trial_ended'::text, 'subscription.termination_alert'::text, 'subscription.terminated'::text, 'subscription.canceled'::text, 'subscription.usage_threshold_reached'::text, 'events.errors'::text, 'fee.created'::text, 'fee.tax_provider_error'::text, 'invoice.created'::text, 'invoice.drafted'::text, 'invoice.one_off_created'::text, 'invoice.paid_credit_added'::text, 'invoice.generated'::text, 'invoice.ready_to_finalize'::text, 'invoice.voided'::text, 'invoice.deleted'::text, 'invoice.payment_status_updated'::text, 'invoice.payment_overdue'::text, 'invoice.payment_failure'::text, 'invoice.payment_dispute_lost'::text, 'invoice.resynced'::text, 'credit_note.created'::text, 'credit_note.generated'::text, 'credit_note.refund_failure'::text, 'payment.succeeded'::text, 'payment.requires_action'::text, 'payment_provider.error'::text, 'payment_receipt.created'::text, 'payment_receipt.generated'::text, 'payment_request.created'::text, 'payment_request.payment_status_updated'::text, 'payment_request.payment_failure'::text, 'wallet.created'::text, 'wallet.updated'::text, 'wallet.terminated'::text, 'wallet.depleted_ongoing_balance'::text, 'wallet_transaction.created'::text, 'wallet_transaction.updated'::text, 'wallet_transaction.payment_failure'::text, 'dunning_campaign.finished'::text, 'integration.provider_error'::text, 'quote.created'::text, 'quote.approved'::text, 'quote.voided'::text, 'order_form.created'::text, 'order_form.signed'::text, 'order_form.expired'::text, 'order_form.voided'::text, 'order.created'::text, 'order.executed'::text, 'product_category.created'::text, 'product_category.updated'::text, 'product_category.deleted'::text, 'product.created'::text, 'product.updated'::text, 'product.deleted'::text, 'product_filter.created'::text, 'product_filter.updated'::text, 'product_filter.deleted'::text, 'rate_card.created'::text, 'rate_card.updated'::text, 'rate_card.deleted'::text, 'rate_card_rate.created'::text, 'rate_card_rate.updated'::text, 'rate_card_rate.deleted'::text, 'plan_rate_card.created'::text, 'plan_rate_card.updated'::text, 'plan_rate_card.deleted'::text, 'contract_rate_card.created'::text, 'contract_rate_card.updated'::text, 'contract_rate_card.deleted'::text, 'contract.created'::text, 'contract.updated'::text, 'contract.started'::text, 'contract.terminated'::text, 'contract.canceled'::text])));
-- Create index "domain_events_object_idx" to table: "domain_events"
CREATE INDEX "domain_events_object_idx" ON "domain_events" ("organization_id", "object_type", "object_id", "id");
-- Create "dunning_campaign_thresholds" table
CREATE TABLE "dunning_campaign_thresholds" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "dunning_campaign_id" uuid NOT NULL, "currency" text NOT NULL, "amount" bigint NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "dunning_campaign_thresholds_currency_key" UNIQUE ("organization_id", "dunning_campaign_id", "currency"), CONSTRAINT "dunning_campaign_thresholds_campaign_fkey" FOREIGN KEY ("organization_id", "dunning_campaign_id") REFERENCES "dunning_campaigns" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "dunning_campaign_thresholds_amount_check" CHECK (amount >= 0));
-- Create "features" table
CREATE TABLE "features" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NULL, "description" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "features_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "features_code_key" to table: "features"
CREATE UNIQUE INDEX "features_code_key" ON "features" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "entitlement_removals" table
CREATE TABLE "entitlement_removals" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "feature_id" uuid NOT NULL, "privilege_code" text NOT NULL DEFAULT '', "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "entitlement_removals_subscription_feature_privilege_key" UNIQUE ("organization_id", "subscription_id", "feature_id", "privilege_code"), CONSTRAINT "entitlement_removals_feature_fkey" FOREIGN KEY ("organization_id", "feature_id") REFERENCES "features" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlement_removals_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlement_removals_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "entitlement_removals_feature_idx" to table: "entitlement_removals"
CREATE INDEX "entitlement_removals_feature_idx" ON "entitlement_removals" ("organization_id", "feature_id");
-- Create "entitlements" table
CREATE TABLE "entitlements" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "feature_id" uuid NOT NULL, "plan_id" uuid NULL, "subscription_id" uuid NULL, "privilege_values" jsonb NOT NULL DEFAULT '{}', "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "entitlements_feature_fkey" FOREIGN KEY ("organization_id", "feature_id") REFERENCES "features" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlements_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlements_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlements_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "entitlements_owner_check" CHECK ((plan_id IS NULL) <> (subscription_id IS NULL)), CONSTRAINT "entitlements_privilege_values_check" CHECK (jsonb_typeof(privilege_values) = 'object'::text));
-- Create index "entitlements_feature_idx" to table: "entitlements"
CREATE INDEX "entitlements_feature_idx" ON "entitlements" ("organization_id", "feature_id");
-- Create index "entitlements_plan_feature_key" to table: "entitlements"
CREATE UNIQUE INDEX "entitlements_plan_feature_key" ON "entitlements" ("organization_id", "plan_id", "feature_id") WHERE ((plan_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "entitlements_subscription_feature_key" to table: "entitlements"
CREATE UNIQUE INDEX "entitlements_subscription_feature_key" ON "entitlements" ("organization_id", "subscription_id", "feature_id") WHERE ((subscription_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create "events" table
CREATE TABLE "events" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "transaction_id" text NOT NULL, "code" text NOT NULL, "external_subscription_id" text NOT NULL, "timestamp" timestamptz NOT NULL, "properties" jsonb NOT NULL, "precise_total_amount" numeric NULL, "ingested_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "metadata" jsonb NOT NULL DEFAULT '{}', "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "events_subscription_transaction_id_key" UNIQUE ("organization_id", "external_subscription_id", "transaction_id"), CONSTRAINT "events_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "events_metadata_check" CHECK (jsonb_typeof(metadata) = 'object'::text));
-- Create index "events_created_at_idx" to table: "events"
CREATE INDEX "events_created_at_idx" ON "events" ("organization_id", "created_at");
-- Create index "events_timestamp_idx" to table: "events"
CREATE INDEX "events_timestamp_idx" ON "events" ("organization_id", "timestamp" DESC, "id" DESC);
-- Create index "events_transaction_id_idx" to table: "events"
CREATE INDEX "events_transaction_id_idx" ON "events" ("organization_id", "transaction_id");
-- Create "feature_privileges" table
CREATE TABLE "feature_privileges" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "feature_id" uuid NOT NULL, "position" integer NOT NULL, "code" text NOT NULL, "name" text NULL, "value_type" text NOT NULL, "select_options" text[] NOT NULL DEFAULT '{}', "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "feature_privileges_feature_fkey" FOREIGN KEY ("organization_id", "feature_id") REFERENCES "features" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "feature_privileges_value_type_check" CHECK (value_type = ANY (ARRAY['integer'::text, 'string'::text, 'boolean'::text, 'select'::text])));
-- Create index "feature_privileges_code_key" to table: "feature_privileges"
CREATE UNIQUE INDEX "feature_privileges_code_key" ON "feature_privileges" ("organization_id", "feature_id", "code") WHERE (deleted_at IS NULL);
-- Create "fixed_charges" table
CREATE TABLE "fixed_charges" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_id" uuid NOT NULL, "parent_id" uuid NULL, "code" text NOT NULL, "add_on_id" uuid NOT NULL, "charge_model" text NOT NULL, "properties" json NOT NULL, "units" numeric NOT NULL, "pay_in_advance" boolean NOT NULL DEFAULT false, "prorated" boolean NOT NULL DEFAULT false, "invoice_display_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "fixed_charges_add_on_fkey" FOREIGN KEY ("organization_id", "add_on_id") REFERENCES "add_ons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fixed_charges_parent_fkey" FOREIGN KEY ("organization_id", "parent_id") REFERENCES "fixed_charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fixed_charges_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "fixed_charges_charge_model_check" CHECK (charge_model = ANY (ARRAY['standard'::text, 'graduated'::text, 'volume'::text])), CONSTRAINT "fixed_charges_parent_id_check" CHECK (parent_id <> id), CONSTRAINT "fixed_charges_units_check" CHECK (units >= (0)::numeric));
-- Create index "fixed_charges_add_on_idx" to table: "fixed_charges"
CREATE INDEX "fixed_charges_add_on_idx" ON "fixed_charges" ("organization_id", "add_on_id") WHERE (deleted_at IS NULL);
-- Create index "fixed_charges_code_key" to table: "fixed_charges"
CREATE UNIQUE INDEX "fixed_charges_code_key" ON "fixed_charges" ("organization_id", "plan_id", "code") WHERE ((parent_id IS NULL) AND (deleted_at IS NULL));
-- Create index "fixed_charges_parent_idx" to table: "fixed_charges"
CREATE INDEX "fixed_charges_parent_idx" ON "fixed_charges" ("organization_id", "parent_id") WHERE ((parent_id IS NOT NULL) AND (deleted_at IS NULL));
-- Create index "fixed_charges_plan_idx" to table: "fixed_charges"
CREATE INDEX "fixed_charges_plan_idx" ON "fixed_charges" ("organization_id", "plan_id") WHERE (deleted_at IS NULL);
-- Create "fixed_charge_events" table
CREATE TABLE "fixed_charge_events" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "fixed_charge_id" uuid NOT NULL, "units" numeric NOT NULL, "timestamp" timestamptz NOT NULL, "apply_units_immediately" boolean NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "fixed_charge_events_fixed_charge_fkey" FOREIGN KEY ("organization_id", "fixed_charge_id") REFERENCES "fixed_charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fixed_charge_events_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fixed_charge_events_units_check" CHECK (units >= (0)::numeric));
-- Create index "fixed_charge_events_fixed_charge_idx" to table: "fixed_charge_events"
CREATE INDEX "fixed_charge_events_fixed_charge_idx" ON "fixed_charge_events" ("organization_id", "fixed_charge_id");
-- Create index "fixed_charge_events_subscription_idx" to table: "fixed_charge_events"
CREATE INDEX "fixed_charge_events_subscription_idx" ON "fixed_charge_events" ("organization_id", "subscription_id", "fixed_charge_id", "timestamp");
-- Create "fixed_charge_taxes" table
CREATE TABLE "fixed_charge_taxes" ("organization_id" uuid NOT NULL, "fixed_charge_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "fixed_charge_id", "tax_id"), CONSTRAINT "fixed_charge_taxes_fixed_charge_fkey" FOREIGN KEY ("organization_id", "fixed_charge_id") REFERENCES "fixed_charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fixed_charge_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "fixed_charge_taxes_tax_idx" to table: "fixed_charge_taxes"
CREATE INDEX "fixed_charge_taxes_tax_idx" ON "fixed_charge_taxes" ("organization_id", "tax_id");
-- Create "fixed_charge_units_overrides" table
CREATE TABLE "fixed_charge_units_overrides" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "fixed_charge_id" uuid NOT NULL, "units" numeric NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "fixed_charge_units_overrides_fixed_charge_fkey" FOREIGN KEY ("organization_id", "fixed_charge_id") REFERENCES "fixed_charges" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fixed_charge_units_overrides_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "fixed_charge_units_overrides_units_check" CHECK (units >= (0)::numeric));
-- Create index "fixed_charge_units_overrides_fixed_charge_idx" to table: "fixed_charge_units_overrides"
CREATE INDEX "fixed_charge_units_overrides_fixed_charge_idx" ON "fixed_charge_units_overrides" ("organization_id", "fixed_charge_id") WHERE (deleted_at IS NULL);
-- Create index "fixed_charge_units_overrides_kept_key" to table: "fixed_charge_units_overrides"
CREATE UNIQUE INDEX "fixed_charge_units_overrides_kept_key" ON "fixed_charge_units_overrides" ("organization_id", "subscription_id", "fixed_charge_id") WHERE (deleted_at IS NULL);
-- Create "idempotency_keys" table
CREATE TABLE "idempotency_keys" ("organization_id" uuid NOT NULL, "key" text NOT NULL, "procedure" text NOT NULL, "request_hash" bytea NOT NULL, "response" bytea NULL, "created_at" timestamptz NOT NULL, "expires_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "key"), CONSTRAINT "idempotency_keys_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "idempotency_keys_key_check" CHECK ((octet_length(key) >= 1) AND (octet_length(key) <= 255)));
-- Create index "idempotency_keys_expires_at_idx" to table: "idempotency_keys"
CREATE INDEX "idempotency_keys_expires_at_idx" ON "idempotency_keys" ("expires_at");
-- Create "inbound_webhooks" table
CREATE TABLE "inbound_webhooks" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "source" text NOT NULL, "integration_id" uuid NULL, "code" text NULL, "event_type" text NOT NULL, "payload" json NOT NULL, "signature" text NULL, "status" text NOT NULL, "attempts" integer NOT NULL DEFAULT 0, "processing_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "inbound_webhooks_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "inbound_webhooks_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "inbound_webhooks_attempts_check" CHECK (attempts >= 0), CONSTRAINT "inbound_webhooks_event_type_check" CHECK (event_type <> ''::text), CONSTRAINT "inbound_webhooks_source_check" CHECK (source <> ''::text), CONSTRAINT "inbound_webhooks_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'processing'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "inbound_webhooks_integration_idx" to table: "inbound_webhooks"
CREATE INDEX "inbound_webhooks_integration_idx" ON "inbound_webhooks" ("organization_id", "integration_id") WHERE (integration_id IS NOT NULL);
-- Create index "inbound_webhooks_retriable_idx" to table: "inbound_webhooks"
CREATE INDEX "inbound_webhooks_retriable_idx" ON "inbound_webhooks" ("organization_id", "created_at") WHERE (status <> 'succeeded'::text);
-- Create index "inbound_webhooks_updated_at_idx" to table: "inbound_webhooks"
CREATE INDEX "inbound_webhooks_updated_at_idx" ON "inbound_webhooks" ("organization_id", "updated_at");
-- Create "integration_collection_mappings" table
CREATE TABLE "integration_collection_mappings" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "integration_id" uuid NOT NULL, "mapping_type" text NOT NULL, "billing_entity_id" uuid NULL, "external_id" text NULL, "external_account_code" text NULL, "external_name" text NULL, "tax_nexus" text NULL, "tax_type" text NULL, "tax_code" text NULL, "currencies" jsonb NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integration_collection_mappings_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_collection_mappings_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_collection_mappings_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_collection_mappings_mapping_type_check" CHECK (mapping_type = ANY (ARRAY['fallback_item'::text, 'coupon'::text, 'subscription_fee'::text, 'minimum_commitment'::text, 'tax'::text, 'prepaid_credit'::text, 'credit_note'::text, 'account'::text, 'currencies'::text])));
-- Create index "integration_collection_mappings_billing_entity_idx" to table: "integration_collection_mappings"
CREATE INDEX "integration_collection_mappings_billing_entity_idx" ON "integration_collection_mappings" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "integration_collection_mappings_integration_idx" to table: "integration_collection_mappings"
CREATE INDEX "integration_collection_mappings_integration_idx" ON "integration_collection_mappings" ("organization_id", "integration_id", "id");
-- Create index "integration_collection_mappings_type_billing_entity_key" to table: "integration_collection_mappings"
CREATE UNIQUE INDEX "integration_collection_mappings_type_billing_entity_key" ON "integration_collection_mappings" ("organization_id", "integration_id", "mapping_type", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "integration_collection_mappings_type_key" to table: "integration_collection_mappings"
CREATE UNIQUE INDEX "integration_collection_mappings_type_key" ON "integration_collection_mappings" ("organization_id", "integration_id", "mapping_type") WHERE (billing_entity_id IS NULL);
-- Create "integration_items" table
CREATE TABLE "integration_items" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "integration_id" uuid NOT NULL, "item_type" text NOT NULL, "external_id" text NOT NULL, "external_account_code" text NULL, "external_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integration_items_external_id_key" UNIQUE ("organization_id", "integration_id", "item_type", "external_id"), CONSTRAINT "integration_items_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_items_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_items_item_type_check" CHECK (item_type = ANY (ARRAY['standard'::text, 'tax'::text, 'account'::text])));
-- Create index "integration_items_integration_idx" to table: "integration_items"
CREATE INDEX "integration_items_integration_idx" ON "integration_items" ("organization_id", "integration_id", "id");
-- Create "integration_mappings" table
CREATE TABLE "integration_mappings" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "integration_id" uuid NOT NULL, "mappable_type" text NOT NULL, "mappable_id" uuid NOT NULL, "billing_entity_id" uuid NULL, "external_id" text NOT NULL, "external_account_code" text NULL, "external_name" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integration_mappings_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_mappings_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_mappings_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_mappings_mappable_type_check" CHECK (mappable_type = ANY (ARRAY['add_on'::text, 'billable_metric'::text, 'product'::text])));
-- Create index "integration_mappings_billing_entity_idx" to table: "integration_mappings"
CREATE INDEX "integration_mappings_billing_entity_idx" ON "integration_mappings" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "integration_mappings_integration_idx" to table: "integration_mappings"
CREATE INDEX "integration_mappings_integration_idx" ON "integration_mappings" ("organization_id", "integration_id", "id");
-- Create index "integration_mappings_mappable_billing_entity_key" to table: "integration_mappings"
CREATE UNIQUE INDEX "integration_mappings_mappable_billing_entity_key" ON "integration_mappings" ("organization_id", "integration_id", "mappable_type", "mappable_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create index "integration_mappings_mappable_key" to table: "integration_mappings"
CREATE UNIQUE INDEX "integration_mappings_mappable_key" ON "integration_mappings" ("organization_id", "integration_id", "mappable_type", "mappable_id") WHERE (billing_entity_id IS NULL);
-- Create "integration_resources" table
CREATE TABLE "integration_resources" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "integration_id" uuid NOT NULL, "resource_type" text NOT NULL, "syncable_id" uuid NOT NULL, "external_id" text NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "integration_resources_syncable_key" UNIQUE ("organization_id", "integration_id", "resource_type", "syncable_id"), CONSTRAINT "integration_resources_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "integration_resources_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "integration_resources_resource_type_check" CHECK (resource_type = ANY (ARRAY['invoice'::text, 'payment'::text, 'credit_note'::text, 'subscription'::text])));
-- Create "invites" table
CREATE TABLE "invites" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "email" text NOT NULL, "role_ids" uuid[] NOT NULL, "token_hash" bytea NOT NULL, "status" text NOT NULL, "expires_at" timestamptz NOT NULL, "accepted_at" timestamptz NULL, "revoked_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invites_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invites_role_ids_check" CHECK (cardinality(role_ids) > 0), CONSTRAINT "invites_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'accepted'::text, 'revoked'::text])));
-- Create index "invites_email_pending_key" to table: "invites"
CREATE UNIQUE INDEX "invites_email_pending_key" ON "invites" ("organization_id", "email") WHERE (status = 'pending'::text);
-- Create index "invites_token_hash_key" to table: "invites"
CREATE UNIQUE INDEX "invites_token_hash_key" ON "invites" ("token_hash");
-- Create "invoice_applied_taxes" table
CREATE TABLE "invoice_applied_taxes" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "tax_id" uuid NULL, "tax_code" text NOT NULL, "tax_name" text NOT NULL, "tax_description" text NULL, "tax_rate" numeric NOT NULL, "fees_amount" bigint NOT NULL, "taxable_base_amount" bigint NOT NULL, "amount" bigint NOT NULL, "precise_amount" numeric NOT NULL, "currency" text NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_applied_taxes_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_applied_taxes_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_applied_taxes_taxable_base_amount_check" CHECK (taxable_base_amount >= 0));
-- Create index "invoice_applied_taxes_invoice_idx" to table: "invoice_applied_taxes"
CREATE INDEX "invoice_applied_taxes_invoice_idx" ON "invoice_applied_taxes" ("organization_id", "invoice_id");
-- Create "invoice_credits" table
CREATE TABLE "invoice_credits" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "applied_coupon_id" uuid NULL, "credit_note_id" uuid NULL, "progressive_billing_invoice_id" uuid NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "before_taxes" boolean NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_credits_applied_coupon_fkey" FOREIGN KEY ("organization_id", "applied_coupon_id") REFERENCES "applied_coupons" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_credits_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_credits_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_credits_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_credits_progressive_billing_invoice_fkey" FOREIGN KEY ("organization_id", "progressive_billing_invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_credits_amount_check" CHECK (amount >= 0), CONSTRAINT "invoice_credits_currency_check" CHECK (currency <> ''::text), CONSTRAINT "invoice_credits_source_check" CHECK (num_nonnulls(applied_coupon_id, credit_note_id, progressive_billing_invoice_id) = 1));
-- Create index "invoice_credits_applied_coupon_idx" to table: "invoice_credits"
CREATE INDEX "invoice_credits_applied_coupon_idx" ON "invoice_credits" ("organization_id", "applied_coupon_id") WHERE (applied_coupon_id IS NOT NULL);
-- Create index "invoice_credits_credit_note_idx" to table: "invoice_credits"
CREATE INDEX "invoice_credits_credit_note_idx" ON "invoice_credits" ("organization_id", "credit_note_id") WHERE (credit_note_id IS NOT NULL);
-- Create index "invoice_credits_invoice_idx" to table: "invoice_credits"
CREATE INDEX "invoice_credits_invoice_idx" ON "invoice_credits" ("organization_id", "invoice_id", "created_at");
-- Create index "invoice_credits_progressive_billing_invoice_idx" to table: "invoice_credits"
CREATE INDEX "invoice_credits_progressive_billing_invoice_idx" ON "invoice_credits" ("organization_id", "progressive_billing_invoice_id") WHERE (progressive_billing_invoice_id IS NOT NULL);
-- Create "invoice_error_details" table
CREATE TABLE "invoice_error_details" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "error_code" text NOT NULL, "details" jsonb NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_error_details_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_error_details_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_error_details_error_code_check" CHECK (error_code = ANY (ARRAY['not_provided'::text, 'tax_error'::text, 'tax_voiding_error'::text, 'invoice_generation_error'::text])));
-- Create index "invoice_error_details_invoice_idx" to table: "invoice_error_details"
CREATE INDEX "invoice_error_details_invoice_idx" ON "invoice_error_details" ("organization_id", "invoice_id");
-- Create "payment_requests" table
CREATE TABLE "payment_requests" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "customer_id" uuid NOT NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "email" text NULL, "payment_status" text NOT NULL, "payment_attempts" integer NOT NULL DEFAULT 0, "dunning_campaign_id" uuid NULL, "payment_method_type" text NULL, "payment_method_id" uuid NULL, "ready_for_payment_processing" boolean NOT NULL DEFAULT false, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payment_requests_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_requests_dunning_campaign_fkey" FOREIGN KEY ("organization_id", "dunning_campaign_id") REFERENCES "dunning_campaigns" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_requests_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_requests_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_requests_amount_check" CHECK (amount >= 0), CONSTRAINT "payment_requests_payment_attempts_check" CHECK (payment_attempts >= 0), CONSTRAINT "payment_requests_payment_method_type_check" CHECK (payment_method_type = ANY (ARRAY['provider'::text, 'manual'::text])), CONSTRAINT "payment_requests_payment_status_check" CHECK (payment_status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "payment_requests_customer_idx" to table: "payment_requests"
CREATE INDEX "payment_requests_customer_idx" ON "payment_requests" ("organization_id", "customer_id");
-- Create index "payment_requests_dunning_campaign_idx" to table: "payment_requests"
CREATE INDEX "payment_requests_dunning_campaign_idx" ON "payment_requests" ("organization_id", "dunning_campaign_id") WHERE (dunning_campaign_id IS NOT NULL);
-- Create index "payment_requests_payment_method_idx" to table: "payment_requests"
CREATE INDEX "payment_requests_payment_method_idx" ON "payment_requests" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create "payments" table
CREATE TABLE "payments" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "payable_type" text NOT NULL, "invoice_id" uuid NULL, "payment_request_id" uuid NULL, "customer_id" uuid NOT NULL, "payment_kind" text NOT NULL, "status" text NOT NULL, "provider_status" text NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "reference" text NULL, "paid_at" timestamptz NULL, "integration_id" uuid NULL, "provider_payment_id" text NULL, "provider_payment_method_id" text NULL, "provider_payment_data" json NULL, "provider_method_details" jsonb NULL, "payment_method_id" uuid NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "error_code" text NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payments_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_payment_method_fkey" FOREIGN KEY ("organization_id", "payment_method_id") REFERENCES "payment_methods" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_payment_request_fkey" FOREIGN KEY ("organization_id", "payment_request_id") REFERENCES "payment_requests" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payments_amount_check" CHECK (amount >= 0), CONSTRAINT "payments_payable_check" CHECK (((payable_type = 'invoice'::text) AND (invoice_id IS NOT NULL) AND (payment_request_id IS NULL)) OR ((payable_type = 'payment_request'::text) AND (payment_request_id IS NOT NULL) AND (invoice_id IS NULL))), CONSTRAINT "payments_payable_type_check" CHECK (payable_type = ANY (ARRAY['invoice'::text, 'payment_request'::text])), CONSTRAINT "payments_payment_kind_check" CHECK (payment_kind = ANY (ARRAY['provider'::text, 'manual'::text, 'x402'::text])), CONSTRAINT "payments_reference_check" CHECK (char_length(reference) <= 40), CONSTRAINT "payments_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'processing'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "payments_customer_idx" to table: "payments"
CREATE INDEX "payments_customer_idx" ON "payments" ("organization_id", "customer_id");
-- Create index "payments_invoice_idx" to table: "payments"
CREATE INDEX "payments_invoice_idx" ON "payments" ("organization_id", "invoice_id") WHERE (invoice_id IS NOT NULL);
-- Create index "payments_invoice_pending_provider_key" to table: "payments"
CREATE UNIQUE INDEX "payments_invoice_pending_provider_key" ON "payments" ("organization_id", "invoice_id") WHERE ((payment_kind = 'provider'::text) AND (status = ANY (ARRAY['pending'::text, 'processing'::text])) AND (invoice_id IS NOT NULL));
-- Create index "payments_payment_method_idx" to table: "payments"
CREATE INDEX "payments_payment_method_idx" ON "payments" ("organization_id", "payment_method_id") WHERE (payment_method_id IS NOT NULL);
-- Create index "payments_payment_request_idx" to table: "payments"
CREATE INDEX "payments_payment_request_idx" ON "payments" ("organization_id", "payment_request_id") WHERE (payment_request_id IS NOT NULL);
-- Create index "payments_payment_request_pending_provider_key" to table: "payments"
CREATE UNIQUE INDEX "payments_payment_request_pending_provider_key" ON "payments" ("organization_id", "payment_request_id") WHERE ((payment_kind = 'provider'::text) AND (status = ANY (ARRAY['pending'::text, 'processing'::text])) AND (payment_request_id IS NOT NULL));
-- Create index "payments_provider_payment_idx" to table: "payments"
CREATE INDEX "payments_provider_payment_idx" ON "payments" ("organization_id", "integration_id", "provider_payment_id") WHERE (provider_payment_id IS NOT NULL);
-- Create "invoice_settlements" table
CREATE TABLE "invoice_settlements" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "settlement_type" text NOT NULL, "payment_id" uuid NULL, "credit_note_id" uuid NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_settlements_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_settlements_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_settlements_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_settlements_payment_fkey" FOREIGN KEY ("organization_id", "payment_id") REFERENCES "payments" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_settlements_settlement_type_check" CHECK (settlement_type = ANY (ARRAY['payment'::text, 'credit_note'::text])));
-- Create index "invoice_settlements_credit_note_idx" to table: "invoice_settlements"
CREATE INDEX "invoice_settlements_credit_note_idx" ON "invoice_settlements" ("organization_id", "credit_note_id") WHERE (credit_note_id IS NOT NULL);
-- Create index "invoice_settlements_invoice_idx" to table: "invoice_settlements"
CREATE INDEX "invoice_settlements_invoice_idx" ON "invoice_settlements" ("organization_id", "invoice_id");
-- Create index "invoice_settlements_payment_idx" to table: "invoice_settlements"
CREATE INDEX "invoice_settlements_payment_idx" ON "invoice_settlements" ("organization_id", "payment_id") WHERE (payment_id IS NOT NULL);
-- Create "invoice_steps" table
CREATE TABLE "invoice_steps" ("organization_id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "kind" text NOT NULL, "status" text NOT NULL, "attempt" integer NOT NULL, "error" text NOT NULL DEFAULT '', "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "invoice_id", "kind"), CONSTRAINT "invoice_steps_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_steps_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_steps_attempt_check" CHECK (attempt >= 1), CONSTRAINT "invoice_steps_error_check" CHECK ((status = 'succeeded'::text) = (error = ''::text)), CONSTRAINT "invoice_steps_kind_check" CHECK (kind = ANY (ARRAY['tax'::text, 'rendering'::text, 'accounting_sync'::text, 'crm_sync'::text, 'payment'::text])), CONSTRAINT "invoice_steps_status_check" CHECK (status = ANY (ARRAY['succeeded'::text, 'retrying'::text, 'failed'::text])));
-- Create "invoice_subscriptions" table
CREATE TABLE "invoice_subscriptions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "invoicing_reason" text NOT NULL, "from_datetime" timestamptz NOT NULL, "to_datetime" timestamptz NOT NULL, "charges_from_datetime" timestamptz NOT NULL, "charges_to_datetime" timestamptz NOT NULL, "fixed_charges_from_datetime" timestamptz NOT NULL, "fixed_charges_to_datetime" timestamptz NOT NULL, "billing_timestamp" timestamptz NOT NULL, "recurring" boolean NOT NULL, "regenerated_invoice_id" uuid NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "invoice_subscriptions_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "invoice_subscriptions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_subscriptions_regenerated_invoice_fkey" FOREIGN KEY ("organization_id", "regenerated_invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE SET NULL, CONSTRAINT "invoice_subscriptions_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "invoice_subscriptions_invoicing_reason_check" CHECK (invoicing_reason = ANY (ARRAY['subscription_starting'::text, 'subscription_periodic'::text, 'subscription_terminating'::text, 'in_advance_charge'::text, 'in_advance_charge_periodic'::text, 'progressive_billing'::text])));
-- Create index "invoice_subscriptions_charges_key" to table: "invoice_subscriptions"
CREATE UNIQUE INDEX "invoice_subscriptions_charges_key" ON "invoice_subscriptions" ("organization_id", "subscription_id", "charges_from_datetime", "charges_to_datetime") WHERE (recurring AND (charges_from_datetime <> '0001-01-01 00:00:00+00'::timestamp with time zone) AND (regenerated_invoice_id IS NULL));
-- Create index "invoice_subscriptions_fixed_charges_key" to table: "invoice_subscriptions"
CREATE UNIQUE INDEX "invoice_subscriptions_fixed_charges_key" ON "invoice_subscriptions" ("organization_id", "subscription_id", "fixed_charges_from_datetime", "fixed_charges_to_datetime") WHERE (recurring AND (fixed_charges_from_datetime <> '0001-01-01 00:00:00+00'::timestamp with time zone) AND (regenerated_invoice_id IS NULL));
-- Create index "invoice_subscriptions_invoice_idx" to table: "invoice_subscriptions"
CREATE INDEX "invoice_subscriptions_invoice_idx" ON "invoice_subscriptions" ("organization_id", "invoice_id");
-- Create index "invoice_subscriptions_reason_key" to table: "invoice_subscriptions"
CREATE UNIQUE INDEX "invoice_subscriptions_reason_key" ON "invoice_subscriptions" ("organization_id", "subscription_id", "invoicing_reason") WHERE ((invoicing_reason = ANY (ARRAY['subscription_starting'::text, 'subscription_terminating'::text])) AND (regenerated_invoice_id IS NULL));
-- Create index "invoice_subscriptions_regenerated_invoice_idx" to table: "invoice_subscriptions"
CREATE INDEX "invoice_subscriptions_regenerated_invoice_idx" ON "invoice_subscriptions" ("organization_id", "regenerated_invoice_id") WHERE (regenerated_invoice_id IS NOT NULL);
-- Create index "invoice_subscriptions_subscription_idx" to table: "invoice_subscriptions"
CREATE INDEX "invoice_subscriptions_subscription_idx" ON "invoice_subscriptions" ("organization_id", "subscription_id", "from_datetime");
-- Create "lifetime_usages" table
CREATE TABLE "lifetime_usages" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "external_subscription_id" text NOT NULL, "currency" text NOT NULL, "historical_usage_amount" bigint NOT NULL, "invoiced_usage_amount" bigint NOT NULL, "current_usage_amount" bigint NOT NULL, "recalculate_invoiced_usage" boolean NOT NULL, "recalculate_current_usage" boolean NOT NULL, "invoiced_usage_amount_refreshed_at" timestamptz NULL, "current_usage_amount_refreshed_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "lifetime_usages_external_subscription_id_key" UNIQUE ("organization_id", "external_subscription_id"), CONSTRAINT "lifetime_usages_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "lifetime_usages_current_usage_amount_check" CHECK (current_usage_amount >= 0), CONSTRAINT "lifetime_usages_historical_usage_amount_check" CHECK (historical_usage_amount >= 0), CONSTRAINT "lifetime_usages_invoiced_usage_amount_check" CHECK (invoiced_usage_amount >= 0));
-- Create index "lifetime_usages_recalculate_idx" to table: "lifetime_usages"
CREATE INDEX "lifetime_usages_recalculate_idx" ON "lifetime_usages" ("organization_id", "id") WHERE (recalculate_invoiced_usage OR recalculate_current_usage);
-- Create index "lifetime_usages_subscription_idx" to table: "lifetime_usages"
CREATE INDEX "lifetime_usages_subscription_idx" ON "lifetime_usages" ("organization_id", "subscription_id");
-- Create "membership_roles" table
CREATE TABLE "membership_roles" ("organization_id" uuid NOT NULL, "id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY, "membership_id" uuid NOT NULL, "role_id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "membership_roles_membership_fkey" FOREIGN KEY ("organization_id", "membership_id") REFERENCES "memberships" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "membership_roles_membership_idx" to table: "membership_roles"
CREATE INDEX "membership_roles_membership_idx" ON "membership_roles" ("organization_id", "membership_id") WHERE (deleted_at IS NULL);
-- Create index "membership_roles_membership_role_key" to table: "membership_roles"
CREATE UNIQUE INDEX "membership_roles_membership_role_key" ON "membership_roles" ("organization_id", "membership_id", "role_id") WHERE (deleted_at IS NULL);
-- Create index "membership_roles_role_idx" to table: "membership_roles"
CREATE INDEX "membership_roles_role_idx" ON "membership_roles" ("organization_id", "role_id") WHERE (deleted_at IS NULL);
-- Create "quotes" table
CREATE TABLE "quotes" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "number" text NOT NULL, "sequential_id" integer NOT NULL, "customer_id" uuid NOT NULL, "order_type" text NOT NULL, "subscription_id" uuid NULL, "images" text[] NOT NULL DEFAULT '{}', "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "quotes_number_key" UNIQUE ("organization_id", "number"), CONSTRAINT "quotes_sequential_id_key" UNIQUE ("organization_id", "sequential_id"), CONSTRAINT "quotes_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quotes_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quotes_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quotes_order_type_check" CHECK (order_type = ANY (ARRAY['subscription_creation'::text, 'subscription_amendment'::text, 'one_off'::text])), CONSTRAINT "quotes_sequential_id_check" CHECK (sequential_id >= 0));
-- Create index "quotes_created_at_idx" to table: "quotes"
CREATE INDEX "quotes_created_at_idx" ON "quotes" ("organization_id", "created_at", "id");
-- Create index "quotes_customer_idx" to table: "quotes"
CREATE INDEX "quotes_customer_idx" ON "quotes" ("organization_id", "customer_id");
-- Create index "quotes_subscription_idx" to table: "quotes"
CREATE INDEX "quotes_subscription_idx" ON "quotes" ("organization_id", "subscription_id") WHERE (subscription_id IS NOT NULL);
-- Create "quote_versions" table
CREATE TABLE "quote_versions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "quote_id" uuid NOT NULL, "version" integer NOT NULL, "status" text NOT NULL, "void_reason" text NULL, "content" text NULL, "billing_items" json NULL, "mention_variables" json NULL, "currency" text NULL, "billing_entity_id" uuid NULL, "approved_at" timestamptz NULL, "voided_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "quote_versions_version_key" UNIQUE ("organization_id", "quote_id", "version"), CONSTRAINT "quote_versions_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quote_versions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quote_versions_quote_fkey" FOREIGN KEY ("organization_id", "quote_id") REFERENCES "quotes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "quote_versions_status_check" CHECK (status = ANY (ARRAY['draft'::text, 'approved'::text, 'voided'::text])), CONSTRAINT "quote_versions_version_check" CHECK (version >= 1), CONSTRAINT "quote_versions_void_reason_check" CHECK (void_reason = ANY (ARRAY['manual'::text, 'superseded'::text, 'cascade_of_expired'::text, 'cascade_of_voided'::text])));
-- Create index "quote_versions_active_key" to table: "quote_versions"
CREATE UNIQUE INDEX "quote_versions_active_key" ON "quote_versions" ("organization_id", "quote_id") WHERE (status <> 'voided'::text);
-- Create index "quote_versions_billing_entity_idx" to table: "quote_versions"
CREATE INDEX "quote_versions_billing_entity_idx" ON "quote_versions" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create "order_forms" table
CREATE TABLE "order_forms" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "number" text NOT NULL, "sequential_id" integer NOT NULL, "customer_id" uuid NOT NULL, "quote_version_id" uuid NOT NULL, "status" text NOT NULL, "void_reason" text NULL, "expires_at" timestamptz NULL, "signed_at" timestamptz NULL, "signed_document" text NULL, "voided_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "order_forms_number_key" UNIQUE ("organization_id", "number"), CONSTRAINT "order_forms_quote_version_key" UNIQUE ("organization_id", "quote_version_id"), CONSTRAINT "order_forms_sequential_id_key" UNIQUE ("organization_id", "sequential_id"), CONSTRAINT "order_forms_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "order_forms_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "order_forms_quote_version_fkey" FOREIGN KEY ("organization_id", "quote_version_id") REFERENCES "quote_versions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "order_forms_sequential_id_check" CHECK (sequential_id >= 0), CONSTRAINT "order_forms_status_check" CHECK (status = ANY (ARRAY['generated'::text, 'signed'::text, 'expired'::text, 'voided'::text])), CONSTRAINT "order_forms_void_reason_check" CHECK (void_reason = ANY (ARRAY['manual'::text, 'expired'::text, 'invalid'::text])));
-- Create index "order_forms_created_at_idx" to table: "order_forms"
CREATE INDEX "order_forms_created_at_idx" ON "order_forms" ("organization_id", "created_at", "id");
-- Create index "order_forms_customer_idx" to table: "order_forms"
CREATE INDEX "order_forms_customer_idx" ON "order_forms" ("organization_id", "customer_id");
-- Create index "order_forms_expiring_idx" to table: "order_forms"
CREATE INDEX "order_forms_expiring_idx" ON "order_forms" ("expires_at") WHERE ((status = 'generated'::text) AND (expires_at IS NOT NULL));
-- Create "orders" table
CREATE TABLE "orders" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "number" text NOT NULL, "sequential_id" integer NOT NULL, "customer_id" uuid NOT NULL, "order_form_id" uuid NOT NULL, "status" text NOT NULL, "execution_mode" text NULL, "execute_at" timestamptz NULL, "executed_at" timestamptz NULL, "execution_record" json NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "orders_number_key" UNIQUE ("organization_id", "number"), CONSTRAINT "orders_order_form_key" UNIQUE ("organization_id", "order_form_id"), CONSTRAINT "orders_sequential_id_key" UNIQUE ("organization_id", "sequential_id"), CONSTRAINT "orders_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "orders_order_form_fkey" FOREIGN KEY ("organization_id", "order_form_id") REFERENCES "order_forms" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "orders_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "orders_execution_mode_check" CHECK (execution_mode = ANY (ARRAY['execute'::text, 'order_only'::text])), CONSTRAINT "orders_sequential_id_check" CHECK (sequential_id >= 0), CONSTRAINT "orders_status_check" CHECK (status = ANY (ARRAY['created'::text, 'executed'::text, 'failed'::text])));
-- Create index "orders_created_at_idx" to table: "orders"
CREATE INDEX "orders_created_at_idx" ON "orders" ("organization_id", "created_at", "id");
-- Create index "orders_customer_idx" to table: "orders"
CREATE INDEX "orders_customer_idx" ON "orders" ("organization_id", "customer_id");
-- Create index "orders_executable_idx" to table: "orders"
CREATE INDEX "orders_executable_idx" ON "orders" ("execute_at") WHERE ((status = 'created'::text) AND (execute_at IS NOT NULL));
-- Create "password_resets" table
CREATE TABLE "password_resets" ("id" uuid NOT NULL, "user_id" uuid NOT NULL, "token_hash" bytea NOT NULL, "expires_at" timestamptz NOT NULL, "used_at" timestamptz NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "password_resets_user_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "password_resets_expires_at_idx" to table: "password_resets"
CREATE INDEX "password_resets_expires_at_idx" ON "password_resets" ("expires_at");
-- Create index "password_resets_token_hash_key" to table: "password_resets"
CREATE UNIQUE INDEX "password_resets_token_hash_key" ON "password_resets" ("token_hash");
-- Create index "password_resets_user_idx" to table: "password_resets"
CREATE INDEX "password_resets_user_idx" ON "password_resets" ("user_id");
-- Create "payment_intents" table
CREATE TABLE "payment_intents" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "status" text NOT NULL, "payment_url" text NULL, "provider_session_id" text NULL, "expires_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payment_intents_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_intents_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_intents_status_check" CHECK (status = ANY (ARRAY['active'::text, 'expired'::text])));
-- Create index "payment_intents_expires_at_idx" to table: "payment_intents"
CREATE INDEX "payment_intents_expires_at_idx" ON "payment_intents" ("organization_id", "expires_at") WHERE (status = 'active'::text);
-- Create index "payment_intents_invoice_active_key" to table: "payment_intents"
CREATE UNIQUE INDEX "payment_intents_invoice_active_key" ON "payment_intents" ("organization_id", "invoice_id") WHERE (status = 'active'::text);
-- Create index "payment_intents_invoice_idx" to table: "payment_intents"
CREATE INDEX "payment_intents_invoice_idx" ON "payment_intents" ("organization_id", "invoice_id");
-- Create "payment_receipts" table
CREATE TABLE "payment_receipts" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "payment_id" uuid NOT NULL, "billing_entity_id" uuid NULL, "number" text NOT NULL, "file" text NULL, "xml_file" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "payment_receipts_number_key" UNIQUE ("organization_id", "number"), CONSTRAINT "payment_receipts_payment_key" UNIQUE ("organization_id", "payment_id"), CONSTRAINT "payment_receipts_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_receipts_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_receipts_payment_fkey" FOREIGN KEY ("organization_id", "payment_id") REFERENCES "payments" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "payment_receipts_billing_entity_idx" to table: "payment_receipts"
CREATE INDEX "payment_receipts_billing_entity_idx" ON "payment_receipts" ("organization_id", "billing_entity_id") WHERE (billing_entity_id IS NOT NULL);
-- Create "payment_request_invoices" table
CREATE TABLE "payment_request_invoices" ("organization_id" uuid NOT NULL, "payment_request_id" uuid NOT NULL, "invoice_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "payment_request_id", "invoice_id"), CONSTRAINT "payment_request_invoices_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "payment_request_invoices_payment_request_fkey" FOREIGN KEY ("organization_id", "payment_request_id") REFERENCES "payment_requests" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "payment_request_invoices_invoice_idx" to table: "payment_request_invoices"
CREATE INDEX "payment_request_invoices_invoice_idx" ON "payment_request_invoices" ("organization_id", "invoice_id");
-- Create "pending_vies_checks" table
CREATE TABLE "pending_vies_checks" ("organization_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "billing_entity_id" uuid NOT NULL, "tax_identification_number" text NULL, "attempts_count" integer NOT NULL DEFAULT 0, "last_attempt_at" timestamptz NULL, "last_error_type" text NULL, "last_error_message" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "customer_id"), CONSTRAINT "pending_vies_checks_billing_entity_fkey" FOREIGN KEY ("organization_id", "billing_entity_id") REFERENCES "billing_entities" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "pending_vies_checks_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "pending_vies_checks_attempts_count_check" CHECK (attempts_count >= 0), CONSTRAINT "pending_vies_checks_last_error_type_check" CHECK (last_error_type = ANY (ARRAY['rate_limit'::text, 'timeout'::text, 'blocked'::text, 'invalid_requester'::text, 'service_unavailable'::text, 'member_state_unavailable'::text, 'unknown'::text])));
-- Create index "pending_vies_checks_billing_entity_idx" to table: "pending_vies_checks"
CREATE INDEX "pending_vies_checks_billing_entity_idx" ON "pending_vies_checks" ("organization_id", "billing_entity_id");
-- Create "plan_rate_cards" table
CREATE TABLE "plan_rate_cards" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_id" uuid NOT NULL, "rate_card_id" uuid NOT NULL, "units" numeric NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "plan_rate_cards_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "plan_rate_cards_rate_card_fkey" FOREIGN KEY ("organization_id", "rate_card_id") REFERENCES "rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "plan_rate_cards_units_check" CHECK (units >= (0)::numeric));
-- Create index "plan_rate_cards_rate_card_idx" to table: "plan_rate_cards"
CREATE INDEX "plan_rate_cards_rate_card_idx" ON "plan_rate_cards" ("organization_id", "rate_card_id");
-- Create index "plan_rate_cards_rate_card_key_idx" to table: "plan_rate_cards"
CREATE UNIQUE INDEX "plan_rate_cards_rate_card_key_idx" ON "plan_rate_cards" ("organization_id", "plan_id", "rate_card_id") WHERE (deleted_at IS NULL);
-- Create "plan_taxes" table
CREATE TABLE "plan_taxes" ("organization_id" uuid NOT NULL, "plan_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "plan_id", "tax_id"), CONSTRAINT "plan_taxes_plan_fkey" FOREIGN KEY ("organization_id", "plan_id") REFERENCES "plans" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "plan_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "plan_taxes_tax_idx" to table: "plan_taxes"
CREATE INDEX "plan_taxes_tax_idx" ON "plan_taxes" ("organization_id", "tax_id");
-- Create "product_filter_values" table
CREATE TABLE "product_filter_values" ("organization_id" uuid NOT NULL, "id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY, "product_filter_id" uuid NOT NULL, "position" integer NOT NULL, "billable_metric_filter_id" uuid NOT NULL, "value" text NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "product_filter_values_product_filter_fkey" FOREIGN KEY ("organization_id", "product_filter_id") REFERENCES "product_filters" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "product_filter_values_billable_metric_filter_idx" to table: "product_filter_values"
CREATE INDEX "product_filter_values_billable_metric_filter_idx" ON "product_filter_values" ("organization_id", "billable_metric_filter_id");
-- Create index "product_filter_values_position_idx" to table: "product_filter_values"
CREATE UNIQUE INDEX "product_filter_values_position_idx" ON "product_filter_values" ("organization_id", "product_filter_id", "position") WHERE (deleted_at IS NULL);
-- Create "quote_owners" table
CREATE TABLE "quote_owners" ("organization_id" uuid NOT NULL, "quote_id" uuid NOT NULL, "membership_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "quote_id", "membership_id"), CONSTRAINT "quote_owners_membership_fkey" FOREIGN KEY ("organization_id", "membership_id") REFERENCES "memberships" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "quote_owners_quote_fkey" FOREIGN KEY ("organization_id", "quote_id") REFERENCES "quotes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "quote_owners_membership_idx" to table: "quote_owners"
CREATE INDEX "quote_owners_membership_idx" ON "quote_owners" ("organization_id", "membership_id");
-- Create "rate_card_taxes" table
CREATE TABLE "rate_card_taxes" ("organization_id" uuid NOT NULL, "rate_card_id" uuid NOT NULL, "tax_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "rate_card_id", "tax_id"), CONSTRAINT "rate_card_taxes_rate_card_fkey" FOREIGN KEY ("organization_id", "rate_card_id") REFERENCES "rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "rate_card_taxes_tax_fkey" FOREIGN KEY ("organization_id", "tax_id") REFERENCES "taxes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "rate_card_taxes_tax_idx" to table: "rate_card_taxes"
CREATE INDEX "rate_card_taxes_tax_idx" ON "rate_card_taxes" ("organization_id", "tax_id");
-- Create "rate_phases" table
CREATE TABLE "rate_phases" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "plan_rate_card_id" uuid NOT NULL, "code" text NOT NULL, "position" integer NOT NULL, "name" text NULL, "billing_interval_cycle_count" integer NULL, "override_rate_model" text NULL, "override_properties" json NULL, "override_min_amount" bigint NULL, "override_billing_interval_count" integer NULL, "override_billing_interval_unit" text NULL, "override_pricing_unit_conversion_rate" numeric NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "rate_phases_plan_rate_card_fkey" FOREIGN KEY ("organization_id", "plan_rate_card_id") REFERENCES "plan_rate_cards" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "rate_phases_billing_interval_cycle_count_check" CHECK (billing_interval_cycle_count > 0), CONSTRAINT "rate_phases_override_billing_interval_unit_check" CHECK (override_billing_interval_unit = ANY (ARRAY['day'::text, 'week'::text, 'month'::text, 'year'::text])), CONSTRAINT "rate_phases_override_check" CHECK ((override_rate_model IS NULL) = (override_properties IS NULL)), CONSTRAINT "rate_phases_override_rate_model_check" CHECK (override_rate_model = ANY (ARRAY['standard'::text, 'graduated'::text, 'graduated_percentage'::text, 'package'::text, 'percentage'::text, 'volume'::text, 'dynamic'::text])), CONSTRAINT "rate_phases_position_check" CHECK ("position" > 0));
-- Create index "rate_phases_code_idx" to table: "rate_phases"
CREATE UNIQUE INDEX "rate_phases_code_idx" ON "rate_phases" ("organization_id", "plan_rate_card_id", "code") WHERE (deleted_at IS NULL);
-- Create index "rate_phases_position_idx" to table: "rate_phases"
CREATE UNIQUE INDEX "rate_phases_position_idx" ON "rate_phases" ("organization_id", "plan_rate_card_id", "position") WHERE (deleted_at IS NULL);
-- Create "record_deletions" table
CREATE TABLE "record_deletions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "record_table" text NOT NULL, "record_id" uuid NOT NULL, "deleted_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "record_deletions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "record_deletions_record_table_check" CHECK (record_table = ANY (ARRAY['fees'::text, 'invoice_subscriptions'::text, 'invoice_applied_taxes'::text, 'credit_note_applied_taxes'::text])));
-- Create index "record_deletions_deleted_at_idx" to table: "record_deletions"
CREATE INDEX "record_deletions_deleted_at_idx" ON "record_deletions" ("organization_id", "deleted_at");
-- Create index "record_deletions_expiry_idx" to table: "record_deletions"
CREATE INDEX "record_deletions_expiry_idx" ON "record_deletions" ("deleted_at");
-- Create index "record_deletions_updated_at_idx" to table: "record_deletions"
CREATE INDEX "record_deletions_updated_at_idx" ON "record_deletions" ("organization_id", "updated_at");
-- Create "refunds" table
CREATE TABLE "refunds" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "payment_id" uuid NOT NULL, "reason" text NULL, "credit_note_id" uuid NULL, "subscription_id" uuid NULL, "integration_id" uuid NULL, "payment_provider_customer_id" uuid NULL, "amount" bigint NOT NULL, "currency" text NOT NULL, "status" text NOT NULL, "provider_refund_id" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "refunds_credit_note_fkey" FOREIGN KEY ("organization_id", "credit_note_id") REFERENCES "credit_notes" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_integration_fkey" FOREIGN KEY ("organization_id", "integration_id") REFERENCES "integrations" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_payment_fkey" FOREIGN KEY ("organization_id", "payment_id") REFERENCES "payments" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_provider_customer_fkey" FOREIGN KEY ("organization_id", "payment_provider_customer_id") REFERENCES "payment_provider_customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "refunds_amount_check" CHECK (amount > 0), CONSTRAINT "refunds_reason_check" CHECK (reason = ANY (ARRAY['credit_note'::text, 'subscription_activation_expired'::text])), CONSTRAINT "refunds_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "refunds_credit_note_idx" to table: "refunds"
CREATE INDEX "refunds_credit_note_idx" ON "refunds" ("organization_id", "credit_note_id") WHERE (credit_note_id IS NOT NULL);
-- Create index "refunds_payment_idx" to table: "refunds"
CREATE INDEX "refunds_payment_idx" ON "refunds" ("organization_id", "payment_id");
-- Create index "refunds_provider_customer_idx" to table: "refunds"
CREATE INDEX "refunds_provider_customer_idx" ON "refunds" ("organization_id", "payment_provider_customer_id") WHERE (payment_provider_customer_id IS NOT NULL);
-- Create index "refunds_provider_refund_idx" to table: "refunds"
CREATE INDEX "refunds_provider_refund_idx" ON "refunds" ("organization_id", "integration_id", "provider_refund_id") WHERE (provider_refund_id IS NOT NULL);
-- Create index "refunds_subscription_idx" to table: "refunds"
CREATE INDEX "refunds_subscription_idx" ON "refunds" ("organization_id", "subscription_id") WHERE (subscription_id IS NOT NULL);
-- Create "roles" table
CREATE TABLE "roles" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NOT NULL, "description" text NULL, "permissions" text[] NOT NULL DEFAULT '{}', "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "roles_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roles_code_check" CHECK (code <> ALL (ARRAY['admin'::text, 'finance'::text, 'manager'::text])));
-- Create index "roles_code_key" to table: "roles"
CREATE UNIQUE INDEX "roles_code_key" ON "roles" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create "security_logs" table
CREATE TABLE "security_logs" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "user_id" uuid NULL, "api_key_id" uuid NULL, "log_type" text NOT NULL, "log_event" text NOT NULL, "resources" jsonb NULL, "device_info" jsonb NULL, "logged_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "security_logs_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "security_logs_logged_at_idx" to table: "security_logs"
CREATE INDEX "security_logs_logged_at_idx" ON "security_logs" ("organization_id", "logged_at" DESC, "id");
-- Create "sessions" table
CREATE TABLE "sessions" ("id" uuid NOT NULL, "user_id" uuid NOT NULL, "token_hash" bytea NOT NULL, "method" text NOT NULL, "user_agent" text NOT NULL DEFAULT '', "ip" text NOT NULL DEFAULT '', "created_at" timestamptz NOT NULL, "last_seen_at" timestamptz NOT NULL, "expires_at" timestamptz NOT NULL, "revoked_at" timestamptz NULL, "sso_organization_id" uuid NULL, "sso_issuer" text NOT NULL DEFAULT '', PRIMARY KEY ("id"), CONSTRAINT "sessions_user_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "sessions_method_check" CHECK (method = ANY (ARRAY['email_password'::text, 'google_oauth'::text, 'okta'::text, 'entra_id'::text, 'oidc'::text])));
-- Create index "sessions_expires_at_idx" to table: "sessions"
CREATE INDEX "sessions_expires_at_idx" ON "sessions" ("expires_at");
-- Create index "sessions_token_hash_key" to table: "sessions"
CREATE UNIQUE INDEX "sessions_token_hash_key" ON "sessions" ("token_hash");
-- Create index "sessions_user_idx" to table: "sessions"
CREATE INDEX "sessions_user_idx" ON "sessions" ("user_id") WHERE (revoked_at IS NULL);
-- Create "streaming_delivery_locks" table
CREATE TABLE "streaming_delivery_locks" ("organization_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "event_type" text NOT NULL, "enqueued_until" timestamptz NULL, "running_until" timestamptz NULL, PRIMARY KEY ("organization_id", "customer_id", "event_type"), CONSTRAINT "streaming_delivery_locks_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create "streaming_destinations" table
CREATE TABLE "streaming_destinations" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "type" text NOT NULL, "active" boolean NOT NULL DEFAULT false, "event_types" text[] NOT NULL, "customer_full_usage_excluded_plan_codes" text[] NOT NULL DEFAULT '{}', "stream_arn" text NOT NULL DEFAULT '', "region" text NOT NULL DEFAULT '', "role_arn" text NOT NULL DEFAULT '', "external_id" text NOT NULL DEFAULT '', "partition_key" text NOT NULL DEFAULT 'customer_external_id', "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "streaming_destinations_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "streaming_destinations_event_types_check" CHECK ((cardinality(event_types) > 0) AND (event_types <@ ARRAY['customer_usage.refreshed.v1'::text, 'customer_full_usage.refreshed.v1'::text])), CONSTRAINT "streaming_destinations_kinesis_check" CHECK ((type <> 'kinesis'::text) OR ((stream_arn <> ''::text) AND (region <> ''::text) AND (role_arn <> ''::text))), CONSTRAINT "streaming_destinations_partition_key_check" CHECK (partition_key = 'customer_external_id'::text), CONSTRAINT "streaming_destinations_type_check" CHECK (type = 'kinesis'::text));
-- Create index "streaming_destinations_customer_full_usage_key" to table: "streaming_destinations"
CREATE UNIQUE INDEX "streaming_destinations_customer_full_usage_key" ON "streaming_destinations" ("organization_id") WHERE ('customer_full_usage.refreshed.v1'::text = ANY (event_types));
-- Create index "streaming_destinations_customer_usage_key" to table: "streaming_destinations"
CREATE UNIQUE INDEX "streaming_destinations_customer_usage_key" ON "streaming_destinations" ("organization_id") WHERE ('customer_usage.refreshed.v1'::text = ANY (event_types));
-- Create "subscription_activation_rules" table
CREATE TABLE "subscription_activation_rules" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "rule_type" text NOT NULL, "timeout_hours" integer NOT NULL, "status" text NOT NULL, "expires_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "subscription_activation_rules_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "subscription_activation_rules_rule_type_check" CHECK (rule_type = 'payment'::text), CONSTRAINT "subscription_activation_rules_status_check" CHECK (status = ANY (ARRAY['inactive'::text, 'pending'::text, 'satisfied'::text, 'not_applicable'::text, 'declined'::text, 'failed'::text, 'expired'::text])), CONSTRAINT "subscription_activation_rules_timeout_hours_check" CHECK (timeout_hours >= 0));
-- Create index "subscription_activation_rules_expires_at_idx" to table: "subscription_activation_rules"
CREATE INDEX "subscription_activation_rules_expires_at_idx" ON "subscription_activation_rules" ("organization_id", "expires_at") WHERE ((status = 'pending'::text) AND (expires_at IS NOT NULL));
-- Create index "subscription_activation_rules_subscription_idx" to table: "subscription_activation_rules"
CREATE INDEX "subscription_activation_rules_subscription_idx" ON "subscription_activation_rules" ("organization_id", "subscription_id");
-- Create "subscription_invoice_custom_sections" table
CREATE TABLE "subscription_invoice_custom_sections" ("organization_id" uuid NOT NULL, "subscription_id" uuid NOT NULL, "invoice_custom_section_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "subscription_id", "invoice_custom_section_id"), CONSTRAINT "subscription_invoice_custom_sections_section_fkey" FOREIGN KEY ("organization_id", "invoice_custom_section_id") REFERENCES "invoice_custom_sections" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "subscription_invoice_custom_sections_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "subscription_invoice_custom_sections_section_idx" to table: "subscription_invoice_custom_sections"
CREATE INDEX "subscription_invoice_custom_sections_section_idx" ON "subscription_invoice_custom_sections" ("organization_id", "invoice_custom_section_id");
-- Create "triggered_alerts" table
CREATE TABLE "triggered_alerts" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "alert_id" uuid NOT NULL, "subscription_id" uuid NULL, "wallet_id" uuid NULL, "current_value" numeric NOT NULL, "previous_value" numeric NOT NULL, "crossed_thresholds" jsonb NOT NULL, "kind" text NOT NULL DEFAULT 'triggered', "in_alarm_thresholds" jsonb NULL, "fully_resolved" boolean NULL, "resolution_reason" text NULL, "triggered_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "triggered_alerts_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "triggered_alerts_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "triggered_alerts_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "triggered_alerts_alert_idx" to table: "triggered_alerts"
CREATE INDEX "triggered_alerts_alert_idx" ON "triggered_alerts" ("organization_id", "alert_id");
-- Create index "triggered_alerts_subscription_idx" to table: "triggered_alerts"
CREATE INDEX "triggered_alerts_subscription_idx" ON "triggered_alerts" ("organization_id", "subscription_id") WHERE (subscription_id IS NOT NULL);
-- Create index "triggered_alerts_wallet_idx" to table: "triggered_alerts"
CREATE INDEX "triggered_alerts_wallet_idx" ON "triggered_alerts" ("organization_id", "wallet_id") WHERE (wallet_id IS NOT NULL);
-- Create "usage_attribution_types" table
CREATE TABLE "usage_attribution_types" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "code" text NOT NULL, "name" text NULL, "description" text NULL, "attribution_keys" text[] NOT NULL, "role" text NOT NULL, "parent_id" uuid NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "usage_attribution_types_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_attribution_types_parent_fkey" FOREIGN KEY ("organization_id", "parent_id") REFERENCES "usage_attribution_types" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_attribution_types_attribution_keys_check" CHECK ((cardinality(attribution_keys) >= 1) AND (cardinality(attribution_keys) <= 4)), CONSTRAINT "usage_attribution_types_role_check" CHECK (role = ANY (ARRAY['hierarchical'::text, 'flat'::text])));
-- Create index "usage_attribution_types_code_key" to table: "usage_attribution_types"
CREATE UNIQUE INDEX "usage_attribution_types_code_key" ON "usage_attribution_types" ("organization_id", "code") WHERE (deleted_at IS NULL);
-- Create index "usage_attribution_types_parent_idx" to table: "usage_attribution_types"
CREATE INDEX "usage_attribution_types_parent_idx" ON "usage_attribution_types" ("organization_id", "parent_id") WHERE (parent_id IS NOT NULL);
-- Create "usage_attribution_values" table
CREATE TABLE "usage_attribution_values" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "usage_attribution_type_id" uuid NOT NULL, "customer_id" uuid NOT NULL, "parent_id" uuid NULL, "value" text NOT NULL, "last_seen_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "usage_attribution_values_value_key" UNIQUE ("organization_id", "customer_id", "usage_attribution_type_id", "value"), CONSTRAINT "usage_attribution_values_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_attribution_values_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_attribution_values_parent_fkey" FOREIGN KEY ("organization_id", "parent_id") REFERENCES "usage_attribution_values" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "usage_attribution_values_type_fkey" FOREIGN KEY ("organization_id", "usage_attribution_type_id") REFERENCES "usage_attribution_types" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "usage_attribution_values_customer_seen_idx" to table: "usage_attribution_values"
CREATE INDEX "usage_attribution_values_customer_seen_idx" ON "usage_attribution_values" ("organization_id", "customer_id", "last_seen_at");
-- Create index "usage_attribution_values_type_idx" to table: "usage_attribution_values"
CREATE INDEX "usage_attribution_values_type_idx" ON "usage_attribution_values" ("organization_id", "usage_attribution_type_id");
-- Create "user_devices" table
CREATE TABLE "user_devices" ("id" uuid NOT NULL, "user_id" uuid NOT NULL, "fingerprint" text NOT NULL, "browser" text NULL, "os" text NULL, "device_type" text NULL, "last_ip_address" text NULL, "last_logged_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "user_devices_user_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "user_devices_fingerprint_check" CHECK (fingerprint <> ''::text));
-- Create index "user_devices_fingerprint_key" to table: "user_devices"
CREATE UNIQUE INDEX "user_devices_fingerprint_key" ON "user_devices" ("user_id", "fingerprint");
-- Create "wallet_billable_metrics" table
CREATE TABLE "wallet_billable_metrics" ("organization_id" uuid NOT NULL, "wallet_id" uuid NOT NULL, "billable_metric_id" uuid NOT NULL, "position" integer NOT NULL, PRIMARY KEY ("organization_id", "wallet_id", "billable_metric_id"), CONSTRAINT "wallet_billable_metrics_billable_metric_fkey" FOREIGN KEY ("organization_id", "billable_metric_id") REFERENCES "billable_metrics" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "wallet_billable_metrics_wallet_fkey" FOREIGN KEY ("organization_id", "wallet_id") REFERENCES "wallets" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "wallet_billable_metrics_billable_metric_idx" to table: "wallet_billable_metrics"
CREATE INDEX "wallet_billable_metrics_billable_metric_idx" ON "wallet_billable_metrics" ("organization_id", "billable_metric_id");
-- Create "wallet_transaction_consumptions" table
CREATE TABLE "wallet_transaction_consumptions" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "inbound_transaction_id" uuid NOT NULL, "outbound_transaction_id" uuid NOT NULL, "consumed_amount" bigint NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "wallet_transaction_consumptions_transactions_key" UNIQUE ("organization_id", "inbound_transaction_id", "outbound_transaction_id"), CONSTRAINT "wallet_transaction_consumptions_inbound_fkey" FOREIGN KEY ("organization_id", "inbound_transaction_id") REFERENCES "wallet_transactions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transaction_consumptions_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transaction_consumptions_outbound_fkey" FOREIGN KEY ("organization_id", "outbound_transaction_id") REFERENCES "wallet_transactions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "wallet_transaction_consumptions_consumed_amount_check" CHECK (consumed_amount > 0));
-- Create index "wallet_transaction_consumptions_outbound_idx" to table: "wallet_transaction_consumptions"
CREATE INDEX "wallet_transaction_consumptions_outbound_idx" ON "wallet_transaction_consumptions" ("organization_id", "outbound_transaction_id");
-- Create "webhook_endpoints" table
CREATE TABLE "webhook_endpoints" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "url" text NOT NULL, "name" text NULL, "event_types" text[] NULL, "secret" text NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "previous_secret" text NULL, "previous_secret_expires_at" timestamptz NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "webhook_endpoints_url_key" UNIQUE ("organization_id", "url"), CONSTRAINT "webhook_endpoints_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "webhook_endpoints_event_types_check" CHECK ((event_types <@ ARRAY['alert.resolved'::text, 'alert.triggered'::text, 'billable_metric.created'::text, 'billable_metric.updated'::text, 'billable_metric.deleted'::text, 'coupon.created'::text, 'coupon.updated'::text, 'coupon.deleted'::text, 'coupon.terminated'::text, 'add_on.created'::text, 'add_on.updated'::text, 'add_on.deleted'::text, 'plan.created'::text, 'plan.updated'::text, 'plan.deleted'::text, 'feature.created'::text, 'feature.updated'::text, 'feature.deleted'::text, 'customer.created'::text, 'customer.updated'::text, 'customer.vies_check'::text, 'customer.accounting_provider_created'::text, 'customer.accounting_provider_error'::text, 'customer.crm_provider_created'::text, 'customer.crm_provider_error'::text, 'customer.payment_provider_created'::text, 'customer.payment_provider_error'::text, 'customer.checkout_url_generated'::text, 'customer.tax_provider_error'::text, 'subscription.started'::text, 'subscription.incomplete'::text, 'subscription.updated'::text, 'subscription.trial_ended'::text, 'subscription.termination_alert'::text, 'subscription.terminated'::text, 'subscription.canceled'::text, 'subscription.usage_threshold_reached'::text, 'events.errors'::text, 'fee.created'::text, 'fee.tax_provider_error'::text, 'invoice.created'::text, 'invoice.drafted'::text, 'invoice.one_off_created'::text, 'invoice.paid_credit_added'::text, 'invoice.generated'::text, 'invoice.ready_to_finalize'::text, 'invoice.voided'::text, 'invoice.deleted'::text, 'invoice.payment_status_updated'::text, 'invoice.payment_overdue'::text, 'invoice.payment_failure'::text, 'invoice.payment_dispute_lost'::text, 'invoice.resynced'::text, 'credit_note.created'::text, 'credit_note.generated'::text, 'credit_note.refund_failure'::text, 'payment.succeeded'::text, 'payment.requires_action'::text, 'payment_provider.error'::text, 'payment_receipt.created'::text, 'payment_receipt.generated'::text, 'payment_request.created'::text, 'payment_request.payment_status_updated'::text, 'payment_request.payment_failure'::text, 'wallet.created'::text, 'wallet.updated'::text, 'wallet.terminated'::text, 'wallet.depleted_ongoing_balance'::text, 'wallet_transaction.created'::text, 'wallet_transaction.updated'::text, 'wallet_transaction.payment_failure'::text, 'dunning_campaign.finished'::text, 'integration.provider_error'::text, 'quote.created'::text, 'quote.approved'::text, 'quote.voided'::text, 'order_form.created'::text, 'order_form.signed'::text, 'order_form.expired'::text, 'order_form.voided'::text, 'order.created'::text, 'order.executed'::text, 'product_category.created'::text, 'product_category.updated'::text, 'product_category.deleted'::text, 'product.created'::text, 'product.updated'::text, 'product.deleted'::text, 'product_filter.created'::text, 'product_filter.updated'::text, 'product_filter.deleted'::text, 'rate_card.created'::text, 'rate_card.updated'::text, 'rate_card.deleted'::text, 'rate_card_rate.created'::text, 'rate_card_rate.updated'::text, 'rate_card_rate.deleted'::text, 'plan_rate_card.created'::text, 'plan_rate_card.updated'::text, 'plan_rate_card.deleted'::text, 'contract_rate_card.created'::text, 'contract_rate_card.updated'::text, 'contract_rate_card.deleted'::text, 'contract.created'::text, 'contract.updated'::text, 'contract.started'::text, 'contract.terminated'::text, 'contract.canceled'::text])), CONSTRAINT "webhook_endpoints_previous_secret_check" CHECK ((previous_secret IS NULL) = (previous_secret_expires_at IS NULL)));
-- Create "webhook_deliveries" table
CREATE TABLE "webhook_deliveries" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "webhook_endpoint_id" uuid NOT NULL, "event_id" uuid NOT NULL, "event_type" text NOT NULL, "object_type" text NOT NULL, "object_id" uuid NOT NULL, "payload" json NOT NULL, "status" text NOT NULL, "attempts" integer NOT NULL DEFAULT 0, "last_attempt_at" timestamptz NULL, "next_attempt_at" timestamptz NULL, "http_status" integer NULL, "response" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "webhook_deliveries_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "webhook_deliveries_webhook_endpoint_fkey" FOREIGN KEY ("organization_id", "webhook_endpoint_id") REFERENCES "webhook_endpoints" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "webhook_deliveries_attempts_check" CHECK (attempts >= 0), CONSTRAINT "webhook_deliveries_event_type_check" CHECK (event_type = ANY (ARRAY['alert.resolved'::text, 'alert.triggered'::text, 'billable_metric.created'::text, 'billable_metric.updated'::text, 'billable_metric.deleted'::text, 'coupon.created'::text, 'coupon.updated'::text, 'coupon.deleted'::text, 'coupon.terminated'::text, 'add_on.created'::text, 'add_on.updated'::text, 'add_on.deleted'::text, 'plan.created'::text, 'plan.updated'::text, 'plan.deleted'::text, 'feature.created'::text, 'feature.updated'::text, 'feature.deleted'::text, 'customer.created'::text, 'customer.updated'::text, 'customer.vies_check'::text, 'customer.accounting_provider_created'::text, 'customer.accounting_provider_error'::text, 'customer.crm_provider_created'::text, 'customer.crm_provider_error'::text, 'customer.payment_provider_created'::text, 'customer.payment_provider_error'::text, 'customer.checkout_url_generated'::text, 'customer.tax_provider_error'::text, 'subscription.started'::text, 'subscription.incomplete'::text, 'subscription.updated'::text, 'subscription.trial_ended'::text, 'subscription.termination_alert'::text, 'subscription.terminated'::text, 'subscription.canceled'::text, 'subscription.usage_threshold_reached'::text, 'events.errors'::text, 'fee.created'::text, 'fee.tax_provider_error'::text, 'invoice.created'::text, 'invoice.drafted'::text, 'invoice.one_off_created'::text, 'invoice.paid_credit_added'::text, 'invoice.generated'::text, 'invoice.ready_to_finalize'::text, 'invoice.voided'::text, 'invoice.deleted'::text, 'invoice.payment_status_updated'::text, 'invoice.payment_overdue'::text, 'invoice.payment_failure'::text, 'invoice.payment_dispute_lost'::text, 'invoice.resynced'::text, 'credit_note.created'::text, 'credit_note.generated'::text, 'credit_note.refund_failure'::text, 'payment.succeeded'::text, 'payment.requires_action'::text, 'payment_provider.error'::text, 'payment_receipt.created'::text, 'payment_receipt.generated'::text, 'payment_request.created'::text, 'payment_request.payment_status_updated'::text, 'payment_request.payment_failure'::text, 'wallet.created'::text, 'wallet.updated'::text, 'wallet.terminated'::text, 'wallet.depleted_ongoing_balance'::text, 'wallet_transaction.created'::text, 'wallet_transaction.updated'::text, 'wallet_transaction.payment_failure'::text, 'dunning_campaign.finished'::text, 'integration.provider_error'::text, 'quote.created'::text, 'quote.approved'::text, 'quote.voided'::text, 'order_form.created'::text, 'order_form.signed'::text, 'order_form.expired'::text, 'order_form.voided'::text, 'order.created'::text, 'order.executed'::text, 'product_category.created'::text, 'product_category.updated'::text, 'product_category.deleted'::text, 'product.created'::text, 'product.updated'::text, 'product.deleted'::text, 'product_filter.created'::text, 'product_filter.updated'::text, 'product_filter.deleted'::text, 'rate_card.created'::text, 'rate_card.updated'::text, 'rate_card.deleted'::text, 'rate_card_rate.created'::text, 'rate_card_rate.updated'::text, 'rate_card_rate.deleted'::text, 'plan_rate_card.created'::text, 'plan_rate_card.updated'::text, 'plan_rate_card.deleted'::text, 'contract_rate_card.created'::text, 'contract_rate_card.updated'::text, 'contract_rate_card.deleted'::text, 'contract.created'::text, 'contract.updated'::text, 'contract.started'::text, 'contract.terminated'::text, 'contract.canceled'::text])), CONSTRAINT "webhook_deliveries_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'retrying'::text, 'succeeded'::text, 'failed'::text])));
-- Create index "webhook_deliveries_due_idx" to table: "webhook_deliveries"
CREATE INDEX "webhook_deliveries_due_idx" ON "webhook_deliveries" ("next_attempt_at") WHERE ((status = ANY (ARRAY['pending'::text, 'retrying'::text])) AND (next_attempt_at IS NOT NULL));
-- Create index "webhook_deliveries_endpoint_idx" to table: "webhook_deliveries"
CREATE INDEX "webhook_deliveries_endpoint_idx" ON "webhook_deliveries" ("organization_id", "webhook_endpoint_id", "id");
-- Create index "webhook_deliveries_updated_at_idx" to table: "webhook_deliveries"
CREATE INDEX "webhook_deliveries_updated_at_idx" ON "webhook_deliveries" ("organization_id", "updated_at") INCLUDE ("id");
-- Create "x402_settlements" table
CREATE TABLE "x402_settlements" ("organization_id" uuid NOT NULL, "id" uuid NOT NULL, "x402_connection_id" uuid NOT NULL, "customer_id" uuid NULL, "subscription_id" uuid NULL, "wallet_transaction_id" uuid NULL, "payment_id" uuid NULL, "invoice_id" uuid NULL, "kind" text NOT NULL, "status" text NOT NULL DEFAULT 'pending', "settled_by" text NOT NULL DEFAULT 'tanvo', "network" text NOT NULL, "asset" text NOT NULL, "payer_address" text NOT NULL, "payee_address" text NOT NULL, "settled_amount_atomic" numeric(38) NOT NULL, "settled_amount_cents" bigint NOT NULL, "transaction_hash" text NULL, "reconcile_after" timestamptz NULL, "payment_digest" text NOT NULL, "request_key_digest" text NULL, "purchase_settings" jsonb NULL, "payload" jsonb NOT NULL DEFAULT '{}', "error_reason" text NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "id"), CONSTRAINT "x402_settlements_connection_fkey" FOREIGN KEY ("organization_id", "x402_connection_id") REFERENCES "x402_connections" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_customer_fkey" FOREIGN KEY ("organization_id", "customer_id") REFERENCES "customers" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_invoice_fkey" FOREIGN KEY ("organization_id", "invoice_id") REFERENCES "invoices" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_payment_fkey" FOREIGN KEY ("organization_id", "payment_id") REFERENCES "payments" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_subscription_fkey" FOREIGN KEY ("organization_id", "subscription_id") REFERENCES "subscriptions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_wallet_transaction_fkey" FOREIGN KEY ("organization_id", "wallet_transaction_id") REFERENCES "wallet_transactions" ("organization_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "x402_settlements_amount_positive_check" CHECK (settled_amount_atomic > (0)::numeric), CONSTRAINT "x402_settlements_credit_purchase_has_settings_check" CHECK ((kind <> 'credit_purchase'::text) OR (purchase_settings IS NOT NULL)), CONSTRAINT "x402_settlements_granted_has_subscription_check" CHECK ((wallet_transaction_id IS NULL) OR (subscription_id IS NOT NULL)), CONSTRAINT "x402_settlements_invoice_payment_has_invoice_check" CHECK ((kind <> 'invoice_payment'::text) OR (invoice_id IS NOT NULL)), CONSTRAINT "x402_settlements_invoice_payment_no_request_key_check" CHECK ((kind <> 'invoice_payment'::text) OR (request_key_digest IS NULL)), CONSTRAINT "x402_settlements_kind_check" CHECK (kind = ANY (ARRAY['credit_purchase'::text, 'invoice_payment'::text])), CONSTRAINT "x402_settlements_merchant_settled_credit_purchase_check" CHECK ((settled_by = 'tanvo'::text) OR ((kind = 'credit_purchase'::text) AND (status = 'settled'::text))), CONSTRAINT "x402_settlements_payload_check" CHECK (jsonb_typeof(payload) = 'object'::text), CONSTRAINT "x402_settlements_pending_has_reconcile_after_check" CHECK ((status <> 'pending'::text) OR (reconcile_after IS NOT NULL)), CONSTRAINT "x402_settlements_purchase_settings_check" CHECK ((purchase_settings IS NULL) OR (jsonb_typeof(purchase_settings) = 'object'::text)), CONSTRAINT "x402_settlements_request_key_digest_check" CHECK (request_key_digest ~ '^[0-9a-f]{64}$'::text), CONSTRAINT "x402_settlements_settled_by_check" CHECK (settled_by = ANY (ARRAY['tanvo'::text, 'merchant'::text])), CONSTRAINT "x402_settlements_settled_has_hash_check" CHECK ((status <> 'settled'::text) OR (transaction_hash IS NOT NULL)), CONSTRAINT "x402_settlements_status_check" CHECK (status = ANY (ARRAY['pending'::text, 'settled'::text, 'failed'::text])));
-- Create index "x402_settlements_connection_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_connection_idx" ON "x402_settlements" ("organization_id", "x402_connection_id");
-- Create index "x402_settlements_customer_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_customer_idx" ON "x402_settlements" ("organization_id", "customer_id") WHERE (customer_id IS NOT NULL);
-- Create index "x402_settlements_invoice_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_invoice_idx" ON "x402_settlements" ("organization_id", "invoice_id") WHERE (invoice_id IS NOT NULL);
-- Create index "x402_settlements_payment_digest_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_payment_digest_key" ON "x402_settlements" ("payment_digest") WHERE (status = ANY (ARRAY['pending'::text, 'settled'::text]));
-- Create index "x402_settlements_payment_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_payment_key" ON "x402_settlements" ("organization_id", "payment_id") WHERE (payment_id IS NOT NULL);
-- Create index "x402_settlements_pending_credit_purchase_payer_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_pending_credit_purchase_payer_key" ON "x402_settlements" ("organization_id", "payer_address") WHERE ((kind = 'credit_purchase'::text) AND (status = 'pending'::text));
-- Create index "x402_settlements_pending_invoice_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_pending_invoice_key" ON "x402_settlements" ("organization_id", "invoice_id") WHERE (status = 'pending'::text);
-- Create index "x402_settlements_pending_reconcile_after_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_pending_reconcile_after_idx" ON "x402_settlements" ("organization_id", "reconcile_after") WHERE (status = 'pending'::text);
-- Create index "x402_settlements_reconcile_due_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_reconcile_due_idx" ON "x402_settlements" ("reconcile_after") WHERE (status = 'pending'::text);
-- Create index "x402_settlements_transaction_hash_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_transaction_hash_key" ON "x402_settlements" ("network", "transaction_hash") WHERE (transaction_hash IS NOT NULL);
-- Create index "x402_settlements_ungranted_idx" to table: "x402_settlements"
CREATE INDEX "x402_settlements_ungranted_idx" ON "x402_settlements" ("organization_id", "updated_at") WHERE ((kind = 'credit_purchase'::text) AND (status = 'settled'::text) AND (wallet_transaction_id IS NULL));
-- Create index "x402_settlements_wallet_transaction_key" to table: "x402_settlements"
CREATE UNIQUE INDEX "x402_settlements_wallet_transaction_key" ON "x402_settlements" ("organization_id", "wallet_transaction_id") WHERE (wallet_transaction_id IS NOT NULL);
-- Create "x402_sign_in_nonces" table
CREATE TABLE "x402_sign_in_nonces" ("organization_id" uuid NOT NULL, "agent_address" text NOT NULL, "nonce" text NOT NULL, "created_at" timestamptz NOT NULL, PRIMARY KEY ("organization_id", "agent_address", "nonce"), CONSTRAINT "x402_sign_in_nonces_organization_fkey" FOREIGN KEY ("organization_id") REFERENCES "organizations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "x402_sign_in_nonces_created_at_idx" to table: "x402_sign_in_nonces"
CREATE INDEX "x402_sign_in_nonces_created_at_idx" ON "x402_sign_in_nonces" ("organization_id", "created_at");
-- Enable row-level security on table "activity_logs"
ALTER TABLE activity_logs ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "add_on_taxes"
ALTER TABLE add_on_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "add_ons"
ALTER TABLE add_ons ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "adjusted_fees"
ALTER TABLE adjusted_fees ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "alert_thresholds"
ALTER TABLE alert_thresholds ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "alerts"
ALTER TABLE alerts ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "api_key_uses"
ALTER TABLE api_key_uses ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "api_keys"
ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "api_logs"
ALTER TABLE api_logs ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "applied_coupons"
ALTER TABLE applied_coupons ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "applied_invoice_custom_sections"
ALTER TABLE applied_invoice_custom_sections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "applied_usage_thresholds"
ALTER TABLE applied_usage_thresholds ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billable_metric_filters"
ALTER TABLE billable_metric_filters ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billable_metrics"
ALTER TABLE billable_metrics ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billing_entities"
ALTER TABLE billing_entities ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billing_entity_invoice_custom_sections"
ALTER TABLE billing_entity_invoice_custom_sections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billing_entity_taxes"
ALTER TABLE billing_entity_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billing_object_connections"
ALTER TABLE billing_object_connections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "billing_segments"
ALTER TABLE billing_segments ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "cached_aggregations"
ALTER TABLE cached_aggregations ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "charge_filters"
ALTER TABLE charge_filters ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "charge_taxes"
ALTER TABLE charge_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "charges"
ALTER TABLE charges ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "commitment_taxes"
ALTER TABLE commitment_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "commitments"
ALTER TABLE commitments ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "counters"
ALTER TABLE counters ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "coupon_billable_metrics"
ALTER TABLE coupon_billable_metrics ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "coupon_plans"
ALTER TABLE coupon_plans ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "coupons"
ALTER TABLE coupons ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "credit_note_applied_taxes"
ALTER TABLE credit_note_applied_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "credit_note_error_details"
ALTER TABLE credit_note_error_details ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "credit_note_items"
ALTER TABLE credit_note_items ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "credit_notes"
ALTER TABLE credit_notes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "customer_error_details"
ALTER TABLE customer_error_details ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "customer_invoice_custom_sections"
ALTER TABLE customer_invoice_custom_sections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "customer_taxes"
ALTER TABLE customer_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "customers"
ALTER TABLE customers ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "daily_usages"
ALTER TABLE daily_usages ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "data_export_parts"
ALTER TABLE data_export_parts ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "data_exports"
ALTER TABLE data_exports ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "domain_events"
ALTER TABLE domain_events ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "dunning_campaign_thresholds"
ALTER TABLE dunning_campaign_thresholds ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "dunning_campaigns"
ALTER TABLE dunning_campaigns ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "entitlement_removals"
ALTER TABLE entitlement_removals ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "entitlements"
ALTER TABLE entitlements ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "events"
ALTER TABLE events ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "feature_privileges"
ALTER TABLE feature_privileges ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "features"
ALTER TABLE features ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "fees"
ALTER TABLE fees ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "fixed_charge_events"
ALTER TABLE fixed_charge_events ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "fixed_charge_taxes"
ALTER TABLE fixed_charge_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "fixed_charge_units_overrides"
ALTER TABLE fixed_charge_units_overrides ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "fixed_charges"
ALTER TABLE fixed_charges ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "idempotency_keys"
ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "inbound_webhooks"
ALTER TABLE inbound_webhooks ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integration_collection_mappings"
ALTER TABLE integration_collection_mappings ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integration_customers"
ALTER TABLE integration_customers ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integration_items"
ALTER TABLE integration_items ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integration_mappings"
ALTER TABLE integration_mappings ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integration_resources"
ALTER TABLE integration_resources ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "integrations"
ALTER TABLE integrations ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invites"
ALTER TABLE invites ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_applied_taxes"
ALTER TABLE invoice_applied_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_credits"
ALTER TABLE invoice_credits ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_custom_sections"
ALTER TABLE invoice_custom_sections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_error_details"
ALTER TABLE invoice_error_details ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_settlements"
ALTER TABLE invoice_settlements ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_steps"
ALTER TABLE invoice_steps ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoice_subscriptions"
ALTER TABLE invoice_subscriptions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "invoices"
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "lifetime_usages"
ALTER TABLE lifetime_usages ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "membership_roles"
ALTER TABLE membership_roles ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "memberships"
ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "order_forms"
ALTER TABLE order_forms ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "orders"
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "organizations"
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_intents"
ALTER TABLE payment_intents ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_methods"
ALTER TABLE payment_methods ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_provider_customers"
ALTER TABLE payment_provider_customers ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_receipts"
ALTER TABLE payment_receipts ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_request_invoices"
ALTER TABLE payment_request_invoices ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payment_requests"
ALTER TABLE payment_requests ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "payments"
ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "pending_vies_checks"
ALTER TABLE pending_vies_checks ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "plan_rate_cards"
ALTER TABLE plan_rate_cards ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "plan_taxes"
ALTER TABLE plan_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "plans"
ALTER TABLE plans ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "pricing_units"
ALTER TABLE pricing_units ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "product_categories"
ALTER TABLE product_categories ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "product_filter_values"
ALTER TABLE product_filter_values ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "product_filters"
ALTER TABLE product_filters ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "products"
ALTER TABLE products ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "quote_owners"
ALTER TABLE quote_owners ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "quote_versions"
ALTER TABLE quote_versions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "quotes"
ALTER TABLE quotes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "rate_card_rates"
ALTER TABLE rate_card_rates ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "rate_card_taxes"
ALTER TABLE rate_card_taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "rate_cards"
ALTER TABLE rate_cards ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "rate_phases"
ALTER TABLE rate_phases ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "record_deletions"
ALTER TABLE record_deletions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "recurring_transaction_rules"
ALTER TABLE recurring_transaction_rules ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "refunds"
ALTER TABLE refunds ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "roles"
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "security_logs"
ALTER TABLE security_logs ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "streaming_delivery_locks"
ALTER TABLE streaming_delivery_locks ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "streaming_destinations"
ALTER TABLE streaming_destinations ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "subscription_activation_rules"
ALTER TABLE subscription_activation_rules ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "subscription_invoice_custom_sections"
ALTER TABLE subscription_invoice_custom_sections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "subscription_rate_cards"
ALTER TABLE subscription_rate_cards ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "subscription_rate_phases"
ALTER TABLE subscription_rate_phases ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "subscriptions"
ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "taxes"
ALTER TABLE taxes ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "triggered_alerts"
ALTER TABLE triggered_alerts ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "usage_attribution_types"
ALTER TABLE usage_attribution_types ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "usage_attribution_values"
ALTER TABLE usage_attribution_values ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "usage_thresholds"
ALTER TABLE usage_thresholds ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "wallet_billable_metrics"
ALTER TABLE wallet_billable_metrics ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "wallet_transaction_consumptions"
ALTER TABLE wallet_transaction_consumptions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "wallet_transactions"
ALTER TABLE wallet_transactions ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "wallets"
ALTER TABLE wallets ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "webhook_deliveries"
ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "webhook_endpoints"
ALTER TABLE webhook_endpoints ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "x402_connections"
ALTER TABLE x402_connections ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "x402_settlements"
ALTER TABLE x402_settlements ENABLE ROW LEVEL SECURITY;
-- Enable row-level security on table "x402_sign_in_nonces"
ALTER TABLE x402_sign_in_nonces ENABLE ROW LEVEL SECURITY;
-- Create policy "tenant_isolation" on table "activity_logs"
CREATE POLICY tenant_isolation ON activity_logs AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "add_on_taxes"
CREATE POLICY tenant_isolation ON add_on_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "add_ons"
CREATE POLICY tenant_isolation ON add_ons AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "adjusted_fees"
CREATE POLICY tenant_isolation ON adjusted_fees AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "alert_thresholds"
CREATE POLICY tenant_isolation ON alert_thresholds AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "alerts"
CREATE POLICY tenant_isolation ON alerts AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "api_key_uses"
CREATE POLICY tenant_isolation ON api_key_uses AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "api_keys"
CREATE POLICY tenant_isolation ON api_keys AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "api_logs"
CREATE POLICY tenant_isolation ON api_logs AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "applied_coupons"
CREATE POLICY tenant_isolation ON applied_coupons AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "applied_invoice_custom_sections"
CREATE POLICY tenant_isolation ON applied_invoice_custom_sections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "applied_usage_thresholds"
CREATE POLICY tenant_isolation ON applied_usage_thresholds AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billable_metric_filters"
CREATE POLICY tenant_isolation ON billable_metric_filters AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billable_metrics"
CREATE POLICY tenant_isolation ON billable_metrics AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billing_entities"
CREATE POLICY tenant_isolation ON billing_entities AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billing_entity_invoice_custom_sections"
CREATE POLICY tenant_isolation ON billing_entity_invoice_custom_sections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billing_entity_taxes"
CREATE POLICY tenant_isolation ON billing_entity_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billing_object_connections"
CREATE POLICY tenant_isolation ON billing_object_connections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "billing_segments"
CREATE POLICY tenant_isolation ON billing_segments AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "cached_aggregations"
CREATE POLICY tenant_isolation ON cached_aggregations AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "charge_filters"
CREATE POLICY tenant_isolation ON charge_filters AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "charge_taxes"
CREATE POLICY tenant_isolation ON charge_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "charges"
CREATE POLICY tenant_isolation ON charges AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "commitment_taxes"
CREATE POLICY tenant_isolation ON commitment_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "commitments"
CREATE POLICY tenant_isolation ON commitments AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "counters"
CREATE POLICY tenant_isolation ON counters AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "coupon_billable_metrics"
CREATE POLICY tenant_isolation ON coupon_billable_metrics AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "coupon_plans"
CREATE POLICY tenant_isolation ON coupon_plans AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "coupons"
CREATE POLICY tenant_isolation ON coupons AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "credit_note_applied_taxes"
CREATE POLICY tenant_isolation ON credit_note_applied_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "credit_note_error_details"
CREATE POLICY tenant_isolation ON credit_note_error_details AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "credit_note_items"
CREATE POLICY tenant_isolation ON credit_note_items AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "credit_notes"
CREATE POLICY tenant_isolation ON credit_notes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "customer_error_details"
CREATE POLICY tenant_isolation ON customer_error_details AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "customer_invoice_custom_sections"
CREATE POLICY tenant_isolation ON customer_invoice_custom_sections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "customer_taxes"
CREATE POLICY tenant_isolation ON customer_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "customers"
CREATE POLICY tenant_isolation ON customers AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "daily_usages"
CREATE POLICY tenant_isolation ON daily_usages AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "data_export_parts"
CREATE POLICY tenant_isolation ON data_export_parts AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "data_exports"
CREATE POLICY tenant_isolation ON data_exports AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "domain_events"
CREATE POLICY tenant_isolation ON domain_events AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "dunning_campaign_thresholds"
CREATE POLICY tenant_isolation ON dunning_campaign_thresholds AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "dunning_campaigns"
CREATE POLICY tenant_isolation ON dunning_campaigns AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "entitlement_removals"
CREATE POLICY tenant_isolation ON entitlement_removals AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "entitlements"
CREATE POLICY tenant_isolation ON entitlements AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "events"
CREATE POLICY tenant_isolation ON events AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "feature_privileges"
CREATE POLICY tenant_isolation ON feature_privileges AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "features"
CREATE POLICY tenant_isolation ON features AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "fees"
CREATE POLICY tenant_isolation ON fees AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "fixed_charge_events"
CREATE POLICY tenant_isolation ON fixed_charge_events AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "fixed_charge_taxes"
CREATE POLICY tenant_isolation ON fixed_charge_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "fixed_charge_units_overrides"
CREATE POLICY tenant_isolation ON fixed_charge_units_overrides AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "fixed_charges"
CREATE POLICY tenant_isolation ON fixed_charges AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "idempotency_keys"
CREATE POLICY tenant_isolation ON idempotency_keys AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "inbound_webhooks"
CREATE POLICY tenant_isolation ON inbound_webhooks AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integration_collection_mappings"
CREATE POLICY tenant_isolation ON integration_collection_mappings AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integration_customers"
CREATE POLICY tenant_isolation ON integration_customers AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integration_items"
CREATE POLICY tenant_isolation ON integration_items AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integration_mappings"
CREATE POLICY tenant_isolation ON integration_mappings AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integration_resources"
CREATE POLICY tenant_isolation ON integration_resources AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "integrations"
CREATE POLICY tenant_isolation ON integrations AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invites"
CREATE POLICY tenant_isolation ON invites AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_applied_taxes"
CREATE POLICY tenant_isolation ON invoice_applied_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_credits"
CREATE POLICY tenant_isolation ON invoice_credits AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_custom_sections"
CREATE POLICY tenant_isolation ON invoice_custom_sections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_error_details"
CREATE POLICY tenant_isolation ON invoice_error_details AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_settlements"
CREATE POLICY tenant_isolation ON invoice_settlements AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_steps"
CREATE POLICY tenant_isolation ON invoice_steps AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoice_subscriptions"
CREATE POLICY tenant_isolation ON invoice_subscriptions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "invoices"
CREATE POLICY tenant_isolation ON invoices AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "lifetime_usages"
CREATE POLICY tenant_isolation ON lifetime_usages AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "membership_roles"
CREATE POLICY tenant_isolation ON membership_roles AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "memberships"
CREATE POLICY tenant_isolation ON memberships AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "order_forms"
CREATE POLICY tenant_isolation ON order_forms AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "orders"
CREATE POLICY tenant_isolation ON orders AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "organizations"
CREATE POLICY tenant_isolation ON organizations AS PERMISSIVE FOR ALL TO public USING (((id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_intents"
CREATE POLICY tenant_isolation ON payment_intents AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_methods"
CREATE POLICY tenant_isolation ON payment_methods AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_provider_customers"
CREATE POLICY tenant_isolation ON payment_provider_customers AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_receipts"
CREATE POLICY tenant_isolation ON payment_receipts AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_request_invoices"
CREATE POLICY tenant_isolation ON payment_request_invoices AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payment_requests"
CREATE POLICY tenant_isolation ON payment_requests AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "payments"
CREATE POLICY tenant_isolation ON payments AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "pending_vies_checks"
CREATE POLICY tenant_isolation ON pending_vies_checks AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "plan_rate_cards"
CREATE POLICY tenant_isolation ON plan_rate_cards AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "plan_taxes"
CREATE POLICY tenant_isolation ON plan_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "plans"
CREATE POLICY tenant_isolation ON plans AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "pricing_units"
CREATE POLICY tenant_isolation ON pricing_units AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "product_categories"
CREATE POLICY tenant_isolation ON product_categories AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "product_filter_values"
CREATE POLICY tenant_isolation ON product_filter_values AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "product_filters"
CREATE POLICY tenant_isolation ON product_filters AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "products"
CREATE POLICY tenant_isolation ON products AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "quote_owners"
CREATE POLICY tenant_isolation ON quote_owners AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "quote_versions"
CREATE POLICY tenant_isolation ON quote_versions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "quotes"
CREATE POLICY tenant_isolation ON quotes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "rate_card_rates"
CREATE POLICY tenant_isolation ON rate_card_rates AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "rate_card_taxes"
CREATE POLICY tenant_isolation ON rate_card_taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "rate_cards"
CREATE POLICY tenant_isolation ON rate_cards AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "rate_phases"
CREATE POLICY tenant_isolation ON rate_phases AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "record_deletions"
CREATE POLICY tenant_isolation ON record_deletions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "recurring_transaction_rules"
CREATE POLICY tenant_isolation ON recurring_transaction_rules AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "refunds"
CREATE POLICY tenant_isolation ON refunds AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "roles"
CREATE POLICY tenant_isolation ON roles AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "security_logs"
CREATE POLICY tenant_isolation ON security_logs AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "streaming_delivery_locks"
CREATE POLICY tenant_isolation ON streaming_delivery_locks AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "streaming_destinations"
CREATE POLICY tenant_isolation ON streaming_destinations AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "subscription_activation_rules"
CREATE POLICY tenant_isolation ON subscription_activation_rules AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "subscription_invoice_custom_sections"
CREATE POLICY tenant_isolation ON subscription_invoice_custom_sections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "subscription_rate_cards"
CREATE POLICY tenant_isolation ON subscription_rate_cards AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "subscription_rate_phases"
CREATE POLICY tenant_isolation ON subscription_rate_phases AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "subscriptions"
CREATE POLICY tenant_isolation ON subscriptions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "taxes"
CREATE POLICY tenant_isolation ON taxes AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "triggered_alerts"
CREATE POLICY tenant_isolation ON triggered_alerts AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "usage_attribution_types"
CREATE POLICY tenant_isolation ON usage_attribution_types AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "usage_attribution_values"
CREATE POLICY tenant_isolation ON usage_attribution_values AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "usage_thresholds"
CREATE POLICY tenant_isolation ON usage_thresholds AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "wallet_billable_metrics"
CREATE POLICY tenant_isolation ON wallet_billable_metrics AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "wallet_transaction_consumptions"
CREATE POLICY tenant_isolation ON wallet_transaction_consumptions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "wallet_transactions"
CREATE POLICY tenant_isolation ON wallet_transactions AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "wallets"
CREATE POLICY tenant_isolation ON wallets AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "webhook_deliveries"
CREATE POLICY tenant_isolation ON webhook_deliveries AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "webhook_endpoints"
CREATE POLICY tenant_isolation ON webhook_endpoints AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "x402_connections"
CREATE POLICY tenant_isolation ON x402_connections AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "x402_settlements"
CREATE POLICY tenant_isolation ON x402_settlements AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create policy "tenant_isolation" on table "x402_sign_in_nonces"
CREATE POLICY tenant_isolation ON x402_sign_in_nonces AS PERMISSIVE FOR ALL TO public USING (((organization_id = (NULLIF(NULLIF(current_setting('tanvo.organization_id'::text, true), ''::text), '*'::text))::uuid) OR (current_setting('tanvo.organization_id'::text, true) = '*'::text)));
-- Create view "exports_alert_thresholds"
CREATE VIEW exports_alert_thresholds WITH (security_invoker=true) AS
SELECT th.organization_id,
    th.id,
    th.alert_id,
    th.code,
    th.value,
    th.recurring,
    th.notify_on,
    a.created_at,
    a.updated_at
   FROM (alert_thresholds th
     JOIN alerts a ON (((a.organization_id = th.organization_id) AND (a.id = th.alert_id))));
-- Create view "exports_applied_coupons"
CREATE VIEW exports_applied_coupons WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    coupon_id,
    customer_id,
    status,
    amount,
    remaining_amount,
    amount_currency,
    percentage_rate,
    frequency,
    frequency_duration,
    frequency_duration_remaining,
    ( SELECT json_agg(json_build_object('id', cr.id, 'invoice_id', cr.invoice_id, 'amount', cr.amount, 'currency', cr.currency, 'before_taxes', cr.before_taxes) ORDER BY cr.created_at, cr.id) AS json_agg
           FROM invoice_credits cr
          WHERE ((cr.organization_id = ac.organization_id) AND (cr.applied_coupon_id = ac.id))) AS credits,
    created_at,
    updated_at,
    terminated_at
   FROM applied_coupons ac;
-- Create view "exports_billable_metrics"
CREATE VIEW exports_billable_metrics WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    description,
    aggregation_type,
    field_name,
    weighted_interval,
    recurring,
    expression,
    rounding_function,
    rounding_precision,
    COALESCE(( SELECT json_agg(json_build_object('key', f.key, 'values', f.filter_values) ORDER BY f."position") AS json_agg
           FROM billable_metric_filters f
          WHERE ((f.organization_id = bm.organization_id) AND (f.billable_metric_id = bm.id) AND (f.deleted_at IS NULL))), '[]'::json) AS filters,
    created_at,
    updated_at
   FROM billable_metrics bm
  WHERE (deleted_at IS NULL);
-- Create view "exports_billing_entities"
CREATE VIEW exports_billing_entities WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    legal_name,
    legal_number,
    tax_id,
    email,
    address_line1,
    address_line2,
    address_city,
    address_state,
    address_zipcode,
    address_country,
    timezone,
    default_currency,
    is_default,
    created_at,
    updated_at,
    archived_at
   FROM billing_entities be;
-- Create view "exports_charges"
CREATE VIEW exports_charges WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    plan_id,
    parent_id,
    billable_metric_id,
    code,
    invoice_display_name,
    charge_model,
    properties,
    pay_in_advance,
    invoiceable,
    regroup_paid_fees,
    prorated,
    min_amount,
    applied_pricing_unit_id,
    conversion_rate,
    ( SELECT json_agg(json_build_object('id', cf.id, 'code', cf.code, 'invoice_display_name', cf.invoice_display_name, 'properties', cf.properties, 'values', cf.filter_values, 'deleted_at', cf.deleted_at) ORDER BY cf."position") AS json_agg
           FROM charge_filters cf
          WHERE ((cf.organization_id = c.organization_id) AND (cf.charge_id = c.id))) AS filters,
    created_at,
    updated_at,
    deleted_at
   FROM charges c;
-- Create view "exports_coupons"
CREATE VIEW exports_coupons WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    description,
    coupon_type,
    amount,
    amount_currency,
    percentage_rate,
    frequency,
    frequency_duration,
    reusable,
    (EXISTS ( SELECT 1
           FROM coupon_plans t
          WHERE ((t.organization_id = cp.organization_id) AND (t.coupon_id = cp.id)))) AS limited_plans,
    (EXISTS ( SELECT 1
           FROM coupon_billable_metrics t
          WHERE ((t.organization_id = cp.organization_id) AND (t.coupon_id = cp.id)))) AS limited_billable_metrics,
    to_json(ARRAY( SELECT t.plan_id
           FROM coupon_plans t
          WHERE ((t.organization_id = cp.organization_id) AND (t.coupon_id = cp.id))
          ORDER BY t."position")) AS plan_ids,
    to_json(ARRAY( SELECT t.billable_metric_id
           FROM coupon_billable_metrics t
          WHERE ((t.organization_id = cp.organization_id) AND (t.coupon_id = cp.id))
          ORDER BY t."position")) AS billable_metric_ids,
    expiration,
    expiration_at,
    status,
    created_at,
    updated_at,
    terminated_at,
    deleted_at
   FROM coupons cp;
-- Create view "exports_credit_note_applied_taxes"
CREATE VIEW exports_credit_note_applied_taxes WITH (security_invoker=true) AS
SELECT t.organization_id,
    t.id,
    t.credit_note_id,
    t.tax_id,
    t.tax_code,
    t.tax_name,
    t.tax_description,
    t.tax_rate,
    t.base_amount,
    t.amount,
    t.precise_amount,
    cn.currency,
    cn.created_at,
    cn.updated_at
   FROM (credit_note_applied_taxes t
     JOIN credit_notes cn ON (((cn.organization_id = t.organization_id) AND (cn.id = t.credit_note_id))))
  WHERE (cn.status <> 'deleted'::text);
-- Create view "exports_credit_notes"
CREATE VIEW exports_credit_notes WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    invoice_id,
    customer_id,
    sequential_id,
    number,
    issuing_date,
    status,
    credit_status,
    refund_status,
    reason,
    description,
    currency,
    total_amount,
    taxes_amount,
    taxes_rate,
    sub_total_excluding_taxes_amount,
    balance_amount,
    credit_amount,
    refund_amount,
    offset_amount,
    coupons_adjustment_amount,
    ( SELECT json_agg(json_build_object('id', it.id, 'fee_id', it.fee_id, 'amount', it.amount, 'precise_amount', it.precise_amount) ORDER BY it."position") AS json_agg
           FROM credit_note_items it
          WHERE ((it.organization_id = cn.organization_id) AND (it.credit_note_id = cn.id))) AS items,
    metadata,
    ( SELECT json_agg(json_build_object('id', ed.id, 'error_code', ed.error_code, 'details', ed.details) ORDER BY ed.created_at, ed.id) AS json_agg
           FROM credit_note_error_details ed
          WHERE ((ed.organization_id = cn.organization_id) AND (ed.credit_note_id = cn.id))) AS error_details,
    created_at,
    updated_at,
    refunded_at,
    voided_at
   FROM credit_notes cn
  WHERE (status <> 'deleted'::text);
-- Create view "exports_customers"
CREATE VIEW exports_customers WITH (security_invoker=true) AS
SELECT c.organization_id,
    c.id,
    c.billing_entity_id,
    c.external_id,
    c.account_type,
    c.customer_type,
    c.name,
    c.firstname,
    c.lastname,
    c.legal_name,
    c.legal_number,
    c.tax_identification_number,
    c.sequential_id,
    c.slug,
    c.email,
    c.phone,
    c.url,
    c.billing_address_line1,
    c.billing_address_line2,
    c.billing_address_city,
    c.billing_address_state,
    c.billing_address_zipcode,
    c.billing_address_country,
    c.shipping_address_line1,
    c.shipping_address_line2,
    c.shipping_address_city,
    c.shipping_address_state,
    c.shipping_address_zipcode,
    c.shipping_address_country,
    c.currency,
    c.timezone,
    COALESCE(c.timezone, be.timezone, 'UTC'::text) AS applicable_timezone,
    c.net_payment_term_days,
    c.invoice_grace_period_days,
    COALESCE(c.invoice_grace_period_days, be.invoice_grace_period_days) AS applicable_invoice_grace_period_days,
    c.document_locale,
    c.finalize_zero_amount_invoice,
    c.skip_invoice_custom_sections,
    i.provider AS payment_provider,
    i.code AS payment_provider_code,
    ppc.provider_customer_id,
    c.metadata,
    to_json(ARRAY( SELECT ct.tax_id
           FROM customer_taxes ct
          WHERE ((ct.organization_id = c.organization_id) AND (ct.customer_id = c.id))
          ORDER BY ct."position")) AS tax_ids,
    c.created_at,
    c.updated_at,
    c.deleted_at
   FROM (((customers c
     JOIN billing_entities be ON (((be.organization_id = c.organization_id) AND (be.id = c.billing_entity_id))))
     LEFT JOIN payment_provider_customers ppc ON (((ppc.organization_id = c.organization_id) AND (ppc.customer_id = c.id) AND ppc.is_default AND (ppc.deleted_at IS NULL))))
     LEFT JOIN integrations i ON (((i.organization_id = ppc.organization_id) AND (i.id = ppc.integration_id))));
-- Create view "exports_daily_usages"
CREATE VIEW exports_daily_usages WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    customer_id,
    subscription_id,
    external_subscription_id,
    usage_date,
    from_datetime,
    to_datetime,
    refreshed_at,
    usage,
    usage_diff,
    created_at,
    updated_at
   FROM daily_usages du;
-- Create view "exports_entitlements"
CREATE VIEW exports_entitlements WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    feature_id,
    plan_id,
    subscription_id,
    privilege_values,
    created_at,
    updated_at,
    deleted_at
   FROM entitlements e;
-- Create view "exports_features"
CREATE VIEW exports_features WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    description,
    COALESCE(( SELECT json_agg(json_build_object('id', fp.id, 'code', fp.code, 'name', fp.name, 'value_type', fp.value_type, 'select_options', fp.select_options, 'deleted_at', fp.deleted_at) ORDER BY fp."position") AS json_agg
           FROM feature_privileges fp
          WHERE ((fp.organization_id = f.organization_id) AND (fp.feature_id = f.id))), '[]'::json) AS privileges,
    created_at,
    updated_at,
    deleted_at
   FROM features f;
-- Create view "exports_fees"
CREATE VIEW exports_fees WITH (security_invoker=true) AS
SELECT f.organization_id,
    f.id,
    f.invoice_id,
    f.subscription_id,
    COALESCE(s.customer_id, i.customer_id) AS customer_id,
    f.fee_type,
    f.charge_id,
    f.charge_filter_id,
    f.fixed_charge_id,
    f.add_on_id,
    f.commitment_id,
    f.wallet_transaction_id,
    f.product_id,
    json_build_object('type', f.fee_type, 'item_type',
        CASE f.fee_type
            WHEN 'charge'::text THEN 'billable_metric'::text
            WHEN 'add_on'::text THEN 'add_on'::text
            WHEN 'fixed_charge'::text THEN 'add_on'::text
            WHEN 'credit'::text THEN 'wallet_transaction'::text
            WHEN 'product'::text THEN 'product'::text
            ELSE 'subscription'::text
        END, 'item_id',
        CASE f.fee_type
            WHEN 'charge'::text THEN bm.id
            WHEN 'add_on'::text THEN ao.id
            WHEN 'fixed_charge'::text THEN fao.id
            WHEN 'credit'::text THEN f.wallet_transaction_id
            WHEN 'product'::text THEN pr.id
            ELSE f.subscription_id
        END, 'code',
        CASE f.fee_type
            WHEN 'charge'::text THEN bm.code
            WHEN 'add_on'::text THEN ao.code
            WHEN 'fixed_charge'::text THEN fao.code
            WHEN 'credit'::text THEN 'credit'::text
            WHEN 'product'::text THEN pr.code
            ELSE p.code
        END, 'name',
        CASE f.fee_type
            WHEN 'charge'::text THEN bm.name
            WHEN 'add_on'::text THEN ao.name
            WHEN 'fixed_charge'::text THEN fao.name
            WHEN 'credit'::text THEN 'credit'::text
            WHEN 'product'::text THEN pr.name
            ELSE p.name
        END, 'description',
        CASE f.fee_type
            WHEN 'charge'::text THEN bm.description
            WHEN 'add_on'::text THEN ao.description
            WHEN 'fixed_charge'::text THEN fao.description
            WHEN 'credit'::text THEN 'credit'::text
            WHEN 'product'::text THEN pr.description
            ELSE p.description
        END, 'invoice_display_name', COALESCE(f.invoice_display_name,
        CASE f.fee_type
            WHEN 'charge'::text THEN COALESCE(ch.invoice_display_name, bm.name)
            WHEN 'add_on'::text THEN COALESCE(ao.invoice_display_name, ao.name)
            WHEN 'fixed_charge'::text THEN COALESCE(fc.invoice_display_name, fao.invoice_display_name, fao.name)
            WHEN 'credit'::text THEN 'credit'::text
            WHEN 'product'::text THEN COALESCE(pr.invoice_display_name, pr.name)
            ELSE p.invoice_display_name
        END), 'filters', ( SELECT json_agg(json_build_object('id', cf.id, 'charge_id', cf.charge_id, 'invoice_display_name', cf.invoice_display_name, 'properties', cf.properties, 'values', cf.filter_values) ORDER BY cf."position") AS json_agg
           FROM charge_filters cf
          WHERE ((cf.organization_id = f.organization_id) AND (cf.charge_id = f.charge_id))), 'grouped_by', f.grouped_by) AS item,
    f.description,
    f.pay_in_advance,
    f.invoiceable,
    f.currency,
    f.units,
    f.total_aggregated_units,
    f.events_count,
    f.amount,
    f.precise_amount,
    f.unit_amount,
    f.precise_unit_amount,
    f.precise_coupons_amount,
    f.precise_credit_notes_amount,
    f.taxes_amount,
    f.taxes_precise_amount,
    f.taxes_rate,
    (f.amount + f.taxes_amount) AS total_amount,
    (f.precise_amount + f.taxes_precise_amount) AS precise_total_amount,
    f.amount_details,
    f.applied_taxes,
    f.payment_status,
        CASE f.fee_type
            WHEN 'charge'::text THEN NULLIF(f.charges_from_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
            WHEN 'fixed_charge'::text THEN NULLIF(f.fixed_charges_from_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
            ELSE NULLIF(f.from_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
        END AS from_datetime,
        CASE f.fee_type
            WHEN 'charge'::text THEN NULLIF(f.charges_to_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
            WHEN 'fixed_charge'::text THEN NULLIF(f.fixed_charges_to_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
            ELSE NULLIF(f.to_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone)
        END AS to_datetime,
    f.created_at,
    f.updated_at,
    f.succeeded_at,
    f.failed_at,
    f.refunded_at,
    f.deleted_at
   FROM (((((((((fees f
     LEFT JOIN invoices i ON (((i.organization_id = f.organization_id) AND (i.id = f.invoice_id))))
     LEFT JOIN subscriptions s ON (((s.organization_id = f.organization_id) AND (s.id = f.subscription_id))))
     LEFT JOIN plans p ON (((p.organization_id = s.organization_id) AND (p.id = s.plan_id))))
     LEFT JOIN charges ch ON (((ch.organization_id = f.organization_id) AND (ch.id = f.charge_id))))
     LEFT JOIN billable_metrics bm ON (((bm.organization_id = ch.organization_id) AND (bm.id = ch.billable_metric_id))))
     LEFT JOIN add_ons ao ON (((ao.organization_id = f.organization_id) AND (ao.id = f.add_on_id))))
     LEFT JOIN fixed_charges fc ON (((fc.organization_id = f.organization_id) AND (fc.id = f.fixed_charge_id))))
     LEFT JOIN add_ons fao ON (((fao.organization_id = fc.organization_id) AND (fao.id = fc.add_on_id))))
     LEFT JOIN products pr ON (((pr.organization_id = f.organization_id) AND (pr.id = f.product_id))))
  WHERE (i.status IS DISTINCT FROM 'deleted'::text);
-- Create view "exports_integration_customers"
CREATE VIEW exports_integration_customers WITH (security_invoker=true) AS
SELECT ic.organization_id,
    ic.id,
    ic.customer_id,
    ic.integration_id,
    ic.category,
    i.provider,
    ic.external_customer_id,
    ic.subsidiary_id,
    ic.sync_with_provider,
    ic.settings,
    ic.created_at,
    ic.updated_at
   FROM (integration_customers ic
     JOIN integrations i ON (((i.organization_id = ic.organization_id) AND (i.id = ic.integration_id))));
-- Create view "exports_invoice_applied_taxes"
CREATE VIEW exports_invoice_applied_taxes WITH (security_invoker=true) AS
SELECT it.organization_id,
    it.id,
    it.invoice_id,
    it.tax_id,
    it.tax_code,
    it.tax_name,
    it.tax_description,
    it.tax_rate,
    it.fees_amount,
    it.taxable_base_amount,
    it.amount,
    it.precise_amount,
    it.currency,
    it.created_at,
    it.created_at AS updated_at
   FROM (invoice_applied_taxes it
     JOIN invoices i ON (((i.organization_id = it.organization_id) AND (i.id = it.invoice_id))))
  WHERE (i.status <> 'deleted'::text);
-- Create view "exports_invoice_settlements"
CREATE VIEW exports_invoice_settlements WITH (security_invoker=true) AS
SELECT st.organization_id,
    st.id,
    i.billing_entity_id,
    st.invoice_id,
    st.settlement_type,
    st.payment_id,
    st.credit_note_id,
    st.amount,
    st.currency,
    st.created_at,
    st.created_at AS updated_at
   FROM (invoice_settlements st
     JOIN invoices i ON (((i.organization_id = st.organization_id) AND (i.id = st.invoice_id))));
-- Create view "exports_invoice_subscriptions"
CREATE VIEW exports_invoice_subscriptions WITH (security_invoker=true) AS
SELECT ins.organization_id,
    ins.id,
    ins.invoice_id,
    ins.regenerated_invoice_id,
    ins.subscription_id,
    ins.invoicing_reason,
    ins.recurring,
    ins.from_datetime,
    ins.to_datetime,
    NULLIF(ins.charges_from_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone) AS charges_from_datetime,
    NULLIF(ins.charges_to_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone) AS charges_to_datetime,
    NULLIF(ins.fixed_charges_from_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone) AS fixed_charges_from_datetime,
    NULLIF(ins.fixed_charges_to_datetime, '0001-01-01 00:00:00+00'::timestamp with time zone) AS fixed_charges_to_datetime,
    ins.billing_timestamp,
    ins.created_at,
    ins.created_at AS updated_at
   FROM (invoice_subscriptions ins
     JOIN invoices i ON (((i.organization_id = ins.organization_id) AND (i.id = ins.invoice_id))))
  WHERE (i.status <> 'deleted'::text);
-- Create view "exports_invoices"
CREATE VIEW exports_invoices WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    customer_id,
    billing_entity_id,
    sequential_id,
    billing_entity_sequential_id,
    number,
    invoice_type,
    self_billed,
    status,
    payment_status,
    tax_status,
    issuing_date,
    payment_due_date,
    net_payment_term_days,
    payment_overdue,
    payment_dispute_lost_at,
    currency,
    fees_amount,
    taxes_amount,
    progressive_billing_credit_amount,
    coupons_amount,
    credit_notes_amount,
    sub_total_excluding_taxes_amount,
    sub_total_including_taxes_amount,
    total_amount,
    total_paid_amount,
    (total_amount - total_paid_amount) AS total_due_amount,
    prepaid_credit_amount,
    prepaid_granted_credit_amount,
    prepaid_purchased_credit_amount,
    voided_invoice_id,
    purchase_order_number,
    metadata,
    ( SELECT json_agg(json_build_object('id', ed.id, 'error_code', ed.error_code, 'details', ed.details) ORDER BY ed.created_at, ed.id) AS json_agg
           FROM invoice_error_details ed
          WHERE ((ed.organization_id = i.organization_id) AND (ed.invoice_id = i.id))) AS error_details,
    created_at,
    updated_at,
    finalized_at,
    voided_at
   FROM invoices i
  WHERE ((status = ANY (ARRAY['draft'::text, 'finalized'::text, 'voided'::text, 'failed'::text, 'deleted'::text])) OR ((status = 'open'::text) AND (tax_status = 'pending'::text)));
-- Create view "exports_payment_requests"
CREATE VIEW exports_payment_requests WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    customer_id,
    amount,
    currency,
    email,
    payment_status,
    payment_attempts,
    ready_for_payment_processing,
    to_json(ARRAY( SELECT p.id
           FROM payments p
          WHERE ((p.organization_id = pr.organization_id) AND (p.payment_request_id = pr.id))
          ORDER BY p.created_at, p.id)) AS payment_ids,
    to_json(ARRAY( SELECT pri.invoice_id
           FROM payment_request_invoices pri
          WHERE ((pri.organization_id = pr.organization_id) AND (pri.payment_request_id = pr.id))
          ORDER BY pri."position")) AS invoice_ids,
    created_at,
    updated_at
   FROM payment_requests pr;
-- Create view "exports_payments"
CREATE VIEW exports_payments WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    customer_id,
    payable_type,
    payment_request_id,
    payment_kind,
    status,
    amount,
    currency,
    reference,
    provider_payment_id,
    paid_at,
        CASE payable_type
            WHEN 'invoice'::text THEN to_json(ARRAY[invoice_id])
            ELSE to_json(ARRAY( SELECT pri.invoice_id
               FROM payment_request_invoices pri
              WHERE ((pri.organization_id = p.organization_id) AND (pri.payment_request_id = p.payment_request_id))
              ORDER BY pri."position"))
        END AS invoice_ids,
    created_at,
    updated_at
   FROM payments p;
-- Create view "exports_plans"
CREATE VIEW exports_plans WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    invoice_display_name,
    description,
    billing_interval,
    amount,
    currency,
    trial_period_days,
    pay_in_advance,
    bill_charges_monthly,
    bill_fixed_charges_monthly,
    parent_id,
    status,
    metadata,
    to_json(ARRAY( SELECT pt.tax_id
           FROM plan_taxes pt
          WHERE ((pt.organization_id = p.organization_id) AND (pt.plan_id = p.id))
          ORDER BY pt."position")) AS tax_ids,
    created_at,
    updated_at
   FROM plans p
  WHERE (status <> 'deleted'::text);
-- Create view "exports_record_deletions"
CREATE VIEW exports_record_deletions WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    record_table AS table_name,
    record_id,
    deleted_at,
    created_at,
    updated_at
   FROM record_deletions rd;
-- Create view "exports_subscriptions"
CREATE VIEW exports_subscriptions WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    external_id,
    customer_id,
    plan_id,
    billing_entity_id,
    name,
    status,
    billing_time,
    subscription_at,
    started_at,
    trial_ended_at,
    ending_at,
    terminated_at,
    canceled_at,
    cancellation_reason,
    purchase_order_number,
    previous_subscription_id,
    to_json(ARRAY( SELECT ns.id
           FROM subscriptions ns
          WHERE ((ns.organization_id = s.organization_id) AND (ns.previous_subscription_id = s.id))
          ORDER BY ns.created_at, ns.id)) AS next_subscription_ids,
    created_at,
    updated_at
   FROM subscriptions s;
-- Create view "exports_taxes"
CREATE VIEW exports_taxes WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    code,
    name,
    rate,
    description,
    to_json(ARRAY( SELECT bt.billing_entity_id
           FROM billing_entity_taxes bt
          WHERE ((bt.organization_id = tx.organization_id) AND (bt.tax_id = tx.id))
          ORDER BY bt.billing_entity_id)) AS billing_entity_ids,
    created_at,
    updated_at,
    deleted_at
   FROM taxes tx;
-- Create view "exports_triggered_alerts"
CREATE VIEW exports_triggered_alerts WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    alert_id,
    subscription_id,
    wallet_id,
    current_value,
    previous_value,
    crossed_thresholds,
    triggered_at,
    created_at,
    updated_at
   FROM triggered_alerts ta
  WHERE (kind = 'triggered'::text);
-- Create view "exports_usage_thresholds"
CREATE VIEW exports_usage_thresholds WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    plan_id,
    subscription_id,
    amount,
    recurring,
    threshold_display_name,
    created_at,
    updated_at,
    deleted_at
   FROM usage_thresholds ut;
-- Create view "exports_wallet_transaction_consumptions"
CREATE VIEW exports_wallet_transaction_consumptions WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    inbound_transaction_id,
    outbound_transaction_id,
    consumed_amount,
    created_at,
    updated_at
   FROM wallet_transaction_consumptions c;
-- Create view "exports_wallet_transactions"
CREATE VIEW exports_wallet_transactions WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    wallet_id,
    transaction_type,
    transaction_status,
    status,
    source,
    currency,
    amount,
    credit_amount,
    remaining_amount,
    priority,
    name,
    invoice_id,
    credit_note_id,
    voided_invoice_id,
    billing_entity_id,
    recurring_transaction_rule_id,
    purchase_order_number,
    invoice_requires_successful_payment,
    metadata,
    settled_at,
    failed_at,
    created_at,
    updated_at
   FROM wallet_transactions wt;
-- Create view "exports_wallets"
CREATE VIEW exports_wallets WITH (security_invoker=true) AS
SELECT organization_id,
    id,
    customer_id,
    billing_entity_id,
    code,
    name,
    status,
    currency,
    rate_amount,
    priority,
    expiration_at,
    balance_amount,
    credits_balance,
    ongoing_balance_amount,
    credits_ongoing_balance,
    ongoing_usage_balance_amount,
    credits_ongoing_usage_balance,
    consumed_amount,
    consumed_credits,
    paid_top_up_min_amount,
    paid_top_up_max_amount,
    invoice_requires_successful_payment,
    allowed_fee_types,
    traceable,
    purchase_order_number,
    metadata,
    last_balance_sync_at,
    last_consumed_credit_at,
    created_at,
    updated_at,
    terminated_at
   FROM wallets w;
-- Drop constraint "billing_segments_invoice_fkey" of table "billing_segments"
ALTER TABLE billing_segments DROP CONSTRAINT billing_segments_invoice_fkey;
-- Drop constraint "fees_original_fee_fkey" of table "fees"
ALTER TABLE fees DROP CONSTRAINT fees_original_fee_fkey;
-- Drop constraint "invoice_subscriptions_regenerated_invoice_fkey" of table "invoice_subscriptions"
ALTER TABLE invoice_subscriptions DROP CONSTRAINT invoice_subscriptions_regenerated_invoice_fkey;
-- Create constraint "billing_segments_invoice_fkey" on table "billing_segments"
ALTER TABLE billing_segments ADD CONSTRAINT billing_segments_invoice_fkey FOREIGN KEY (organization_id, invoice_id) REFERENCES invoices(organization_id, id) ON DELETE SET NULL (invoice_id);
-- Create constraint "fees_original_fee_fkey" on table "fees"
ALTER TABLE fees ADD CONSTRAINT fees_original_fee_fkey FOREIGN KEY (organization_id, original_fee_id) REFERENCES fees(organization_id, id) ON DELETE SET NULL (original_fee_id);
-- Create constraint "invoice_subscriptions_regenerated_invoice_fkey" on table "invoice_subscriptions"
ALTER TABLE invoice_subscriptions ADD CONSTRAINT invoice_subscriptions_regenerated_invoice_fkey FOREIGN KEY (organization_id, regenerated_invoice_id) REFERENCES invoices(organization_id, id) ON DELETE SET NULL (regenerated_invoice_id);
