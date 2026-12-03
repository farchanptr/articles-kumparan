# Articles Service

REST API for creating, editing, listing, and searching articles in Go and PostgreSQL without an ORM.

## Stack & Project Layout

- Go 1.26.3 with Fiber v2 and Swaggo
- PostgreSQL 16 via `database/sql` and `github.com/lib/pq`
- `golang-migrate/migrate/v4` for SQL migrations

Directories:
- `app/`: entrypoint, config loading, DB pool setup, and graceful shutdown
- `domain/`: models, request/response structs, repository and usecase interfaces
- `articles/repository/sql/`: raw SQL queries against PostgreSQL
- `articles/usecase/`: validation, cursor pagination, and business logic
- `articles/delivery/http/`: Fiber router and handlers
- `migrations/`: schema and index SQL files
- `cmd/seed/`: 1,000,000-row dataset seeder using `pq.CopyIn`

## Endpoints

Base path in `config.yaml` is `/api`:

- `POST /api/articles` - create an article (`author_id`, `title`, `body`)
- `GET /api/articles` - list articles newest first (optional `query`, `author`, `cursor`, `limit`)
- `GET /api/articles/:id` - fetch a single article by ID
- `PATCH /api/articles/:id` - update `title` and/or `body` with optimistic locking (`version`)
- `GET /swagger/*` - Swagger UI

## Design Notes & Trade-offs

### Duplicate author names
`authors.name` is not unique, so `GET /api/articles?author=<name>` resolves all matching `authors.id` values with `WHERE lower(name) = lower($1)` (backed by `idx_authors_name_lower`) and filters articles across all of them rather than picking one arbitrarily. If no author matches, the usecase returns an empty list immediately without querying `articles`.

When `FindAuthorIDsByName` returns a single `author_id`, the repository emits `a.author_id = $N` so Postgres can use `idx_articles_author_created (author_id, created_at DESC, id DESC)` directly without sorting. When multiple authors share the same name, it falls back to `a.author_id = ANY($N)` and sorts the merged rows.

### Mixed Indonesian and English search
Because articles mix Indonesian and English without a language column, the stored generated `tsvector` column (`search`) uses the `simple` dictionary indexed with GIN (`idx_articles_search`) and `plainto_tsquery('simple', $1)`. Stemming with an English or Indonesian dictionary would mangle words from the other language. The trade-off is exact token matching with no stemming or typo tolerance.

### Pagination, skew, and concurrency
- Pagination uses keyset cursors on `(a.created_at, a.id) < ($1, $2)` encoded as base64url JSON instead of `OFFSET`.
- The composite index `(author_id, created_at DESC, id DESC)` keeps both the 30% syndication author and long-tail authors under 0.3 ms for top-N reads.
- Updates enforce `WHERE id = $1 AND version = $4`, increment `version`, update `updated_at`, and leave `created_at` untouched. Conflicting edits return `409 Conflict`.
- `*sql.DB` is configured with `MaxOpenConns=25`, `MaxIdleConns=25`, `ConnMaxLifetime=5m`, and `ConnMaxIdleTime=2m`, paired with Fiber read/write/idle timeouts from `config.yaml`.
- At 50M rows with 100:1 bursty reads, the `kubernetes` plan below shows that Postgres GIN indexes do not preserve `created_at` ordering, so rare-term searches with `ORDER BY created_at DESC LIMIT N` can cause the planner to scan `idx_articles_created` instead of GIN. In production at that scale, the next steps would be range partitioning `articles` by `created_at` (or moving FTS to OpenSearch/Typesense) and putting a short-TTL cache or `singleflight` layer in front of `GET /api/articles`.

## Running Locally

Start Postgres:
```bash
docker compose up -d
```

Run tests:
```bash
go test -v ./...
```

Seed 1,000,000 articles:
```bash
go run ./cmd/seed
```

Start the server:
```bash
go run ./app
```

## Query Plans (1,000,000 Articles)

Test environment and dataset:
- Host: AMD Ryzen 7 8845HS w/ Radeon 780M Graphics (8 cores / 16 threads), 23.26 GB RAM
- Docker Engine: 16 CPUs, 11.32 GiB RAM running `postgres:16`
- Counts: `14,006` authors (1 syndication author `"Kumparan Wire"`, 5 distinct IDs named `"Budi Santoso"`, 14,000 long-tail authors), `1,000,000` articles (`300,000` on `author-syndication-001`, `250` across `"Budi Santoso"`, `699,750` across long-tail authors)
- `ANALYZE authors; ANALYZE articles;` ran before capturing plans.

### 1. Unfiltered list

