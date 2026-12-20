-- A poll is now one step of the event: a plain question, a quiz question, or a
-- leaderboard. A quiz is the quiz steps in the same list, with one score for
-- each person in the event.
ALTER TABLE polls ADD COLUMN kind TEXT NOT NULL DEFAULT 'choice';        -- choice, quiz, typed, board, podium
ALTER TABLE polls ADD COLUMN seconds INTEGER NOT NULL DEFAULT 30;        -- until the bonus for speed is over
ALTER TABLE polls ADD COLUMN strict INTEGER NOT NULL DEFAULT 0;          -- answers close when the time is over
ALTER TABLE polls ADD COLUMN started_at INTEGER NOT NULL DEFAULT 0;      -- milliseconds, when answers open
ALTER TABLE polls ADD COLUMN cancelled INTEGER NOT NULL DEFAULT 0;       -- does not count
ALTER TABLE polls ADD COLUMN settled INTEGER NOT NULL DEFAULT 0;         -- its points are already in players.score
ALTER TABLE options ADD COLUMN correct INTEGER NOT NULL DEFAULT 0;

-- Typed answers have words instead of an option. Once the answer is shown,
-- option_id says which accepted answer the words match.
CREATE TABLE new_votes (
  poll_id     INTEGER NOT NULL REFERENCES polls (id) ON DELETE CASCADE,
  participant BLOB NOT NULL,
  option_id   INTEGER REFERENCES options (id) ON DELETE CASCADE,
  text        TEXT NOT NULL DEFAULT '',
  seq         INTEGER NOT NULL,
  took        INTEGER NOT NULL DEFAULT 0, -- milliseconds from the start to the answer
  PRIMARY KEY (poll_id, participant)
) STRICT, WITHOUT ROWID;
INSERT INTO new_votes (poll_id, participant, option_id, seq) SELECT poll_id, participant, option_id, seq FROM votes;
DROP TABLE votes;
ALTER TABLE new_votes RENAME TO votes;

-- People get a name only in events with a quiz.
CREATE TABLE players (
  id          INTEGER PRIMARY KEY,
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  participant BLOB NOT NULL,
  name        TEXT NOT NULL,
  fixed       INTEGER NOT NULL DEFAULT 0, -- the host replaced the name
  more        INTEGER NOT NULL DEFAULT 0, -- asked for more time
  score       INTEGER NOT NULL DEFAULT 0, -- from before the event last ended
  UNIQUE (event_id, participant)
) STRICT;
