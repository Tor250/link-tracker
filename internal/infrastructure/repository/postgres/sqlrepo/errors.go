package sqlrepo

import "link-tracker/internal/infrastructure/repository/postgres/pghelpers"

var (
	ErrUserNotFound      = pghelpers.ErrUserNotFound
	ErrChatNotFound      = pghelpers.ErrChatNotFound
	ErrLinkNotFound      = pghelpers.ErrLinkNotFound
	ErrLinkAlreadyExists = pghelpers.ErrLinkAlreadyExists
	ErrTagNotFound       = pghelpers.ErrTagNotFound
	ErrTagAlreadyExists  = pghelpers.ErrTagAlreadyExists
)
