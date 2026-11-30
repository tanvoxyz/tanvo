-- The pipeline's state: the syncs it ran, a cursor per view of each sync,
-- and the IDs each sync copied, which the reconciliation compares with
-- the views to find the rows that left them without a deletion record.

CREATE TABLE pipeline.syncs (
  name text PRIMARY KEY,
  organization_id uuid NOT NULL,
  target text NOT NULL,
  created_at timestamptz NOT NULL,
  run_at timestamptz,
  reconciled_at timestamptz
);

CREATE TABLE pipeline.cursors (
  sync text NOT NULL REFERENCES pipeline.syncs (name) ON DELETE CASCADE,
  view text NOT NULL,
  updated_at timestamptz NOT NULL,
  last_id text NOT NULL,
  row_count bigint NOT NULL,
  synced_at timestamptz NOT NULL,
  PRIMARY KEY (sync, view)
);

CREATE TABLE pipeline.synced_ids (
  sync text NOT NULL REFERENCES pipeline.syncs (name) ON DELETE CASCADE,
  view text NOT NULL,
  id text NOT NULL,
  PRIMARY KEY (sync, view, id)
);
