-- A rehearsal is a live copy of an event that is thrown away afterwards.
ALTER TABLE events ADD COLUMN rehearses INTEGER REFERENCES events (id) ON DELETE CASCADE;
CREATE INDEX events_by_rehearses ON events (rehearses);
