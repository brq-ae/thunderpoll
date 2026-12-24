-- A deleted question waits here for a day, so the host can bring it back with
-- Undo, in the same place, from any device. Only the host's own words are kept:
-- never anyone's answers.
CREATE TABLE bin (
  id       INTEGER PRIMARY KEY,
  event_id INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  poll_id  INTEGER NOT NULL, -- brought back under the same id when it is free
  place    INTEGER NOT NULL, -- where it was in the list, counted from 0
  poll     TEXT NOT NULL,    -- the question as JSON
  at       INTEGER NOT NULL
) STRICT;
CREATE INDEX bin_by_event ON bin (event_id);
