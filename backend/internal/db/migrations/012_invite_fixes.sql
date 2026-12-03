-- Staff invites were created with ON CONFLICT (email), but no unique index on
-- email ever existed, so every invite failed with a Postgres error. Key an
-- invite per shop + email (two shops may invite the same person), and give
-- invites the expiry the "not found or expired" message already promised.

UPDATE invites SET email = lower(trim(email));

-- Keep the most recent invite per shop + email before the index goes on.
DELETE FROM invites a USING invites b
WHERE a.org_id = b.org_id AND a.email = b.email
  AND (a.created_at < b.created_at
       OR (a.created_at = b.created_at AND a.ctid < b.ctid));

CREATE UNIQUE INDEX IF NOT EXISTS invites_org_email_key ON invites (org_id, email);

ALTER TABLE invites ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
UPDATE invites SET expires_at = created_at + INTERVAL '14 days' WHERE expires_at IS NULL;
ALTER TABLE invites ALTER COLUMN expires_at SET DEFAULT (now() + INTERVAL '14 days');
