package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	deliveryHTTP "github.com/farchanptr/articles-kumparan/articles/delivery/http"
	"github.com/farchanptr/articles-kumparan/constant"
	"github.com/farchanptr/articles-kumparan/domain"
	"github.com/gofiber/fiber/v2"
)

type mockArticleUsecase struct {
	getArticlesFn   func(ctx context.Context, filter domain.ArticlesFilter) (domain.ArticlesPage, error)
	getArticleFn    func(ctx context.Context, id string) (domain.MasterArticles, error)
	createArticleFn func(ctx context.Context, in domain.CreateArticleInput) (domain.MasterArticles, error)
	editArticleFn   func(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error)
}

func (m *mockArticleUsecase) GetArticles(ctx context.Context, filter domain.ArticlesFilter) (domain.ArticlesPage, error) {
	return m.getArticlesFn(ctx, filter)
}

func (m *mockArticleUsecase) GetArticle(ctx context.Context, id string) (domain.MasterArticles, error) {
	return m.getArticleFn(ctx, id)
}

func (m *mockArticleUsecase) CreateArticle(ctx context.Context, in domain.CreateArticleInput) (domain.MasterArticles, error) {
	return m.createArticleFn(ctx, in)
}

func (m *mockArticleUsecase) EditArticle(ctx context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
	return m.editArticleFn(ctx, in)
}

func setupTestApp(uc domain.ArticlesUseCase) *fiber.App {
	app := fiber.New()
	deliveryHTTP.RouterAPI(app, "/api", uc)
	return app
}

func TestGetArticlesEndpoint(t *testing.T) {
	t.Run("forwards filters and returns 200", func(t *testing.T) {
		var captured domain.ArticlesFilter
		app := setupTestApp(&mockArticleUsecase{
			getArticlesFn: func(_ context.Context, f domain.ArticlesFilter) (domain.ArticlesPage, error) {
				captured = f
				return domain.ArticlesPage{
					Items: []domain.MasterArticles{{ID: "art-1", Title: "News"}},
				}, nil
			},
		})

		req := httptest.NewRequest(http.MethodGet, "/api/articles?query=golang&author=Budi&cursor=abc&limit=5", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if captured.Query != "golang" || captured.Author != "Budi" || captured.Cursor != "abc" || captured.Limit != 5 {
			t.Fatalf("unexpected filter: %+v", captured)
		}
	})

	t.Run("rejects invalid limit with 400", func(t *testing.T) {
		app := setupTestApp(&mockArticleUsecase{})
		for _, target := range []string{"/api/articles?limit=abc", "/api/articles?limit=0"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400 for %s, got %d", target, resp.StatusCode)
			}
		}
	})
}

func TestGetArticleEndpoint(t *testing.T) {
	app := setupTestApp(&mockArticleUsecase{
		getArticleFn: func(_ context.Context, id string) (domain.MasterArticles, error) {
			if id == "missing" {
				return domain.MasterArticles{}, constant.ErrNotFound
			}
			return domain.MasterArticles{ID: id, Title: "Found"}, nil
		},
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/articles/art-1", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	resp404, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/articles/missing", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp404.StatusCode)
	}
}

func TestCreateArticleEndpoint(t *testing.T) {
	app := setupTestApp(&mockArticleUsecase{
		createArticleFn: func(_ context.Context, in domain.CreateArticleInput) (domain.MasterArticles, error) {
			if in.Title == "" {
				return domain.MasterArticles{}, constant.ErrInvalidInput
			}
			return domain.MasterArticles{ID: "art-1", AuthorID: in.AuthorID, Title: in.Title, Version: 1}, nil
		},
	})

	body, _ := json.Marshal(domain.CreateArticleInput{AuthorID: "au-1", Title: "Hello", Body: "World"})
	req := httptest.NewRequest(http.MethodPost, "/api/articles", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	badReq := httptest.NewRequest(http.MethodPost, "/api/articles", bytes.NewBufferString("{bad json"))
	badReq.Header.Set("Content-Type", "application/json")
	badResp, err := app.Test(badReq)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", badResp.StatusCode)
	}
}

func TestEditArticleEndpoint(t *testing.T) {
	app := setupTestApp(&mockArticleUsecase{
		editArticleFn: func(_ context.Context, in domain.EditArticleInput) (domain.MasterArticles, error) {
			if in.Version == 1 {
				return domain.MasterArticles{}, constant.ErrVersionConflict
			}
			return domain.MasterArticles{ID: in.ID, Version: in.Version + 1}, nil
		},
	})

	conflictReq := httptest.NewRequest(http.MethodPatch, "/api/articles/art-1", bytes.NewBufferString(`{"title":"New","version":1}`))
	conflictReq.Header.Set("Content-Type", "application/json")
	conflictResp, err := app.Test(conflictReq)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if conflictResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", conflictResp.StatusCode)
	}

	okReq := httptest.NewRequest(http.MethodPatch, "/api/articles/art-1", bytes.NewBufferString(`{"title":"New","version":2}`))
	okReq.Header.Set("Content-Type", "application/json")
	okResp, err := app.Test(okReq)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", okResp.StatusCode)
	}
}
