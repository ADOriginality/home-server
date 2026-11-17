-- Profiles: several people (grown ups and kids) under one sign in, like
-- streaming apps. Progress and My List belong to a profile; kids rules
-- for titles belong to the account that manages its kids profiles.
CREATE TABLE profiles (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    kids       INTEGER NOT NULL DEFAULT 0 CHECK (kids IN (0, 1)),
    -- Highest ratings a kids profile sees: little (G, TV-Y), kids (adds
    -- TV-Y7, TV-G), older (adds PG, TV-PG), teen (adds PG-13, TV-14).
    maturity   TEXT    NOT NULL DEFAULT 'kids' CHECK (maturity IN ('little', 'kids', 'older', 'teen')),
    color      INTEGER NOT NULL DEFAULT 0,
    pin_hash   TEXT,
    created_at TEXT    NOT NULL
);
CREATE UNIQUE INDEX profiles_name ON profiles (user_id, name COLLATE NOCASE);

-- Every existing account becomes one profile with the same name (kids
-- accounts become kids profiles).
INSERT INTO profiles (user_id, name, kids, color, created_at)
    SELECT id, username, kids, id % 8, created_at FROM users;

CREATE TABLE watch_progress_p (
    profile_id    INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    media_file_id INTEGER NOT NULL REFERENCES media_files (id) ON DELETE CASCADE,
    position_s    REAL    NOT NULL DEFAULT 0,
    duration_s    REAL,
    completed     INTEGER NOT NULL DEFAULT 0,
    updated_at    TEXT    NOT NULL,
    PRIMARY KEY (profile_id, media_file_id)
);
INSERT INTO watch_progress_p (profile_id, media_file_id, position_s, duration_s, completed, updated_at)
    SELECT p.id, w.media_file_id, w.position_s, w.duration_s, w.completed, w.updated_at
    FROM watch_progress w JOIN profiles p ON p.user_id = w.user_id;
DROP TABLE watch_progress;
ALTER TABLE watch_progress_p RENAME TO watch_progress;
CREATE INDEX watch_progress_recent ON watch_progress (profile_id, updated_at);

CREATE TABLE my_list_p (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    added_at   TEXT    NOT NULL,
    PRIMARY KEY (profile_id, title_id)
);
INSERT INTO my_list_p (profile_id, title_id, added_at)
    SELECT p.id, l.title_id, l.added_at FROM my_list l JOIN profiles p ON p.user_id = l.user_id;
DROP TABLE my_list;
ALTER TABLE my_list_p RENAME TO my_list;

-- Per account "always allow / always hide for kids" choices. The old
-- library wide choices carry over to every account.
CREATE TABLE kids_titles (
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    rule     TEXT    NOT NULL CHECK (rule IN ('allow', 'deny')),
    PRIMARY KEY (user_id, title_id)
);
INSERT INTO kids_titles (user_id, title_id, rule)
    SELECT u.id, t.id, t.kids_override FROM titles t, users u WHERE t.kids_override IS NOT NULL;

-- The profile a signed in device is watching as.
ALTER TABLE sessions ADD COLUMN profile_id INTEGER REFERENCES profiles (id) ON DELETE SET NULL;
