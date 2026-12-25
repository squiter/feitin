-- Public invite requests submitted from the login screen (e.g. App Store users requesting access).
CREATE TABLE invite_requests (
  id TEXT PRIMARY KEY,
  email TEXT NOT NULL,
  display_name TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE INDEX idx_invite_requests_created_at ON invite_requests(created_at DESC);
