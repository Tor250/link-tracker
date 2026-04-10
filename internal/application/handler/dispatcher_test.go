package handler_test

import (
	"context"
	"testing"

	"link-tracker/internal/application/handler"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockBot struct {
	SentMessages []tgbotapi.MessageConfig
}

func (m *MockBot) SendMessage(chatID int64, text string, replyTo int) error {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyToMessageID = replyTo
	m.SentMessages = append(m.SentMessages, msg)
	return nil
}

var _ telegram.BotAPI = (*MockBot)(nil)

type mockScrapperClient struct{ mock.Mock }

func (m *mockScrapperClient) AddLink(linkURL string, tags []string, chatID int64) error {
	args := m.Called(linkURL, tags, chatID)
	return args.Error(0)
}

func (m *mockScrapperClient) RemoveLink(linkURL string, chatID int64) error {
	args := m.Called(linkURL, chatID)
	return args.Error(0)
}

func (m *mockScrapperClient) ListLinks(chatID int64, tag *string) ([]domain.Link, error) {
	args := m.Called(chatID, tag)
	return args.Get(0).([]domain.Link), args.Error(1)
}

func (m *mockScrapperClient) RegisterChat(_ context.Context, chatID int64) error {
	args := m.Called(chatID)
	return args.Error(0)
}

func testMessage(text string) handler.Message {
	return handler.Message{
		ChatID:   456,
		UserID:   123,
		Username: "tester",
		Text:     text,
	}
}

func TestHandleStart(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/start")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Добро пожаловать")

	user, err := userRepo.Get(ctx, 123)
	require.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, int64(123), user.ID)
	assert.Equal(t, "tester", user.Username)
}

func TestHandleStart_WithBotNameSuffix(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/start@mybot")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Добро пожаловать")

	user, err := userRepo.Get(ctx, 123)
	require.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, int64(123), user.ID)
	assert.Equal(t, "tester", user.Username)
}

func TestHandleHelp(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/help")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "/start")
	assert.Contains(t, mockTG.SentMessages[0].Text, "/help")
	assert.Contains(t, mockTG.SentMessages[0].Text, "/track")
}

func TestHandleUnknown(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/unknown")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Неизвестная команда")
}

func TestHandleEmptyMessage(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("")
	dispatcher.Handle(ctx, mockTG, msg)

	assert.Empty(t, mockTG.SentMessages)
}

func TestHandleTrack_StartsDialog(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/track")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Отправь ссылку")
	assert.Equal(t, handler.StateWaitingLink, state.Get(456).State)
}

func TestHandleList_WithNoLinks(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	mockScrapper.On("ListLinks", int64(456), (*string)(nil)).Return([]domain.Link{}, nil)
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/list")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "нет отслеживаемых ссылок")
	mockScrapper.AssertExpectations(t)
}

func TestHandleUntrack_MissingURL(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	ctx := context.Background()
	msg := testMessage("/untrack")
	dispatcher.Handle(ctx, mockTG, msg)

	require.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Укажите ссылку")
}

func TestStateMachine_FullTrackFlow(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	chatID := int64(456)

	mockScrapper.On("RegisterChat", chatID).Return(nil)
	mockScrapper.On("AddLink", "https://github.com/a/b", []string{"go", "backend"}, chatID).Return(nil)

	ctx := context.Background()
	dispatcher.Handle(ctx, mockTG, testMessage("/track"))
	assert.Equal(t, handler.StateWaitingLink, state.Get(chatID).State)

	dispatcher.Handle(ctx, mockTG, testMessage("https://github.com/a/b"))
	assert.Equal(t, handler.StateWaitingTags, state.Get(chatID).State)

	dispatcher.Handle(ctx, mockTG, testMessage("go, backend"))
	assert.Equal(t, handler.StateIdle, state.Get(chatID).State)

	mockScrapper.AssertExpectations(t)
	require.GreaterOrEqual(t, len(mockTG.SentMessages), 3)
	assert.Contains(t, mockTG.SentMessages[len(mockTG.SentMessages)-1].Text, "добавлена")
}

func TestStateMachine_DuplicateTrack(t *testing.T) {
	t.Parallel()
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	mockTG := &MockBot{}
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)
	dispatcher := handler.NewDispatcher(userRepo, h)

	chatID := int64(456)
	mockScrapper.On("RegisterChat", chatID).Return(nil)
	mockScrapper.On("AddLink", "https://github.com/a/b", []string{"go"}, chatID).Return(domain.ErrLinkAlreadyTracked)

	ctx := context.Background()
	dispatcher.Handle(ctx, mockTG, testMessage("/track"))
	dispatcher.Handle(ctx, mockTG, testMessage("https://github.com/a/b"))
	dispatcher.Handle(ctx, mockTG, testMessage("go"))

	assert.Equal(t, handler.StateIdle, state.Get(chatID).State)
	require.NotEmpty(t, mockTG.SentMessages)
	assert.Contains(t, mockTG.SentMessages[len(mockTG.SentMessages)-1].Text, "уже отслеживается")
	mockScrapper.AssertExpectations(t)
}
