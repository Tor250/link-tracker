package handler

import "fmt"

func (h *Handler) sendMessage(chatID int64, text string) error {
	if err := h.telegram.SendMessage(chatID, text, 0); err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	return nil
}
