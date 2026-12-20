-- Each invitation lets one person make a host account. Only a hash is kept.
CREATE TABLE invites (
  id         INTEGER PRIMARY KEY,
  token      BLOB NOT NULL UNIQUE,
  expires_at INTEGER NOT NULL
) STRICT;
