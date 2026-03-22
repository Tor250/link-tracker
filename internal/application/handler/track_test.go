package handler_test

import (
	"testing"

	"link-tracker/internal/application/handler"
	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleTrackStart_SetsState(t *testing.T) {
	t.Parallel()
	mockTG := &MockBot{}
	state := handler.NewInMemoryState()
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)

	err := h.HandleTrackStart(456)
	require.NoError(t, err)
	assert.Equal(t, handler.StateWaitingLink, state.Get(456).State)
	assert.Len(t, mockTG.SentMessages, 1)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Отправь ссылку")
}

func TestHandleUserInput_Cancel(t *testing.T) {
	t.Parallel()
	mockTG := &MockBot{}
	state := handler.NewInMemoryState()
	state.Set(456, handler.UserSession{State: handler.StateWaitingLink})
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)

	err := h.HandleUserInput(456, "/cancel")
	require.NoError(t, err)
	assert.Equal(t, handler.StateIdle, state.Get(456).State)
	assert.Contains(t, mockTG.SentMessages[0].Text, "отменена")
}

func TestHandleWaitingTags_DuplicateLink(t *testing.T) {
	t.Parallel()
	mockTG := &MockBot{}
	state := handler.NewInMemoryState()
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)

	state.Set(456, handler.UserSession{
		State: handler.StateWaitingTags,
		Link:  "https://github.com/a/b",
	})

	mockScrapper.On("ListLinks", int64(456), (*string)(nil)).Return([]domain.Link{
		{URL: "https://github.com/a/b", ChatID: 456},
	}, nil)

	err := h.HandleUserInput(456, "go, backend")
	require.NoError(t, err)
	assert.Contains(t, mockTG.SentMessages[0].Text, "уже отслеживается")
	assert.Equal(t, handler.StateIdle, state.Get(456).State)
	mockScrapper.AssertNotCalled(t, "AddLink")
}
