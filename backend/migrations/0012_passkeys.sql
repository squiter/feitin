-- WebAuthn / Passkey credentials (supports transferable/synced passkeys across 1Password, iCloud, Bitwarden, YubiKey, etc.).
CREATE TABLE passkeys (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  credential_id TEXT NOT NULL UNIQUE,
  credential_json TEXT NOT NULL,
  created_at TEXT NOT NULL,
  last_used_at TEXT
);

CREATE INDEX idx_passkeys_user_id ON passkeys(user_id);
