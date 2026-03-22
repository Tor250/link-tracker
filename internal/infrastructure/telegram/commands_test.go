package telegram_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterDefaultCommands_Success(t *testing.T) {
	t.Parallel()

	var setCommandsBody string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"bot","username":"test_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/setMyCommands"):
			body, _ := io.ReadAll(r.Body)
			setCommandsBody = string(body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	bot, err := tgbotapi.NewBotAPIWithClient("TEST_TOKEN", api.URL+"/bot%s/%s", api.Client())
	require.NoError(t, err)

	err = telegram.RegisterDefaultCommands(bot)
	require.NoError(t, err)
	assert.Contains(t, setCommandsBody, "start")
	assert.Contains(t, setCommandsBody, "help")
	assert.Contains(t, setCommandsBody, "track")
	assert.Contains(t, setCommandsBody, "list")
	assert.Contains(t, setCommandsBody, "untrack")
	assert.Contains(t, setCommandsBody, "cancel")
}

func TestRegisterDefaultCommands_TelegramError(t *testing.T) {
	t.Parallel()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"bot","username":"test_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/setMyCommands"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"bad request"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	bot, err := tgbotapi.NewBotAPIWithClient("TEST_TOKEN", api.URL+"/bot%s/%s", api.Client())
	require.NoError(t, err)

	err = telegram.RegisterDefaultCommands(bot)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to register bot commands")
}
