package handler_test

import (
	"context"
	"testing"

	"link-tracker/cmd/bot/handler"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type MockBot struct {
	SentMessages []tgbotapi.MessageConfig
}

func (m *MockBot) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	if msg, ok := c.(tgbotapi.MessageConfig); ok {
		m.SentMessages = append(m.SentMessages, msg)
	}
	return tgbotapi.Message{}, nil
}

func (m *MockBot) Request(c tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	return &tgbotapi.APIResponse{Ok: true}, nil
}

var _ telegram.BotAPI = (*MockBot)(nil)

func testMessage(text string, fromID int64, chatID int64) *tgbotapi.Message {
	return &tgbotapi.Message{
		Chat: &tgbotapi.Chat{ID: chatID},
		From: &tgbotapi.User{ID: fromID},
		Text: text,
	}
}

func TestHandleStart(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	dispatcher := handler.NewDispatcher(userRepo)
	mockBot := &MockBot{}
	ctx := context.Background()
	msg := testMessage("/start", 123, 456)
	dispatcher.Handle(ctx, mockBot, msg)
	require.Len(t, mockBot.SentMessages, 1)
	assert.Contains(t, mockBot.SentMessages[0].Text, "Добро пожаловать")
	user, err := userRepo.Get(ctx, 123)
	require.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, int64(123), user.ID)
}

func TestHandleHelp(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	dispatcher := handler.NewDispatcher(userRepo)
	mockBot := &MockBot{}
	ctx := context.Background()
	msg := testMessage("/help", 123, 456)
	dispatcher.Handle(ctx, mockBot, msg)
	require.Len(t, mockBot.SentMessages, 1)
	assert.Contains(t, mockBot.SentMessages[0].Text, "/start")
	assert.Contains(t, mockBot.SentMessages[0].Text, "/help")
}

func TestHandleUnknown(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	dispatcher := handler.NewDispatcher(userRepo)
	mockBot := &MockBot{}
	ctx := context.Background()
	msg := testMessage("/unknown", 123, 456)
	dispatcher.Handle(ctx, mockBot, msg)
	require.Len(t, mockBot.SentMessages, 1)
	assert.Contains(t, mockBot.SentMessages[0].Text, "Неизвестная команда")
}

func TestHandleEmptyMessage(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	dispatcher := handler.NewDispatcher(userRepo)
	mockBot := &MockBot{}
	ctx := context.Background()
	msg := testMessage("", 123, 456)
	dispatcher.Handle(ctx, mockBot, msg)
	assert.Len(t, mockBot.SentMessages, 0)
}
