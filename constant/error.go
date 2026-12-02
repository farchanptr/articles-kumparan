package constant

import "errors"

var (
	ErrNotFound        = errors.New("Article Not Found")
	ErrInvalidInput    = errors.New("Invalid Input")
	ErrInvalidCursor   = errors.New("Invalid Cursor")
	ErrVersionConflict = errors.New("Article was Modified by Someone Else")
)