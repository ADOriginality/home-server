-- Library tables (docs/LAUNCH.md "Data model and API").
-- library_key ties a title to its folder (or loose file) on the drive,
-- relative to the drive root, so rescans update the same row.
CREATE TABLE titles (
    id                  INTEGER PRIMARY KEY,
    kind                TEXT    NOT NULL CHECK (kind IN ('movie', 'show')),
    library_key         TEXT    NOT NULL UNIQUE,
    tmdb_id             INTEGER,
    name                TEXT    NOT NULL,
    sort_name           TEXT    NOT NULL,
    year                INTEGER,
    overview            TEXT,
    rating              REAL,
    genres              TEXT    NOT NULL DEFAULT '[]',
    poster_path         TEXT,
    backdrop_path       TEXT,
    metadata_fetched_at TEXT,
    added_at            TEXT    NOT NULL
);
CREATE INDEX titles_kind_sort ON titles (kind, sort_name);
CREATE INDEX titles_added ON titles (added_at);

CREATE TABLE seasons (
    id            INTEGER PRIMARY KEY,
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    name          TEXT,
    poster_path   TEXT,
    UNIQUE (title_id, season_number)
);

CREATE TABLE episodes (
    id             INTEGER PRIMARY KEY,
    season_id      INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    episode_number INTEGER NOT NULL,
    episode_end    INTEGER NOT NULL,
    name           TEXT,
    overview       TEXT,
    still_path     TEXT,
    air_date       TEXT,
    UNIQUE (season_id, episode_number)
);

-- One row per video file. title_id is set for movies and episodes (the
-- show); episode_id only for episodes. Files the parser could not place
-- keep both NULL and explain why in parse_error.
CREATE TABLE media_files (
    id              INTEGER PRIMARY KEY,
    title_id        INTEGER REFERENCES titles (id) ON DELETE SET NULL,
    episode_id      INTEGER REFERENCES episodes (id) ON DELETE SET NULL,
    rel_path        TEXT    NOT NULL UNIQUE,
    size            INTEGER NOT NULL,
    mtime           INTEGER NOT NULL,
    part            INTEGER NOT NULL DEFAULT 0,
    is_extra        INTEGER NOT NULL DEFAULT 0,
    parse_error     TEXT,
    duration_s      REAL,
    video_codec     TEXT,
    audio_codecs    TEXT    NOT NULL DEFAULT '[]',
    width           INTEGER,
    height          INTEGER,
    bitrate         INTEGER,
    subtitle_tracks TEXT    NOT NULL DEFAULT '[]',
    probe_json      TEXT,
    probe_error     TEXT,
    added_at        TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL
);
CREATE INDEX media_files_title ON media_files (title_id);
CREATE INDEX media_files_episode ON media_files (episode_id);

CREATE TABLE jobs (
    id          INTEGER PRIMARY KEY,
    type        TEXT NOT NULL CHECK (type IN ('scan', 'metadata', 'import', 'mobile_copy')),
    status      TEXT NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    progress    REAL NOT NULL DEFAULT 0,
    payload     TEXT NOT NULL DEFAULT '{}',
    error       TEXT,
    created_at  TEXT NOT NULL,
    started_at  TEXT,
    finished_at TEXT
);
CREATE INDEX jobs_created ON jobs (created_at);
