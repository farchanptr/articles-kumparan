package http

import (
	"strings"

	"github.com/farchanptr/articles-kumparan/articles/delivery/http/handler"
	"github.com/farchanptr/articles-kumparan/domain"
	"github.com/gofiber/fiber/v2"
)

func RouterAPI(app *fiber.App, basePath string, uc domain.ArticlesUseCase) {
	basePath = strings.TrimRight(basePath, "/")
	if basePath != "" && !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}

	articleHandler := handler.NewArticleHandler(uc)

	api := app.Group(basePath)
	articles := api.Group("/articles")
	articles.Get("", articleHandler.GetArticles)
	articles.Get("/:id", articleHandler.GetArticle)
	articles.Post("", articleHandler.CreateArticle)
	articles.Patch("/:id", articleHandler.EditArticle)
}