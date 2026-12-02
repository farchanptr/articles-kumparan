package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/farchanptr/articles-kumparan/constant"
	"github.com/farchanptr/articles-kumparan/domain"
)

type mockArticleRepo struct {
	insertFn              func(ctx context.Context, a domain.MasterArticles) (domain.MasterArticles, error)
	getByIDFn             func(ctx context.Context, id string) (domain.MasterArticles, error)
	updateFn              func(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error)
	listFn                func(ctx context.Context, p domain.ListParams) ([]domain.MasterArticles, error)
	findAuthorIDsByNameFn func(ctx context.Context, name string) ([]string, error)
}

func (m *mockArticleRepo) Insert(ctx context.Context, a domain.MasterArticles) (domain.MasterArticles, error) {
	return m.insertFn(ctx, a)
}

func (m *mockArticleRepo) GetByID(ctx context.Context, id string) (domain.MasterArticles, error) {
	return m.getByIDFn(ctx, id)
}

func (m *mockArticleRepo) Update(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
	return m.updateFn(ctx, in)
}

func (m *mockArticleRepo) List(ctx context.Context, p domain.ListParams) ([]domain.MasterArticles, error) {
	return m.listFn(ctx, p)
}

func (m *mockArticleRepo) FindAuthorIDsByName(ctx context.Context, name string) ([]string, error) {
	return m.findAuthorIDsByNameFn(ctx, name)
}

func TestCreateArticle(t *testing.T) {
	t.Run("success trims input and generates ID", func(t *testing.T) {
		var captured domain.MasterArticles
		repo := &mockArticleRepo{
			insertFn: func(_ context.Context, a domain.MasterArticles) (domain.MasterArticles, error) {
				captured = a
				a.Version = 1
				return a, nil
			},
		}
		uc := NewArticleUsecase(repo, 2*time.Second)

		res, err := uc.CreateArticle(context.Background(), domain.CreateArticleInput{
			AuthorID: " author-1 ",
			Title:    " Hello Go ",
			Body:     "Body text",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured.ID == "" {
			t.Fatal("expected generated UUID")
		}
		if captured.AuthorID != "author-1" || captured.Title != "Hello Go" {
			t.Fatalf("unexpected captured article: %+v", captured)
		}
		if res.Version != 1 {
			t.Fatalf("expected version 1, got %d", res.Version)
		}
	})

	t.Run("rejects empty author or title", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, 0)

		cases := []domain.CreateArticleInput{
			{AuthorID: "", Title: "Valid"},
			{AuthorID: "author-1", Title: "   "},
		}
		for _, tc := range cases {
			_, err := uc.CreateArticle(context.Background(), tc)
			if !errors.Is(err, constant.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput for %+v, got %v", tc, err)
			}
		}
	})
}

func TestGetArticle(t *testing.T) {
	t.Run("rejects blank id", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, 0)
		_, err := uc.GetArticle(context.Background(), "  ")
		if !errors.Is(err, constant.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("returns article from repo", func(t *testing.T) {
		repo := &mockArticleRepo{
			getByIDFn: func(_ context.Context, id string) (domain.MasterArticles, error) {
				if id != "art-1" {
					return domain.MasterArticles{}, constant.ErrNotFound
				}
				return domain.MasterArticles{ID: id, Title: "Test"}, nil
			},
		}
		uc := NewArticleUsecase(repo, 0)
		res, err := uc.GetArticle(context.Background(), " art-1 ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.ID != "art-1" {
			t.Fatalf("expected art-1, got %s", res.ID)
		}
	})
}

func TestEditArticle(t *testing.T) {
	title := " Updated Title "
	emptyTitle := "   "

	t.Run("validates input fields", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, 0)
		cases := []domain.EditArticleInput{
			{ID: "", Title: &title, Version: 1},
			{ID: "art-1", Title: &title, Version: 0},
			{ID: "art-1", Version: 1},
			{ID: "art-1", Title: &emptyTitle, Version: 1},
		}
		for _, tc := range cases {
			_, err := uc.EditArticle(context.Background(), tc)
			if !errors.Is(err, constant.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput for %+v, got %v", tc, err)
			}
		}
	})

	t.Run("passes trimmed title and propagates version conflict", func(t *testing.T) {
		var captured domain.EditArticleInput
		repo := &mockArticleRepo{
			updateFn: func(_ context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
				captured = in
				return domain.MasterArticles{}, constant.ErrVersionConflict
			},
		}
		uc := NewArticleUsecase(repo, 0)
		_, err := uc.EditArticle(context.Background(), domain.EditArticleInput{
			ID:      " art-1 ",
			Title:   &title,
			Version: 2,
		})
		if !errors.Is(err, constant.ErrVersionConflict) {
			t.Fatalf("expected ErrVersionConflict, got %v", err)
		}
		if captured.ID != "art-1" || captured.Title == nil || *captured.Title != "Updated Title" {
			t.Fatalf("unexpected captured update: %+v", captured)
		}
	})
}

