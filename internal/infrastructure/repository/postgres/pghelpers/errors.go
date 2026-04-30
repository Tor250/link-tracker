// Package pghelpers contains shared PostgreSQL repository helpers.
package pghelpers

import (
	"errors"

	"link-tracker/internal/domain"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrChatNotFound      = domain.ErrChatNotFound
	ErrLinkNotFound      = errors.New("link not found")
	ErrLinkAlreadyExists = domain.ErrLinkAlreadyTracked
	ErrTagNotFound       = errors.New("tag not found")
	ErrTagAlreadyExists  = errors.New("tag already exists")
)
