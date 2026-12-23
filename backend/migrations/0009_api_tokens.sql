-- Personal Access Tokens (PAT) for non-browser clients (CLI, MCP server).
-- Raw tokens (ftn_<base64url>) are never stored; only SHA-256 hex digests are persisted.
CREATE TABLE api_tokens (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  last_used_at TEXT,
  created_at TEXT NOT NULL,
  revoked_at TEXT
);

CREATE INDEX idx_api_tokens_user_id ON api_tokens(user_id);
