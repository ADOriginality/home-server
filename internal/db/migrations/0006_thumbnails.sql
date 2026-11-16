-- Frame grabs from each video (data/images/thumbs/<id>.jpg), used for
-- tiles, episode rows and the hero when TMDB has no artwork.
-- NULL = not made yet; '' = could not be made (not retried until the
-- file changes).
ALTER TABLE media_files ADD COLUMN thumb_path TEXT;
