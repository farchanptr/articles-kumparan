package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/farchanptr/articles-kumparan/constant"
	"github.com/farchanptr/articles-kumparan/domain"
	"github.com/google/uuid"
)

const (
	defaultLimit = 10
	maxLimit     = 100
)

type articlesUseCase struct {
	repo           domain.ArticlesDBRepository
	contextTimeout time.Duration
}

func NewArticleUsecase(repo domain.ArticlesDBRepository, timeout time.Duration) domain.ArticlesUseCase {
	return &articlesUseCase{
		repo:           repo,
		contextTimeout: timeout,
	}
}

func (u *articlesUseCase) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if u.contextTimeout > 0 {
		return context.WithTimeout(ctx, u.contextTimeout)
	}
	return ctx, func() {}
}

func encodeCursor(c domain.Cursor) (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(token string) (*domain.Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, constant.ErrInvalidCursor
	}
	var c domain.Cursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, constant.ErrInvalidCursor
	}
	if c.CreatedAt.IsZero() || strings.TrimSpace(c.ID) == "" {
		return nil, constant.ErrInvalidCursor
	}
	return &c, nil
}

func (u *articlesUseCase) GetArticles(ctx context.Context, filter domain.ArticlesFilter) (domain.ArticlesPage, error) {
	c, cancel := u.withTimeout(ctx)
	defer cancel()

	limit := filter.Limit
	if limit <= 0 {
		limit = defaultLimit
	} else if limit > maxLimit {
		limit = maxLimit
	}

	var authorIDs []string
	author := strings.TrimSpace(filter.Author)
	if author != "" {
		ids, err := u.repo.FindAuthorIDsByName(c, author)
		if err != nil {
			return domain.ArticlesPage{}, err
		}
		if len(ids) == 0 {
			return domain.ArticlesPage{Items: []domain.MasterArticles{}}, nil
		}
		authorIDs = ids
	}

	var after *domain.Cursor
	cursorToken := strings.TrimSpace(filter.Cursor)
	if cursorToken != "" {
		decoded, err := decodeCursor(cursorToken)
		if err != nil {
			return domain.ArticlesPage{}, err
		}
		after = decoded
	}

	items, err := u.repo.List(c, domain.ListParams{
		Query:     strings.TrimSpace(filter.Query),
		AuthorIDs: authorIDs,
		After:     after,
		Limit:     limit + 1,
	})
	if err != nil {
		return domain.ArticlesPage{}, err
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		encoded, err := encodeCursor(domain.Cursor{
			CreatedAt: last.CreatedAt,
			ID:        last.ID,
		})
		if err != nil {
			return domain.ArticlesPage{}, err
		}
		nextCursor = encoded
	}

	if items == nil {
		items = []domain.MasterArticles{}
	}

	return domain.ArticlesPage{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func (u *articlesUseCase) GetArticle(ctx context.Context, id string) (domain.MasterArticles, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.MasterArticles{}, constant.ErrInvalidInput
	}

	c, cancel := u.withTimeout(ctx)
	defer cancel()

	return u.repo.GetByID(c, id)
}

func (u *articlesUseCase) CreateArticle(ctx context.Context, in domain.CreateArticleInput) (domain.MasterArticles, error) {
	authorID := strings.TrimSpace(in.AuthorID)
	title := strings.TrimSpace(in.Title)
	if authorID == "" || title == "" {
		return domain.MasterArticles{}, constant.ErrInvalidInput
	}

	c, cancel := u.withTimeout(ctx)
	defer cancel()

	return u.repo.Insert(c, domain.MasterArticles{
		ID:       uuid.NewString(),
		AuthorID: authorID,
		Title:    title,
		Body:     in.Body,
	})
}

func (u *articlesUseCase) EditArticle(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
	in.ID = strings.TrimSpace(in.ID)
	if in.ID == "" || in.Version < 1 {
		return domain.MasterArticles{}, constant.ErrInvalidInput
	}
	if in.Title == nil && in.Body == nil {
		return domain.MasterArticles{}, constant.ErrInvalidInput
	}
	if in.Title != nil {
		trimmed := strings.TrimSpace(*in.Title)
		if trimmed == "" {
			return domain.MasterArticles{}, constant.ErrInvalidInput
		}
		in.Title = &trimmed
	}

	c, cancel := u.withTimeout(ctx)
	defer cancel()

	return u.repo.Update(c, in)
}

