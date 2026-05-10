package sqlrepo

import "link-tracker/internal/infrastructure/repository/postgres/shared"

var (
	ErrUserNotFound      = pghelpers.ErrUserNotFound
	ErrChatNotFound      = pghelpers.ErrChatNotFound
	ErrLinkNotFound      = pghelpers.ErrLinkNotFound
	ErrLinkAlreadyExists = pghelpers.ErrLinkAlreadyExists
	ErrTagNotFound       = pghelpers.ErrTagNotFound
	ErrTagAlreadyExists  = pghelpers.ErrTagAlreadyExists
)
