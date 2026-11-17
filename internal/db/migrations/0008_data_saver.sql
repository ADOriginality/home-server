-- Data saver copies: small 480p MP4s made in the background for watching
-- away from home or on mobile data. status 'original' means the file is
-- already small enough to stream as is.
CREATE TABLE saver_copies (
    file_id      INTEGER PRIMARY KEY REFERENCES media_files (id) ON DELETE CASCADE,
    status       TEXT    NOT NULL CHECK (status IN ('ready', 'original', 'error')),
    rel_path     TEXT,
    size         INTEGER NOT NULL DEFAULT 0,
    source_size  INTEGER NOT NULL,
    source_mtime INTEGER NOT NULL,
    error        TEXT,
    created_at   TEXT    NOT NULL
);
