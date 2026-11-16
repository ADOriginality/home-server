-- TMDB metadata (Phase 2). Image paths are relative to the drive root,
-- e.g. data/images/posters/movie-603.jpg.
ALTER TABLE titles ADD COLUMN metadata_status TEXT NOT NULL DEFAULT 'pending'
    CHECK (metadata_status IN ('pending', 'matched', 'unmatched', 'error'));
ALTER TABLE titles ADD COLUMN metadata_error TEXT;
ALTER TABLE titles ADD COLUMN cast_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE titles ADD COLUMN runtime_min INTEGER;
ALTER TABLE titles ADD COLUMN tagline TEXT;
CREATE INDEX titles_metadata ON titles (metadata_status, metadata_fetched_at);
