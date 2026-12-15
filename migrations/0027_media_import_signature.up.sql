-- Migration 0027: importer change-detection signature per media item.
-- Hash over NFO/video/artwork file stats; equal signature on re-scan
-- means the item is unchanged and its row is not rewritten.
ALTER TABLE media_items ADD COLUMN import_signature TEXT NOT NULL DEFAULT '';
