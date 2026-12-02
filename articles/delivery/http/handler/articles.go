package handler

import (
	"errors"
	"strconv"

	"github.com/farchanptr/articles-kumparan/constant"
	"github.com/farchanptr/articles-kumparan/domain"
	"github.com/gofiber/fiber/v2"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

type EditArticleRequest struct {
	Title   *string `json:"title"`
	Body    *string `json:"body"`
	Version int     `json:"version"`
}

type ArticleHandler struct {
	usecase domain.ArticlesUseCase
}

func NewArticleHandler(uc domain.ArticlesUseCase) *ArticleHandler {
	return &ArticleHandler{usecase: uc}
}

func mapError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, constant.ErrInvalidInput), errors.Is(err, constant.ErrInvalidCursor):
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: err.Error()})
	case errors.Is(err, constant.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(ErrorResponse{Error: err.Error()})
	case errors.Is(err, constant.ErrVersionConflict):
		return c.Status(fiber.StatusConflict).JSON(ErrorResponse{Error: err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{Error: "internal server error"})
	}
}

// GetArticles godoc
// @Summary      List articles
// @Description  Retrieve paginated articles with optional full-text search, author name filter, and keyset cursor
// @Tags         articles
// @Produce      json
// @Param        query   query     string  false  "Full-text search query"
// @Param        author  query     string  false  "Filter by author name"
// @Param        cursor  query     string  false  "Pagination cursor"
// @Param        limit   query     int     false  "Page size limit (default 10, max 100)"
// @Success      200     {object}  domain.ArticlesPage
// @Failure      400     {object}  ErrorResponse
// @Failure      500     {object}  ErrorResponse
// @Router       /articles [get]
func (h *ArticleHandler) GetArticles(c *fiber.Ctx) error {
	var limit int
	if rawLimit := c.Query("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: constant.ErrInvalidInput.Error()})
		}
		limit = parsed
	}

	page, err := h.usecase.GetArticles(c.UserContext(), domain.ArticlesFilter{
		Query:  c.Query("query"),
		Author: c.Query("author"),
		Cursor: c.Query("cursor"),
		Limit:  limit,
	})
	if err != nil {
		return mapError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(page)
}

// GetArticle godoc
// @Summary      Get article by ID
// @Description  Retrieve a single article by its ID
// @Tags         articles
// @Produce      json
// @Param        id   path      string  true  "Article ID"
// @Success      200  {object}  domain.MasterArticles
// @Failure      400  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /articles/{id} [get]
func (h *ArticleHandler) GetArticle(c *fiber.Ctx) error {
	article, err := h.usecase.GetArticle(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(article)
}

// CreateArticle godoc
// @Summary      Create an article
// @Description  Create a new article for an existing author
// @Tags         articles
// @Accept       json
// @Produce      json
// @Param        body  body      domain.CreateArticleInput  true  "Article payload"
// @Success      201   {object}  domain.MasterArticles
// @Failure      400   {object}  ErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /articles [post]
func (h *ArticleHandler) CreateArticle(c *fiber.Ctx) error {
	var in domain.CreateArticleInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: constant.ErrInvalidInput.Error()})
	}

	article, err := h.usecase.CreateArticle(c.UserContext(), in)
	if err != nil {
		return mapError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(article)
}

// EditArticle godoc
// @Summary      Edit an article
// @Description  Update an article's title and/or body with optimistic locking version check
// @Tags         articles
// @Accept       json
// @Produce      json
// @Param        id    path      string              true  "Article ID"
// @Param        body  body      EditArticleRequest  true  "Article update payload"
// @Success      200   {object}  domain.MasterArticles
// @Failure      400   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      409   {object}  ErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /articles/{id} [patch]
func (h *ArticleHandler) EditArticle(c *fiber.Ctx) error {
	var req EditArticleRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: constant.ErrInvalidInput.Error()})
	}

	article, err := h.usecase.EditArticle(c.UserContext(), domain.EditArticleInput{
		ID:      c.Params("id"),
		Title:   req.Title,
		Body:    req.Body,
		Version: req.Version,
	})
	if err != nil {
		return mapError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(article)
}