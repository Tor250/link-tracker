package sqlrepo

import "link-tracker/internal/infrastructure/repository/postgres/pghelpers"

var (
	ErrUserNotFound      = shared.ErrUserNotFound
	ErrChatNotFound      = shared.ErrChatNotFound
	ErrLinkNotFound      = shared.ErrLinkNotFound
	ErrLinkAlreadyExists = shared.ErrLinkAlreadyExists
	ErrTagNotFound       = shared.ErrTagNotFound
	ErrTagAlreadyExists  = shared.ErrTagAlreadyExists
)
