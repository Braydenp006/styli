-- 1 when the note's first non-blank line is the itinerarium marker, so the
-- Itinerarium pane can list it without reading every note.
-- Existing rows get 0 until the next Reindex sets them.
ALTER TABLE groups ADD COLUMN itinerarium INTEGER NOT NULL DEFAULT 0;
