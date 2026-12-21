-- A scale has a label at each end. Its options are its points, 1 to n.
ALTER TABLE polls ADD COLUMN low TEXT NOT NULL DEFAULT '';
ALTER TABLE polls ADD COLUMN high TEXT NOT NULL DEFAULT '';

-- Words in a word cloud that the host took out. They are kept in their plain
-- form, so every spelling of the word goes.
CREATE TABLE hidden_words (
  poll_id INTEGER NOT NULL REFERENCES polls (id) ON DELETE CASCADE,
  word    TEXT NOT NULL,
  PRIMARY KEY (poll_id, word)
) STRICT, WITHOUT ROWID;
