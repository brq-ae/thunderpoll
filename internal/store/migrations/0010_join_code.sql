-- The host can stop new people joining, and give the event a new join code.
-- Earlier codes keep working for people already in, until the host clears the
-- room; then everyone joins again with the new code.
ALTER TABLE events ADD COLUMN joining INTEGER NOT NULL DEFAULT 1;

CREATE TABLE old_codes (
  code     TEXT PRIMARY KEY,
  event_id INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
