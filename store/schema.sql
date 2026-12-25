-- Everything tsuki keeps. Columns named "sealed" are encrypted by vault/.

CREATE TABLE IF NOT EXISTS vault (
  id      INTEGER PRIMARY KEY CHECK (id = 1), -- there is one vault
  salt    BLOB NOT NULL,
  rounds  INTEGER NOT NULL,
  wrapped BLOB NOT NULL
);

CREATE TABLE IF NOT EXISTS notes (
  id         INTEGER PRIMARY KEY AUTOINCREMENT, -- a deleted id is never reused
  sealed     BLOB NOT NULL,                     -- title, tag and body
  pinned     INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,                  -- Unix seconds
  deleted_at INTEGER                            -- set while a delete can be undone
);

CREATE TABLE IF NOT EXISTS images (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  mime       TEXT NOT NULL,
  sealed     BLOB NOT NULL,
  created_at INTEGER NOT NULL
);