```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=0.72..5.89 rows=11 width=300) (actual time=0.223..0.555 rows=11 loops=1)
   Buffers: shared hit=28 read=10
   ->  Nested Loop  (cost=0.72..469608.92 rows=1000043 width=300) (actual time=0.221..0.551 rows=11 loops=1)
         Buffers: shared hit=28 read=10
         ->  Index Scan using idx_articles_created on articles a  (cost=0.42..440711.23 rows=1000043 width=283) (actual time=0.048..0.256 rows=11 loops=1)
               Buffers: shared hit=4 read=10
         ->  Memoize  (cost=0.30..0.31 rows=1 width=34) (actual time=0.026..0.026 rows=1 loops=11)
               Cache Key: a.author_id
               Cache Mode: logical
               Hits: 3  Misses: 8  Evictions: 0  Overflows: 0  Memory Usage: 2kB
               Buffers: shared hit=24
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..0.30 rows=1 width=34) (actual time=0.015..0.015 rows=1 loops=8)
                     Index Cond: (id = a.author_id)
                     Buffers: shared hit=24
 Planning:
   Buffers: shared hit=117 read=8
 Planning Time: 1.717 ms
 Execution Time: 0.872 ms
```

### 2. Large author (30% of table, 300,000 rows)

```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.author_id = 'author-syndication-001'
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=0.71..13.00 rows=11 width=300) (actual time=0.059..0.231 rows=11 loops=1)
   Buffers: shared hit=9 read=8
   ->  Nested Loop  (cost=0.71..332495.32 rows=297513 width=300) (actual time=0.058..0.230 rows=11 loops=1)
         Buffers: shared hit=9 read=8
         ->  Index Scan using idx_articles_author_created on articles a  (cost=0.42..328768.10 rows=297513 width=283) (actual time=0.040..0.205 rows=11 loops=1)
               Index Cond: (author_id = 'author-syndication-001'::text)
               Buffers: shared hit=6 read=8
         ->  Materialize  (cost=0.29..8.31 rows=1 width=34) (actual time=0.002..0.002 rows=1 loops=11)
               Buffers: shared hit=3
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..8.30 rows=1 width=34) (actual time=0.014..0.014 rows=1 loops=1)
                     Index Cond: (id = 'author-syndication-001'::text)
                     Buffers: shared hit=3
 Planning:
   Buffers: shared hit=245
 Planning Time: 0.818 ms
 Execution Time: 0.269 ms
```

### 3. Long-tail author and duplicate author name

Long-tail single author (`author-tail-00001`, 52 rows):
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.author_id = 'author-tail-00001'
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=0.71..37.26 rows=11 width=300) (actual time=0.105..0.192 rows=11 loops=1)
   Buffers: shared hit=1 read=16
   ->  Nested Loop  (cost=0.71..183.48 rows=55 width=300) (actual time=0.105..0.190 rows=11 loops=1)
         Buffers: shared hit=1 read=16
         ->  Index Scan using idx_articles_author_created on articles a  (cost=0.42..174.49 rows=55 width=283) (actual time=0.073..0.154 rows=11 loops=1)
               Index Cond: (author_id = 'author-tail-00001'::text)
               Buffers: shared hit=1 read=13
         ->  Materialize  (cost=0.29..8.31 rows=1 width=34) (actual time=0.003..0.003 rows=1 loops=11)
               Buffers: shared read=3
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..8.30 rows=1 width=34) (actual time=0.026..0.026 rows=1 loops=1)
                     Index Cond: (id = 'author-tail-00001'::text)
                     Buffers: shared read=3
 Planning:
   Buffers: shared hit=211 read=34
 Planning Time: 0.831 ms
 Execution Time: 0.225 ms
