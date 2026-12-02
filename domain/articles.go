package domain

import (
	"context"
	"time"
)

type MasterArticles struct {
	ID     		string 		`json:"id"`
	AuthorID 	string 		`json:"author_id"`
	AuthorName	string		`json:"name,omitempty"`
	Title  		string 		`json:"title"`
	Body   		string 		`json:"body"`
	Version    	int       	`json:"version"`
	CreatedAt	time.Time	`json:"created_at"`
	UpdatedAt	time.Time	`json:"updated_at"`
}

type CreateArticleInput struct {
	AuthorID 	string 		`json:"author_id"`
	Title    	string 		`json:"title"`
	Body     	string 		`json:"body"`
}

type EditArticleInput struct {
	ID      	string
	Title   	*string 	`json:"title"`
	Body    	*string 	`json:"body"`
	Version  	int     	`json:"version"`
}

type ArticlesFilter struct {
	Query  		string
	Author 		string
	Cursor 		string
	Limit  		int
}

type ArticlesPage struct {
	Items      []MasterArticles `json:"items"`
	NextCursor string    		`json:"next_cursor,omitempty"`
}

type ListParams struct {
	Query     	string
	AuthorIDs 	[]string
	After     	*Cursor
	Limit     	int
}

type Cursor struct {
	CreatedAt 	time.Time
	ID        	string
}

type ArticlesUseCase interface {
	GetArticles(ctx context.Context, filter ArticlesFilter) (ArticlesPage, error)
	GetArticle(ctx context.Context, id string) (MasterArticles, error)
	CreateArticle(ctx context.Context, in CreateArticleInput) (MasterArticles, error)
	EditArticle(ctx context.Context, in EditArticleInput) (MasterArticles, error)
}

type ArticlesDBRepository interface {
	Insert(ctx context.Context, a MasterArticles) (MasterArticles, error)
	GetByID(ctx context.Context, id string) (MasterArticles, error)
	Update(ctx context.Context, in EditArticleInput) (MasterArticles, error)
	List(ctx context.Context, p ListParams) ([]MasterArticles, error)
	FindAuthorIDsByName(ctx context.Context, name string) ([]string, error)
}