package kafka

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAvroCodec_EncodeDecode(t *testing.T) {
	t.Parallel()

	schemaID := 101
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/subjects/"):
			_ = json.NewEncoder(w).Encode(map[string]int{"id": schemaID})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/schemas/ids/"):
			idStr := strings.TrimPrefix(r.URL.Path, "/schemas/ids/")
			id, _ := strconv.Atoi(idStr)
			if id == schemaID {
				_ = json.NewEncoder(w).Encode(map[string]string{"schema": LinkUpdateSchema()})
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	codec, err := NewAvroCodec(context.Background(), ts.URL, "link-updates")
	require.NoError(t, err)

	update := domain.LinkUpdate{
		ID:          77,
		URL:         "https://github.com/example/repo",
		Description: "updated",
		Author:      "alice",
		TgChatIDs:   []int64{1, 2},
		Priority:    "HIGH",
	}
	payload, err := codec.Encode(update)
	require.NoError(t, err)

	decoded, err := codec.Decode(payload)
	require.NoError(t, err)
	assert.Equal(t, update, decoded)
}