```

Duplicate author name (`Budi Santoso`, 5 distinct `authors.id`, 250 rows):
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.author_id = ANY(ARRAY['author-dup-001','author-dup-002','author-dup-003','author-dup-004','author-dup-005']::text[])
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=1301.92..1301.95 rows=11 width=300) (actual time=3.653..3.656 rows=11 loops=1)
   Buffers: shared hit=247 read=139
   ->  Sort  (cost=1301.92..1302.60 rows=273 width=300) (actual time=3.652..3.654 rows=11 loops=1)
         Sort Key: a.created_at DESC, a.id DESC
         Sort Method: top-N heapsort  Memory: 30kB
         Buffers: shared hit=247 read=139
         ->  Hash Join  (cost=432.56..1295.83 rows=273 width=300) (actual time=3.304..3.590 rows=250 loops=1)
               Hash Cond: (a.author_id = au.id)
               Buffers: shared hit=241 read=139
               ->  Index Scan using idx_articles_author_created on articles a  (cost=0.42..862.98 rows=273 width=283) (actual time=0.021..0.265 rows=250 loops=1)
                     Index Cond: (author_id = ANY ('{author-dup-001,author-dup-002,author-dup-003,author-dup-004,author-dup-005}'::text[]))
                     Buffers: shared hit=239 read=24
               ->  Hash  (cost=257.06..257.06 rows=14006 width=34) (actual time=3.219..3.220 rows=14006 loops=1)
                     Buckets: 16384  Batches: 1  Memory Usage: 1059kB
                     Buffers: shared hit=2 read=115
                     ->  Seq Scan on authors au  (cost=0.00..257.06 rows=14006 width=34) (actual time=0.003..1.415 rows=14006 loops=1)
                           Buffers: shared hit=2 read=115
 Planning:
   Buffers: shared hit=24 read=7
 Planning Time: 0.268 ms
 Execution Time: 3.709 ms
```

### 4. Keyword search

Common keyword (`indonesia`, ~438k matches):
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.search @@ plainto_tsquery('simple', 'indonesia')
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=0.72..12.19 rows=11 width=300) (actual time=0.017..0.081 rows=11 loops=1)
   Buffers: shared hit=47
   ->  Nested Loop  (cost=0.72..458103.85 rows=439319 width=300) (actual time=0.016..0.079 rows=11 loops=1)
         Buffers: shared hit=47
         ->  Index Scan using idx_articles_created on articles a  (cost=0.42..443211.34 rows=439319 width=283) (actual time=0.009..0.035 rows=11 loops=1)
               Filter: (search @@ '''indonesia'''::tsquery)
               Rows Removed by Filter: 12
               Buffers: shared hit=26
         ->  Memoize  (cost=0.30..0.31 rows=1 width=34) (actual time=0.004..0.004 rows=1 loops=11)
               Cache Key: a.author_id
               Cache Mode: logical
               Hits: 4  Misses: 7  Evictions: 0  Overflows: 0  Memory Usage: 2kB
               Buffers: shared hit=21
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..0.30 rows=1 width=34) (actual time=0.005..0.005 rows=1 loops=7)
                     Index Cond: (id = a.author_id)
                     Buffers: shared hit=21
 Planning:
   Buffers: shared hit=30 read=14
 Planning Time: 0.567 ms
 Execution Time: 0.108 ms
```

Rare keyword (`kubernetes`, 1 match):
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.search @@ plainto_tsquery('simple', 'kubernetes')
ORDER BY a.created_at DESC, a.id DESC
LIMIT 11;
```
```text
 Limit  (cost=0.71..980.76 rows=11 width=300) (actual time=2240.026..3293.569 rows=1 loops=1)
   Buffers: shared hit=146976 read=859381 written=15183
   ->  Nested Loop  (cost=0.71..445475.84 rows=5000 width=300) (actual time=2240.024..3293.566 rows=1 loops=1)
         Buffers: shared hit=146976 read=859381 written=15183
         ->  Index Scan using idx_articles_created on articles a  (cost=0.42..443211.34 rows=5000 width=283) (actual time=2239.931..3293.470 rows=1 loops=1)
               Filter: (search @@ '''kubernetes'''::tsquery)
               Rows Removed by Filter: 999999
               Buffers: shared hit=146976 read=859378 written=15183
         ->  Index Scan using authors_pkey on authors au  (cost=0.29..0.45 rows=1 width=34) (actual time=0.035..0.036 rows=1 loops=1)
               Index Cond: (id = a.author_id)
               Buffers: shared read=3
 Planning:
   Buffers: shared hit=17
 Planning Time: 0.210 ms
 Execution Time: 3293.586 ms
```
Note: because `kubernetes` is not in `pg_stats` MCE, Postgres estimates `5000` rows (0.5% default selectivity) and scans `idx_articles_created` looking for 11 matches, hitting 999,999 non-matching rows. With `SET LOCAL enable_indexscan = off`, it picks `Bitmap Index Scan on idx_articles_search` and finishes in `2.267 ms` (`122` buffers).

## AI Usage & Failure Note

I used Gemini/Antigravity to help clean up the `main.go` boilerplate for Postgres + Fiber, write initial repository/usecase/handler implementations and unit tests, generate the 1M-row seeder, and run the `EXPLAIN` checks.

### Real AI failure

