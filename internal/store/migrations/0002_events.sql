CREATE TABLE events (
  id           INTEGER PRIMARY KEY,
  title        TEXT NOT NULL,
  lang         TEXT NOT NULL CHECK (lang IN ('en', 'ar')),
  code         TEXT NOT NULL UNIQUE,
  current_poll INTEGER NOT NULL DEFAULT 0,
  created_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE polls (
  id       INTEGER PRIMARY KEY,
  event_id INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  question TEXT NOT NULL,
  live     INTEGER NOT NULL DEFAULT 0,
  phase    TEXT NOT NULL DEFAULT 'ready' CHECK (phase IN ('ready', 'open', 'shown', 'hidden')),
  UNIQUE (event_id, position)
) STRICT;

CREATE TABLE options (
  id       INTEGER PRIMARY KEY,
  poll_id  INTEGER NOT NULL REFERENCES polls (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  label    TEXT NOT NULL,
  UNIQUE (poll_id, position)
) STRICT;

-- participant is a hash of a random code that is different for every event.
-- seq stops a late retry of an old answer from replacing a newer one.
CREATE TABLE votes (
  poll_id     INTEGER NOT NULL REFERENCES polls (id) ON DELETE CASCADE,
  participant BLOB NOT NULL,
  option_id   INTEGER NOT NULL REFERENCES options (id) ON DELETE CASCADE,
  seq         INTEGER NOT NULL,
  PRIMARY KEY (poll_id, participant)
) STRICT, WITHOUT ROWID;

CREATE TABLE host_sessions (
  token      BLOB PRIMARY KEY,
  expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
