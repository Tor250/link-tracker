package kafka

import "link-tracker/internal/domain"

type UpdateCodec interface {
	Encode(update domain.LinkUpdate) ([]byte, error)
	Decode(payload []byte) (domain.LinkUpdate, error)
	Format() string
}