**Prompt excerpt:**
```text
Explain what this problem is and help me fix it: cannot use &DBArticleRepository{…} (value of type *DBArticleRepository) as domain.ArticlesDBRepository value in return statement: *DBArticleRepository does not implement domain.ArticlesDBRepository (missing method FindAuthorIDsByName) @[d:\Random\backend-article\articles\repository\sql\articles.go:L14]
```

**AI's initial generated code (`articles/repository/sql/articles.go`):**
```go
	if len(p.AuthorIDs) > 0 {
		args = append(args, pq.Array(p.AuthorIDs))
		conditions = append(conditions, fmt.Sprintf("a.author_id = ANY($%d)", len(args)))
	}
```

**Evidence it was wrong (raw `EXPLAIN (ANALYZE, BUFFERS)` output before the fix):**

On the 30% syndication author (`author-syndication-001`), Postgres skipped `idx_articles_author_created`, scanned `idx_articles_created`, and filtered rows one by one (`Rows Removed by Filter: 13`):
```text
 Limit  (cost=0.72..17.48 rows=11 width=300) (actual time=0.026..0.256 rows=11 loops=1)
   Buffers: shared hit=17 read=13
   ->  Nested Loop  (cost=0.72..453320.10 rows=297546 width=300) (actual time=0.025..0.255 rows=11 loops=1)
         Buffers: shared hit=17 read=13
         ->  Index Scan using idx_articles_created on articles a  (cost=0.42..441961.29 rows=297546 width=283) (actual time=0.014..0.235 rows=11 loops=1)
               Filter: (author_id = ANY ('{author-syndication-001}'::text[]))
               Rows Removed by Filter: 13
               Buffers: shared hit=14 read=13
         ->  Memoize  (cost=0.30..0.32 rows=1 width=34) (actual time=0.001..0.001 rows=1 loops=11)
               Cache Key: a.author_id
               Cache Mode: logical
               Hits: 10  Misses: 1  Evictions: 0  Overflows: 0  Memory Usage: 1kB
               Buffers: shared hit=3
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..0.31 rows=1 width=34) (actual time=0.008..0.008 rows=1 loops=1)
                     Index Cond: (id = a.author_id)
                     Buffers: shared hit=3
 Planning:
   Buffers: shared hit=16
 Planning Time: 0.202 ms
 Execution Time: 0.456 ms
```

On a long-tail author (`author-tail-00001`), Postgres could not use `idx_articles_author_created` in sort order because of `= ANY(...)`, so it added a `Sort (top-N heapsort)` node and touched 218 buffers (`169` hit + `49` read):
```text
 Limit  (cost=532.35..532.38 rows=11 width=300) (actual time=0.472..0.474 rows=11 loops=1)
   Buffers: shared hit=169 read=49
   ->  Sort  (cost=532.35..532.49 rows=55 width=300) (actual time=0.472..0.472 rows=11 loops=1)
         Sort Key: a.created_at DESC, a.id DESC
         Sort Method: top-N heapsort  Memory: 30kB
         Buffers: shared hit=169 read=49
         ->  Nested Loop  (cost=0.71..531.13 rows=55 width=300) (actual time=0.028..0.436 rows=52 loops=1)
               Buffers: shared hit=163 read=49
               ->  Index Scan using idx_articles_author_created on articles a  (cost=0.42..174.49 rows=55 width=283) (actual time=0.023..0.258 rows=52 loops=1)
                     Index Cond: (author_id = ANY ('{author-tail-00001}'::text[]))
                     Buffers: shared hit=7 read=49
               ->  Index Scan using authors_pkey on authors au  (cost=0.29..6.48 rows=1 width=34) (actual time=0.003..0.003 rows=1 loops=52)
                     Index Cond: (id = a.author_id)
                     Buffers: shared hit=156
 Planning:
   Buffers: shared hit=16
 Planning Time: 0.147 ms
 Execution Time: 0.484 ms
```

**What I did instead:**
Updated `DBArticleRepository.List` in `articles/repository/sql/articles.go` to emit `=` when a single author ID is matched, and only use `= ANY(...)` when multiple authors share the same name:
```go
	if len(p.AuthorIDs) == 1 {
		args = append(args, p.AuthorIDs[0])
		conditions = append(conditions, fmt.Sprintf("a.author_id = $%d", len(args)))
	} else if len(p.AuthorIDs) > 1 {
		args = append(args, pq.Array(p.AuthorIDs))
		conditions = append(conditions, fmt.Sprintf("a.author_id = ANY($%d)", len(args)))
	}
```
With that change (see the updated `EXPLAIN` plans in sections 2 and 3 above), Postgres scans `idx_articles_author_created` directly with no sort (`0.269 ms` on the 30% author, `0.225 ms` on the long-tail author, `17` buffers each).
