-- Questions from the audience. The host opens them for everyone or with
-- approval first, and can put one question big on the screen. A helper, with a
-- link and no account, can approve and hide questions too.
ALTER TABLE events ADD COLUMN qa TEXT NOT NULL DEFAULT 'closed';     -- closed, open, approve
ALTER TABLE events ADD COLUMN on_screen INTEGER NOT NULL DEFAULT 0;  -- the question shown big
ALTER TABLE events ADD COLUMN helper TEXT NOT NULL DEFAULT '';       -- the helper link, or none

CREATE TABLE questions (
  id          INTEGER PRIMARY KEY,
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  participant BLOB NOT NULL,
  text        TEXT NOT NULL,
  name        TEXT NOT NULL DEFAULT '',   -- empty: anonymous
  state       TEXT NOT NULL,              -- waiting, live, hidden
  held        INTEGER NOT NULL DEFAULT 0, -- caught by the word filter
  suggested   INTEGER NOT NULL DEFAULT 0, -- the helper suggests it to the host
  likes       INTEGER NOT NULL DEFAULT 0,
  at          INTEGER NOT NULL
) STRICT;
CREATE INDEX questions_by_event ON questions (event_id);

CREATE TABLE likes (
  question_id INTEGER NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  participant BLOB NOT NULL,
  PRIMARY KEY (question_id, participant)
) STRICT, WITHOUT ROWID;
