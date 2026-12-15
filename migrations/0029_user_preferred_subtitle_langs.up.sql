-- Migration 0029: per-user preferred subtitle languages.
-- Comma-separated ISO codes in priority order (e.g. "zh,en"); empty
-- means unset and lets players fall back to locale/default tracks.
ALTER TABLE users ADD COLUMN preferred_subtitle_langs TEXT NOT NULL DEFAULT '';
