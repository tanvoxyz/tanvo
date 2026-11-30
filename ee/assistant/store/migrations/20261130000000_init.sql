-- The conversations of the members with the assistant.
CREATE TABLE assistant.conversations (
  id uuid NOT NULL,
  organization_id text NOT NULL,
  -- The member, as the token's subject names them (user:<id>).
  member text NOT NULL,
  name text NOT NULL,
  -- The end of the claim of the run answering the conversation, if any.
  busy_until timestamptz NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX conversations_member_idx ON assistant.conversations (organization_id, member, updated_at DESC, id DESC);
-- The messages of the conversations, each the JSON of one agent message.
CREATE TABLE assistant.messages (
  id uuid NOT NULL,
  conversation_id uuid NOT NULL,
  seq integer NOT NULL,
  role text NOT NULL,
  body json NOT NULL,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (id),
  CONSTRAINT messages_seq_key UNIQUE (conversation_id, seq),
  CONSTRAINT messages_conversation_fkey FOREIGN KEY (conversation_id) REFERENCES assistant.conversations (id) ON DELETE CASCADE
);
-- The CSV exports of tool results, downloadable until they expire.
CREATE TABLE assistant.exports (
  id uuid NOT NULL,
  organization_id text NOT NULL,
  -- The SHA-256 of the link's secret.
  token_hash bytea NOT NULL,
  filename text NOT NULL,
  content bytea NOT NULL,
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (id),
  CONSTRAINT exports_token_hash_key UNIQUE (token_hash)
);
CREATE INDEX exports_expires_at_idx ON assistant.exports (expires_at);
