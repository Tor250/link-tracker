package handler

import "log/slog"

// HandleUntrack обрабатывает команду /untrack <url>
func (h *Handler) HandleUntrack(chatID int64, linkURL string) error {
	if !isValidURL(linkURL) {
		return h.sendMessage(chatID, "Некорректный формат ссылки")
	}

	if removeErr := h.scrapper.RemoveLink(linkURL, chatID); removeErr != nil {
		slog.Warn("Failed to remove link",
			slog.Int64("chat_id", chatID),
			slog.String("url", linkURL),
			slog.String("error", removeErr.Error()))
		return h.sendMessage(chatID, "Не удалось удалить ссылку. Проверьте, что она отслеживается")
	}

	return h.sendMessage(chatID, "Ссылка удалена из отслеживания")
}
