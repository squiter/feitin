-- Distinguish household collaborators (share `shared` projects) from isolated independent accounts.
ALTER TABLE users ADD COLUMN scope TEXT NOT NULL DEFAULT 'household' CHECK (scope IN ('household', 'isolated'));
ALTER TABLE invites ADD COLUMN scope TEXT NOT NULL DEFAULT 'household' CHECK (scope IN ('household', 'isolated'));
