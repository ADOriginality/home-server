-- Daily screen time for kids profiles: a limit per profile (0 = none) and
-- the seconds watched per profile per day.
ALTER TABLE profiles ADD COLUMN daily_minutes INTEGER NOT NULL DEFAULT 0 CHECK (daily_minutes >= 0);

CREATE TABLE screen_time (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    day        TEXT    NOT NULL, -- local date, YYYY-MM-DD
    seconds    REAL    NOT NULL DEFAULT 0,
    PRIMARY KEY (profile_id, day)
);
