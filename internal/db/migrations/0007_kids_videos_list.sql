-- Kids accounts, ratings, the Videos section and My List.

-- US certification from TMDB: G, PG, PG-13, R, NC-17 for movies;
-- TV-Y, TV-Y7, TV-G, TV-PG, TV-14, TV-MA for shows. NULL = unknown.
ALTER TABLE titles ADD COLUMN certification TEXT;
-- Admin decision that beats the rating: 'allow' or 'deny' for kids.
ALTER TABLE titles ADD COLUMN kids_override TEXT CHECK (kids_override IN ('allow', 'deny'));
-- 1 for collections under Media/Videos/Kids: shown to kids although unrated.
ALTER TABLE titles ADD COLUMN kids_folder INTEGER NOT NULL DEFAULT 0;
-- 'library' (movies and shows) or 'videos' (Media/Videos collections).
ALTER TABLE titles ADD COLUMN section TEXT NOT NULL DEFAULT 'library';
CREATE INDEX titles_section ON titles (section, kind);

-- Kids accounts only ever see kid-safe titles.
ALTER TABLE users ADD COLUMN kids INTEGER NOT NULL DEFAULT 0 CHECK (kids IN (0, 1));

CREATE TABLE my_list (
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    added_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, title_id)
);

-- Fetch matched titles again so they pick up their ratings.
UPDATE titles SET metadata_status = 'pending' WHERE metadata_status = 'matched';
