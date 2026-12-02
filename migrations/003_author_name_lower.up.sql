CREATE INDEX IF NOT EXISTS idx_authors_name_lower ON authors (lower(name));
DROP INDEX IF EXISTS idx_authors_name;