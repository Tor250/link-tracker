package kafka

import (
	"encoding/json"
	"fmt"

	"link-tracker/internal/domain"
)

type JSONCodec struct{}

func NewJSONCodec() *JSONCodec {
	return &JSONCodec{}
}

func (c *JSONCodec) Encode(update domain.LinkUpdate) ([]byte, error) {
	payload, err := json.Marshal(update)
	if err != nil {
		return nil, fmt.Errorf("marshal update: %w", err)
	}
	return payload, nil
}

func (c *JSONCodec) Decode(payload []byte) (domain.LinkUpdate, error) {
	var update domain.LinkUpdate
	if err := json.Unmarshal(payload, &update); err != nil {
		return domain.LinkUpdate{}, fmt.Errorf("unmarshal update: %w", err)
	}
	return update, nil
}

func (c *JSONCodec) Format() string {
	return "json"
}
