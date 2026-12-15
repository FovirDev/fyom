-- Migration 0028: per-user preferred audio languages.
-- Comma-separated ISO codes in priority order (e.g. "ja,en"); empty
-- means unset and lets players fall back to origin/default tracks.
ALTER TABLE users ADD COLUMN preferred_audio_langs TEXT NOT NULL DEFAULT '';