func TestGetArticles(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("author filter with zero matches returns empty without calling List", func(t *testing.T) {
		listCalled := false
		repo := &mockArticleRepo{
			findAuthorIDsByNameFn: func(_ context.Context, name string) ([]string, error) {
				if name != "Unknown" {
					t.Fatalf("expected Unknown, got %s", name)
				}
				return []string{}, nil
			},
			listFn: func(_ context.Context, _ domain.ListParams) ([]domain.MasterArticles, error) {
				listCalled = true
				return nil, nil
			},
		}
		uc := NewArticleUsecase(repo, 0)

		page, err := uc.GetArticles(context.Background(), domain.ArticlesFilter{Author: " Unknown "})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if listCalled {
			t.Fatal("expected List not to be called when no authors match")
		}
		if len(page.Items) != 0 || page.NextCursor != "" {
			t.Fatalf("expected empty page, got %+v", page)
		}
	})

	t.Run("rejects malformed cursor", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, 0)
		_, err := uc.GetArticles(context.Background(), domain.ArticlesFilter{Cursor: "not-valid-base64!"})
		if !errors.Is(err, constant.ErrInvalidCursor) {
			t.Fatalf("expected ErrInvalidCursor, got %v", err)
		}
	})

	t.Run("paginates with limit+1 and decodes next cursor", func(t *testing.T) {
		var capturedParams []domain.ListParams
		repo := &mockArticleRepo{
			findAuthorIDsByNameFn: func(_ context.Context, _ string) ([]string, error) {
				return []string{"a1", "a2"}, nil
			},
			listFn: func(_ context.Context, p domain.ListParams) ([]domain.MasterArticles, error) {
				capturedParams = append(capturedParams, p)
				if p.After == nil {
					return []domain.MasterArticles{
						{ID: "3", CreatedAt: now.Add(3 * time.Minute)},
						{ID: "2", CreatedAt: now.Add(2 * time.Minute)},
						{ID: "1", CreatedAt: now.Add(1 * time.Minute)},
					}, nil
				}
				return []domain.MasterArticles{
					{ID: "1", CreatedAt: now.Add(1 * time.Minute)},
				}, nil
			},
		}
		uc := NewArticleUsecase(repo, 0)

		page1, err := uc.GetArticles(context.Background(), domain.ArticlesFilter{
			Query:  " golang ",
			Author: "Budi",
			Limit:  2,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(page1.Items) != 2 || page1.NextCursor == "" {
			t.Fatalf("expected 2 items and non-empty NextCursor, got %+v", page1)
		}
		if capturedParams[0].Limit != 3 || capturedParams[0].Query != "golang" {
			t.Fatalf("unexpected list params: %+v", capturedParams[0])
		}

		page2, err := uc.GetArticles(context.Background(), domain.ArticlesFilter{
			Cursor: page1.NextCursor,
			Limit:  2,
		})
		if err != nil {
			t.Fatalf("unexpected error on page 2: %v", err)
		}
		if len(page2.Items) != 1 || page2.NextCursor != "" {
			t.Fatalf("expected 1 item and empty NextCursor on page 2, got %+v", page2)
		}
		if capturedParams[1].After == nil || capturedParams[1].After.ID != "2" {
			t.Fatalf("expected cursor After.ID=2, got %+v", capturedParams[1].After)
		}
	})

	t.Run("clamps limit to maxLimit", func(t *testing.T) {
		var capturedLimit int
		repo := &mockArticleRepo{
			listFn: func(_ context.Context, p domain.ListParams) ([]domain.MasterArticles, error) {
				capturedLimit = p.Limit
				return []domain.MasterArticles{}, nil
			},
		}
		uc := NewArticleUsecase(repo, 0)
		if _, err := uc.GetArticles(context.Background(), domain.ArticlesFilter{Limit: 999}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if capturedLimit != maxLimit+1 {
			t.Fatalf("expected limit %d, got %d", maxLimit+1, capturedLimit)
		}
	})
}
