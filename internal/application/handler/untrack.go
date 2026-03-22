package handler

import "log/slog"

// HandleUntrack обрабатывает команду /untrack <url>.
func (h *Handler) HandleUntrack(chatID int64, linkURL string) error {
	if !isValidURL(linkURL) {
		return h.telegram.SendMessage(chatID, "Некорректный формат ссылки", 0)
	}

	if err := h.scrapper.RemoveLink(linkURL, chatID); err != nil {
		slog.Warn("Failed to remove link",
			slog.Int64("chat_id", chatID),
			slog.String("url", linkURL),
			slog.String("error", err.Error()))
		return h.telegram.SendMessage(chatID, "Не удалось удалить ссылку. Проверьте, что она отслеживается", 0)
	}

	return h.telegram.SendMessage(chatID, "Ссылка удалена из отслеживания", 0)
}
