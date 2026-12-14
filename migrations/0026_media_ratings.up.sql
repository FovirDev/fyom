-- Migration 0026: per-source ratings detail from NFO <ratings>.
-- JSON array of {name, max, value, votes, default}; empty when unknown.
ALTER TABLE media_items ADD COLUMN ratings TEXT NOT NULL DEFAULT '';
