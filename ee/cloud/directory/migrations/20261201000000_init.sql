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
