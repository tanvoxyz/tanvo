-- The feed versions of the directory: every change of an entry takes the
-- next one, under the advisory lock that orders the writers' commits.
CREATE SEQUENCE cloud.directory_versions;
-- The organizations: their region, cell, lifecycle and placement epoch,
-- and the limits of their plan the routers apply.
CREATE TABLE cloud.organizations (
  id uuid NOT NULL,
  name text NOT NULL,
  slug text NOT NULL,
  region text NOT NULL,
  cell_id text NOT NULL,
  -- creating until the cell has it, then active or read_only.
  state text NOT NULL,
  epoch bigint NOT NULL,
  version bigint NOT NULL,
  requests_per_second double precision NOT NULL DEFAULT 0,
  burst integer NOT NULL DEFAULT 0,
  max_body_bytes bigint NOT NULL DEFAULT 0,
  -- The member who created it, and the ID they chose for the request.
  creator_user_id text NOT NULL,
  request_id text NOT NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (id),
  CONSTRAINT organizations_state_check CHECK (state IN ('creating', 'active', 'read_only')),
  CONSTRAINT organizations_request_key UNIQUE (creator_user_id, request_id)
);
CREATE INDEX organizations_feed_idx ON cloud.organizations (region, version);
-- The keys unique across every organization (cloud §3), and the index of
-- memberships (kind membership, key "<user id>:<organization id>").
CREATE TABLE cloud.claims (
  kind text NOT NULL,
  key text COLLATE "C" NOT NULL,
  owner text NOT NULL,
  claimed_at timestamptz NOT NULL,
  PRIMARY KEY (kind, key)
);
-- The moves of organizations between cells (cloud §7.4): one running at a
-- time per organization, settled as completed or rolled back.
CREATE TABLE cloud.moves (
  id bigint GENERATED ALWAYS AS IDENTITY,
  organization_id uuid NOT NULL REFERENCES cloud.organizations (id),
  source_cell_id text NOT NULL,
  target_cell_id text NOT NULL,
  -- The organization's epoch in the source when the move started.
  source_epoch bigint NOT NULL,
  -- running until settled, then completed or rolled_back.
  state text NOT NULL,
  -- The epoch the organization ended at.
  epoch bigint NOT NULL DEFAULT 0,
  -- The last failure, while running or as the cause of a rollback.
  error text NOT NULL DEFAULT '',
  attempts integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (id),
  CONSTRAINT moves_state_check CHECK (state IN ('running', 'completed', 'rolled_back'))
);
CREATE UNIQUE INDEX moves_running_key ON cloud.moves (organization_id) WHERE state = 'running';
-- How far each cell's usage is metered into Tanvo Cloud's own billing
-- (cloud §11): the windows before metered_until are sent.
CREATE TABLE cloud.metering (
  cell_id text NOT NULL,
  metered_until timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (cell_id)
);
