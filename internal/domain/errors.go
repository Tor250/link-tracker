package domain

import "errors"

var ErrLinkAlreadyTracked = errors.New("link already tracked")
var ErrChatNotFound = errors.New("chat not found")
var ErrInvalidLink = errors.New("invalid url format")
