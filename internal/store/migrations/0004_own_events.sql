ALTER TABLE events ADD COLUMN owner INTEGER REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE events ADD COLUMN state TEXT NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'live', 'ended'));
ALTER TABLE events ADD COLUMN people INTEGER NOT NULL DEFAULT 0;    -- most phones connected at once
ALTER TABLE events ADD COLUMN edited_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE events ADD COLUMN active_at INTEGER NOT NULL DEFAULT 0; -- last thing the host did while live
ALTER TABLE events ADD COLUMN ended_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE events ADD COLUMN deleted_at INTEGER NOT NULL DEFAULT 0;

-- Trial events made before this belong to the first account. The newest one
-- was the one in use, so it stays live.
UPDATE events SET owner = (SELECT min(id) FROM users), edited_at = created_at, active_at = unixepoch(),
  state = CASE WHEN id = (SELECT max(id) FROM events) THEN 'live' ELSE 'ended' END;
UPDATE events SET ended_at = created_at WHERE state = 'ended';
UPDATE polls SET phase = 'hidden' WHERE phase = 'open' AND event_id IN (SELECT id FROM events WHERE state = 'ended');
-- The promise made when an event ends: nobody can be matched to an answer.
UPDATE votes SET participant = randomblob(16), seq = 0
  WHERE poll_id IN (SELECT p.id FROM polls p JOIN events e ON e.id = p.event_id WHERE e.state = 'ended');

CREATE INDEX events_by_owner ON events (owner);
