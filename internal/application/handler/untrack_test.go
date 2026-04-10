package handler_test

import (
	"testing"

	"link-tracker/internal/application/handler"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleUntrack_Success(t *testing.T) {
	t.Parallel()
	mockTG := &MockBot{}
	state := handler.NewInMemoryState()
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)

	mockScrapper.On("RemoveLink", "https://github.com/a/b", int64(456)).Return(nil)

	err := h.HandleUntrack(456, "https://github.com/a/b")
	require.NoError(t, err)
	assert.Contains(t, mockTG.SentMessages[0].Text, "удалена")
}

func TestHandleUntrack_InvalidURL(t *testing.T) {
	t.Parallel()
	mockTG := &MockBot{}
	state := handler.NewInMemoryState()
	mockScrapper := &mockScrapperClient{}
	h := handler.NewHandler(mockTG, state, mockScrapper)

	err := h.HandleUntrack(456, "not-a-url")
	require.NoError(t, err)
	assert.Contains(t, mockTG.SentMessages[0].Text, "Некорректный")
}
