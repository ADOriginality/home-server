-- Per user watch progress (Continue Watching, resume, watched state).
CREATE TABLE watch_progress (
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    media_file_id INTEGER NOT NULL REFERENCES media_files (id) ON DELETE CASCADE,
    position_s    REAL    NOT NULL DEFAULT 0,
    duration_s    REAL,
    completed     INTEGER NOT NULL DEFAULT 0,
    updated_at    TEXT    NOT NULL,
    PRIMARY KEY (user_id, media_file_id)
);
CREATE INDEX watch_progress_recent ON watch_progress (user_id, updated_at);
