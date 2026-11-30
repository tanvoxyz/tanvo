-- atlas:txmode none

CREATE INDEX CONCURRENTLY IF NOT EXISTS "cached_aggregations_contract_lookup_idx" ON "cached_aggregations" ("organization_id", "external_subscription_id", "subscription_id", "product_id", "product_filter_id", "timestamp" DESC, "created_at" DESC) WHERE (subscription_id IS NOT NULL);
