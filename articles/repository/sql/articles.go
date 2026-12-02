package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/farchanptr/articles-kumparan/constant"
	"github.com/farchanptr/articles-kumparan/domain"
	"github.com/lib/pq"
)

type DBArticleRepository struct {
	Conn *sql.DB
}

func NewSQLArticleRepository(db *sql.DB) domain.ArticlesDBRepository {
	return &DBArticleRepository{Conn: db}
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanArticle(s rowScanner) (domain.MasterArticles, error) {
	var res domain.MasterArticles
	err := s.Scan(
		&res.ID,
		&res.AuthorID,
		&res.AuthorName,
		&res.Title,
		&res.Body,
		&res.Version,
		&res.CreatedAt,
		&res.UpdatedAt,
	)
	return res, err
}

func (r *DBArticleRepository) Insert(ctx context.Context, a domain.MasterArticles) (domain.MasterArticles, error) {
	const query = `
		WITH inserted AS (
			INSERT INTO articles (id, author_id, title, body)
			VALUES ($1, $2, $3, $4)
			RETURNING id, author_id, title, body, version, created_at, updated_at
		)
		SELECT i.id, i.author_id, au.name, i.title, i.body, i.version, i.created_at, i.updated_at
		FROM inserted i
		JOIN authors au ON au.id = i.author_id`

	res, err := scanArticle(r.Conn.QueryRowContext(ctx, query, a.ID, a.AuthorID, a.Title, a.Body))
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23503" {
			return domain.MasterArticles{}, constant.ErrInvalidInput
		}
		return domain.MasterArticles{}, err
	}

	return res, nil
}

func (r *DBArticleRepository) GetByID(ctx context.Context, id string) (domain.MasterArticles, error) {
	const query = `
		SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
		FROM articles a
		JOIN authors au ON au.id = a.author_id
		WHERE a.id = $1`

	res, err := scanArticle(r.Conn.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.MasterArticles{}, constant.ErrNotFound
		}
		return domain.MasterArticles{}, err
	}

	return res, nil
}

func (r *DBArticleRepository) Update(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
	const query = `
		WITH updated AS (
			UPDATE articles
			SET title = COALESCE($2, title),
				body = COALESCE($3, body),
				version = version + 1,
				updated_at = now()
			WHERE id = $1 AND version = $4
			RETURNING id, author_id, title, body, version, created_at, updated_at
		)
		SELECT u.id, u.author_id, au.name, u.title, u.body, u.version, u.created_at, u.updated_at
		FROM updated u
		JOIN authors au ON au.id = u.author_id`

	res, err := scanArticle(r.Conn.QueryRowContext(ctx, query, in.ID, in.Title, in.Body, in.Version))
	if err == nil {
		return res, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.MasterArticles{}, err
	}

	var exists bool
	if qErr := r.Conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM articles WHERE id = $1)`, in.ID).Scan(&exists); qErr != nil {
		return domain.MasterArticles{}, qErr
	}
	if !exists {
		return domain.MasterArticles{}, constant.ErrNotFound
	}
	return domain.MasterArticles{}, constant.ErrVersionConflict
}

func (r *DBArticleRepository) List(ctx context.Context, p domain.ListParams) ([]domain.MasterArticles, error) {
	var (
		conditions []string
		args       []any
	)

	if p.Query != "" {
		args = append(args, p.Query)
		conditions = append(conditions, fmt.Sprintf("a.search @@ plainto_tsquery('simple', $%d)", len(args)))
	}

	if len(p.AuthorIDs) == 1 {
		args = append(args, p.AuthorIDs[0])
		conditions = append(conditions, fmt.Sprintf("a.author_id = $%d", len(args)))
	} else if len(p.AuthorIDs) > 1 {
		args = append(args, pq.Array(p.AuthorIDs))
		conditions = append(conditions, fmt.Sprintf("a.author_id = ANY($%d)", len(args)))
	}

	if p.After != nil {
		args = append(args, p.After.CreatedAt, p.After.ID)
		conditions = append(conditions, fmt.Sprintf("(a.created_at, a.id) < ($%d, $%d)", len(args)-1, len(args)))
	}

	query := `
		SELECT a.id, a.author_id, au.name, a.title, a.body, a.version, a.created_at, a.updated_at
		FROM articles a
		JOIN authors au ON au.id = a.author_id`

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " ORDER BY a.created_at DESC, a.id DESC"

	if p.Limit > 0 {
		args = append(args, p.Limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}

	rows, err := r.Conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	articles := make([]domain.MasterArticles, 0)
	for rows.Next() {
		item, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		articles = append(articles, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *DBArticleRepository) FindAuthorIDsByName(ctx context.Context, name string) ([]string, error) {
	const query = `
		SELECT id
		FROM authors
		WHERE lower(name) = lower($1)`

	rows, err := r.Conn.QueryContext(ctx, query, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return ids, nil
}

