-- x402 connections and settlements (parity §1.36).

-- name: CreateX402Connection :execrows
INSERT INTO x402_connections (
  organization_id, id, code, name, facilitator, asset, networks, payout_addresses, auto_create_customers, allowed_origins,
  secrets, deleted_at, created_at, updated_at
) VALUES (
  @organization_id, @id, @code, @name, @facilitator, @asset, @networks, @payout_addresses, @auto_create_customers, @allowed_origins,
  @secrets, @deleted_at, @created_at, @updated_at
)
ON CONFLICT DO NOTHING;

-- name: UpdateX402Connection :execrows
UPDATE x402_connections SET
  -- The key columns are assigned to themselves first so that the parameters
  -- follow the order of CreateX402Connection.
  organization_id = @organization_id, id = @id, code = @code, name = @name, facilitator = @facilitator, asset = @asset,
  networks = @networks, payout_addresses = @payout_addresses, auto_create_customers = @auto_create_customers,
  allowed_origins = @allowed_origins, secrets = @secrets,
  deleted_at = @deleted_at, created_at = @created_at, updated_at = @updated_at
WHERE organization_id = @organization_id AND id = @id;

-- name: GetX402Connection :one
SELECT * FROM x402_connections WHERE organization_id = @organization_id AND id = @id;

-- name: GetX402ConnectionByCode :one
SELECT * FROM x402_connections WHERE organization_id = @organization_id AND code = @code AND deleted_at IS NULL;

-- name: ListX402Connections :many
-- The live connections, newest first, then by id (connections_controller.rb
-- index); the cursor is (@after_at, @after).
SELECT * FROM x402_connections
WHERE organization_id = @organization_id AND deleted_at IS NULL
  AND (sqlc.narg(after)::uuid IS NULL
       OR created_at < sqlc.narg(after_at)::timestamptz
       OR (created_at = sqlc.narg(after_at)::timestamptz AND id > sqlc.narg(after)))
ORDER BY created_at DESC, id
LIMIT @lim;

-- name: LockX402Connection :one
-- The connection, its row locked until the transaction ends
-- (x402/connections/update_service.rb with_lock).
SELECT * FROM x402_connections WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: CreateX402Settlement :exec
INSERT INTO x402_settlements (
  organization_id, id, x402_connection_id, customer_id, subscription_id, wallet_transaction_id, payment_id, invoice_id,
  kind, status, settled_by, network, asset, payer_address, payee_address, settled_amount_atomic, settled_amount_cents,
  transaction_hash, reconcile_after, payment_digest, request_key_digest, purchase_settings, payload, error_reason, created_at, updated_at
) VALUES (
  @organization_id, @id, @x402_connection_id, @customer_id, @subscription_id, @wallet_transaction_id, @payment_id, @invoice_id,
  @kind, @status, @settled_by, @network, @asset, @payer_address, @payee_address, @settled_amount_atomic, @settled_amount_cents,
  @transaction_hash, @reconcile_after, @payment_digest, @request_key_digest, @purchase_settings, @payload, @error_reason, @created_at, @updated_at
);

-- name: UpdateX402Settlement :execrows
-- The verified facts (payer, payee, amount, digest, request key,
-- settings, invoice) are never rewritten.
UPDATE x402_settlements SET
  customer_id = @customer_id, subscription_id = @subscription_id, wallet_transaction_id = @wallet_transaction_id,
  payment_id = @payment_id, status = @status, settled_by = @settled_by, transaction_hash = @transaction_hash,
  reconcile_after = @reconcile_after, payload = @payload, error_reason = @error_reason, updated_at = @updated_at
WHERE organization_id = @organization_id AND id = @id;

-- name: GetX402Settlement :one
SELECT * FROM x402_settlements WHERE organization_id = @organization_id AND id = @id;

-- name: LockX402Settlement :one
SELECT * FROM x402_settlements WHERE organization_id = @organization_id AND id = @id FOR UPDATE;

-- name: GetX402SettlementByWalletTransaction :one
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND customer_id = @customer_id AND wallet_transaction_id = @wallet_transaction_id;

-- name: GetX402SettlementByPayment :one
SELECT * FROM x402_settlements WHERE organization_id = @organization_id AND payment_id = @payment_id;

-- name: GetX402LiveSettlementByDigest :one
-- The pending or settled settlement of the payment digest
-- (x402/credit_purchases/purchase_service.rb find_replay).
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND payment_digest = @payment_digest AND status IN ('pending', 'settled');

-- name: GetX402SettlementByTransactionHash :one
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND network = @network AND transaction_hash = @transaction_hash;

-- name: X402PendingCreditPurchaseExists :one
SELECT EXISTS (
  SELECT 1 FROM x402_settlements
  WHERE organization_id = @organization_id AND payer_address = @payer_address
    AND kind = 'credit_purchase' AND status = 'pending'
);

-- name: ListX402SettlementsByInvoice :many
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND invoice_id = @invoice_id
ORDER BY created_at, id;

-- name: X402UnpaidInvoicePaymentExists :one
-- An attempt of the invoice in progress (invoice.rb x402_payment_in_progress?).
SELECT EXISTS (
  SELECT 1 FROM x402_settlements
  WHERE organization_id = @organization_id AND invoice_id = @invoice_id
    AND status <> 'failed' AND payment_id IS NULL
);

-- name: ListX402PendingReconciliation :many
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND status = 'pending' AND reconcile_after <= @now
ORDER BY reconcile_after, id;

-- name: ListX402GrantRetryDue :many
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND kind = 'credit_purchase' AND status = 'settled'
  AND wallet_transaction_id IS NULL AND updated_at <= @before
ORDER BY updated_at, id;

-- name: ListX402PaymentRetryDue :many
SELECT * FROM x402_settlements
WHERE organization_id = @organization_id AND kind = 'invoice_payment' AND status = 'settled'
  AND payment_id IS NULL AND error_reason IS DISTINCT FROM 'payment_not_recorded' AND updated_at <= @before
ORDER BY updated_at, id;

-- name: RecordX402SignInNonce :execrows
INSERT INTO x402_sign_in_nonces (organization_id, agent_address, nonce, created_at)
VALUES (@organization_id, @agent_address, @nonce, @created_at)
ON CONFLICT DO NOTHING;

-- name: DeleteX402SignInNoncesCreatedBefore :execrows
-- A batch of the cleanup (x402_sign_in_nonces_cleanup_job.rb).
DELETE FROM x402_sign_in_nonces d
WHERE d.organization_id = @organization_id::uuid AND (d.agent_address, d.nonce) IN (
  SELECT n.agent_address, n.nonce FROM x402_sign_in_nonces n
  WHERE n.organization_id = @organization_id::uuid AND n.created_at < @before::timestamptz
  LIMIT @max_rows::int
);
