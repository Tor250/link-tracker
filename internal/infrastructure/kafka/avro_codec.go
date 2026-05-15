package kafka

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"link-tracker/internal/domain"

	"github.com/linkedin/goavro/v2"
)

const (
	confluentMagicByte  byte = 0
	confluentHeaderSize int  = 5
)

type AvroCodec struct {
	subject        string
	schemaID       int
	registryClient *SchemaRegistryClient
	schemaByID     map[int]*goavro.Codec
	mu             sync.RWMutex
}

func NewAvroCodec(ctx context.Context, registryURL, subject string) (*AvroCodec, error) {
	registry := NewSchemaRegistryClient(registryURL, nil)
	schemaID, err := registry.RegisterSchema(ctx, subject, LinkUpdateSchema())
	if err != nil {
		return nil, fmt.Errorf("register avro schema: %w", err)
	}
	mainCodec, err := goavro.NewCodec(LinkUpdateSchema())
	if err != nil {
		return nil, fmt.Errorf("create avro codec: %w", err)
	}

	return &AvroCodec{
		subject:        subject,
		schemaID:       schemaID,
		registryClient: registry,
		schemaByID: map[int]*goavro.Codec{
			schemaID: mainCodec,
		},
	}, nil
}

func (c *AvroCodec) Encode(update domain.LinkUpdate) ([]byte, error) {
	codec, err := c.codecByID(c.schemaID)
	if err != nil {
		return nil, err
	}

	native := map[string]any{
		"id":          update.ID,
		"url":         update.URL,
		"description": update.Description,
		"author":      update.Author,
		"tgChatIds":   toAvroInt64Array(update.TgChatIDs),
		"priority":    update.Priority,
	}
	encoded, err := codec.BinaryFromNative(nil, native)
	if err != nil {
		return nil, fmt.Errorf("encode avro payload: %w", err)
	}

	out := make([]byte, confluentHeaderSize+len(encoded))
	out[0] = confluentMagicByte
	binary.BigEndian.PutUint32(out[1:confluentHeaderSize], uint32(c.schemaID))
	copy(out[confluentHeaderSize:], encoded)
	return out, nil
}

func (c *AvroCodec) Decode(payload []byte) (domain.LinkUpdate, error) {
	if len(payload) < confluentHeaderSize {
		return domain.LinkUpdate{}, errors.New("invalid avro payload: too short")
	}
	if payload[0] != confluentMagicByte {
		return domain.LinkUpdate{}, errors.New("invalid avro payload: unsupported magic byte")
	}

	schemaID := int(binary.BigEndian.Uint32(payload[1:confluentHeaderSize]))
	codec, err := c.codecByID(schemaID)
	if err != nil {
		return domain.LinkUpdate{}, err
	}

	native, _, err := codec.NativeFromBinary(payload[confluentHeaderSize:])
	if err != nil {
		return domain.LinkUpdate{}, fmt.Errorf("decode avro payload: %w", err)
	}
	row, ok := native.(map[string]any)
	if !ok {
		return domain.LinkUpdate{}, fmt.Errorf("decode avro payload: unexpected type %T", native)
	}

	update := domain.LinkUpdate{
		ID:          asInt64(row["id"]),
		URL:         asString(row["url"]),
		Description: asString(row["description"]),
		Author:      asString(row["author"]),
		TgChatIDs:   asInt64Slice(row["tgChatIds"]),
		Priority:    asString(row["priority"]),
	}
	return update, nil
}

func (c *AvroCodec) Format() string {
	return "avro"
}

func (c *AvroCodec) codecByID(schemaID int) (*goavro.Codec, error) {
	c.mu.RLock()
	cached, ok := c.schemaByID[schemaID]
	c.mu.RUnlock()
	if ok {
		return cached, nil
	}

	schema, err := c.registryClient.GetSchemaByID(context.Background(), schemaID)
	if err != nil {
		return nil, fmt.Errorf("load schema id %d: %w", schemaID, err)
	}
	compiled, err := goavro.NewCodec(schema)
	if err != nil {
		return nil, fmt.Errorf("compile schema id %d: %w", schemaID, err)
	}

	c.mu.Lock()
	c.schemaByID[schemaID] = compiled
	c.mu.Unlock()
	return compiled, nil
}

func toAvroInt64Array(values []int64) []any {
	result := make([]any, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}

func asInt64(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	default:
		return 0
	}
}

func asString(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", value)
}

func asInt64Slice(value any) []int64 {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]int64, 0, len(items))
	for _, item := range items {
		result = append(result, asInt64(item))
	}
	return result
}
