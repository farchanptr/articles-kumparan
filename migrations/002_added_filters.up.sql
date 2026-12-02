ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS version    INT         NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS search TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(body, ''))
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_authors_name
    ON authors (name);

CREATE INDEX IF NOT EXISTS idx_articles_created
    ON articles (created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_articles_author_created
    ON articles (author_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_articles_search
    ON articles USING GIN (search);