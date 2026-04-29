package sqlrepo

// Package shared contains shared PostgreSQL repository helpers.
import "link-tracker/internal/infrastructure/repository/postgres/shared"

var (
	ErrUserNotFound      = shared.ErrUserNotFound
	ErrChatNotFound      = shared.ErrChatNotFound
	ErrLinkNotFound      = shared.ErrLinkNotFound
	ErrLinkAlreadyExists = shared.ErrLinkAlreadyExists
	ErrTagNotFound       = shared.ErrTagNotFound
	ErrTagAlreadyExists  = shared.ErrTagAlreadyExists
)
