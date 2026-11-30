-- Event ingestion log (domain §10.1).

-- The append-only log of raw events (event.Log), which deduplicates them by
-- (organization, external_subscription_id, transaction_id) (domain §24 item
-- 11): one transaction ID under two subscriptions is two events. Aggregation does not
-- read it: enriched events live in the event store (libs/eventstore). There
-- is no foreign key to subscriptions or metrics: an event names them by
-- external ID and code, which may not exist (post-validation errors, §10.2).
-- properties is a JSON object of strings; metadata
-- describes the API request (user_agent, ip_address), as lago-api's
-- events.metadata. deleted_at marks an event deleted through the event
-- deletion API (Tanvo addition): it is no longer read, and its
-- deduplication key stays taken.
CREATE TABLE events (
  organization_id uuid NOT NULL,
  id uuid NOT NULL,
  transaction_id text NOT NULL,
  code text NOT NULL,
  external_subscription_id text NOT NULL,
  timestamp timestamptz NOT NULL,
  properties jsonb NOT NULL,
  precise_total_amount numeric,
  ingested_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  metadata jsonb NOT NULL DEFAULT '{}',
  deleted_at timestamptz,
  PRIMARY KEY (organization_id, id),
  CONSTRAINT events_metadata_check CHECK (jsonb_typeof(metadata) = 'object'),
  CONSTRAINT events_organization_fkey FOREIGN KEY (organization_id) REFERENCES organizations (id),
  CONSTRAINT events_subscription_transaction_id_key UNIQUE (organization_id, external_subscription_id, transaction_id)
);

-- The event API looks events up by transaction ID alone.
CREATE INDEX events_transaction_id_idx ON events (organization_id, transaction_id);
-- The event API's list, newest first.
CREATE INDEX events_timestamp_idx ON events (organization_id, timestamp DESC, id DESC);
-- The hourly post-validation reads the events created in the past hour.
CREATE INDEX events_created_at_idx ON events (organization_id, created_at);

ALTER TABLE events ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON events
  USING (organization_id = NULLIF(NULLIF(current_setting('tanvo.organization_id', true), ''), '*')::uuid OR current_setting('tanvo.organization_id', true) = '*');

-- Cached aggregation states of charges (domain §10.3): the running state
-- saved after each pay-in-advance event and at the end of a period for
-- recurring time-weighted sums. charge_filter_id is NULL for a charge's
-- default bucket; grouped_by is the JSON object of pricing group values
-- (null for a key without a value); presentation_breakdowns is the JSON
-- array of {groups, value}. The aggregation values are NULL when a state
-- does not carry them (a recurring state holds only current_aggregation).
-- Like fees, the states reference charges and filters without foreign keys:
-- charges are deleted, their history is not.
--
-- A state belongs to a charge (charge_id, with charge_filter_id) or to a
-- contract's product (subscription_id, product_id, with product_filter_id
-- NULL for the product's default card): the per-event state of a
-- contract's in-advance metered cards, shared by the versions of one card
-- (lago contract_id, product_id, product_filter_id).
CREATE TABLE cached_aggregations (
  organization_id uuid NOT NULL,
  id uuid NOT NULL,
  external_subscription_id text NOT NULL,
  charge_id uuid,
  charge_filter_id uuid,
  subscription_id uuid,
  product_id uuid,
  product_filter_id uuid,
  timestamp timestamptz NOT NULL,
  event_transaction_id text,
  grouped_by jsonb NOT NULL,
  current_aggregation numeric,
  max_aggregation numeric,
  max_aggregation_with_proration numeric,
  presentation_breakdowns jsonb NOT NULL,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (organization_id, id),
  CONSTRAINT cached_aggregations_organization_fkey FOREIGN KEY (organization_id) REFERENCES organizations (id),
  CONSTRAINT cached_aggregations_external_subscription_id_check CHECK (external_subscription_id <> ''),
  CONSTRAINT cached_aggregations_grouped_by_check CHECK (jsonb_typeof(grouped_by) = 'object'),
  CONSTRAINT cached_aggregations_presentation_breakdowns_check CHECK (jsonb_typeof(presentation_breakdowns) = 'array'),
  CONSTRAINT cached_aggregations_identity_check CHECK (
    (charge_id IS NOT NULL AND subscription_id IS NULL AND product_id IS NULL AND product_filter_id IS NULL)
    OR (charge_id IS NULL AND charge_filter_id IS NULL AND subscription_id IS NOT NULL AND product_id IS NOT NULL)
  )
);

CREATE INDEX cached_aggregations_lookup_idx ON cached_aggregations
  (organization_id, external_subscription_id, charge_id, timestamp DESC, created_at DESC);
CREATE INDEX cached_aggregations_contract_lookup_idx ON cached_aggregations
  (organization_id, external_subscription_id, subscription_id, product_id, product_filter_id, timestamp DESC, created_at DESC)
  WHERE subscription_id IS NOT NULL;

ALTER TABLE cached_aggregations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON cached_aggregations
  USING (organization_id = NULLIF(NULLIF(current_setting('tanvo.organization_id', true), ''), '*')::uuid OR current_setting('tanvo.organization_id', true) = '*');
