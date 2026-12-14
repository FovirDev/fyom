-- Migration 0026 down: drop per-source ratings column.
ALTER TABLE media_items DROP COLUMN ratings;
