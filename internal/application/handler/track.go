package handler

import (
	"log/slog"
	"net/url"
	"strings"
)

func (h *Handler) HandleTrackStart(chatID int64) error {
	slog.Info("Starting track dialog", slog.Int64("chat_id", chatID))
	h.state.Set(chatID, UserSession{State: StateWaitingLink})
	return h.telegram.SendMessage(chatID, "Отправь ссылку для отслеживания:\n(или /cancel для отмены)", 0)
}

func (h *Handler) HandleUserInput(chatID int64, text string) error {
	session := h.state.Get(chatID)

	if text == "/cancel" {
		slog.Info("Dialog cancelled by user", slog.Int64("chat_id", chatID))
		h.state.Delete(chatID)
		return h.telegram.SendMessage(chatID, "Операция отменена", 0)
	}

	switch session.State {
	case StateIdle:
		return nil
	case StateWaitingLink:
		return h.handleWaitingLink(chatID, text)
	case StateWaitingTags:
		if text == "/skip" {
			return h.handleWaitingTags(chatID, text)
		}
		if strings.HasPrefix(text, "/") {
			slog.Info("Dialog interrupted by command",
				slog.Int64("chat_id", chatID),
				slog.String("command", text))
			h.state.Delete(chatID)
			return h.telegram.SendMessage(chatID, "Диалог прерван. Введите /track для начала заново.", 0)
		}
		return h.handleWaitingTags(chatID, text)
	}
	return nil
}

func (h *Handler) handleWaitingLink(chatID int64, linkText string) error {
	if strings.HasPrefix(linkText, "/") {
		slog.Info("Dialog interrupted by command in waiting link",
			slog.Int64("chat_id", chatID),
			slog.String("command", linkText))
		h.state.Delete(chatID)
		return h.telegram.SendMessage(chatID, "Диалог прерван. Введите /track для начала заново.", 0)
	}

	if !isValidURL(linkText) {
		slog.Warn("Invalid URL received",
			slog.Int64("chat_id", chatID),
			slog.String("input", linkText))
		return h.telegram.SendMessage(chatID, "Некорректная ссылка. Попробуй ещё раз:", 0)
	}

	slog.Info("Link received, waiting for tags",
		slog.Int64("chat_id", chatID),
		slog.String("url", linkText))

	h.state.Set(chatID, UserSession{
		State: StateWaitingTags,
		Link:  linkText,
	})

	return h.telegram.SendMessage(chatID,
		"Введите теги через запятую (или /skip для пропуска):\nПример: работа, баг, документация",
		0,
	)
}

func (h *Handler) handleWaitingTags(chatID int64, input string) error {
	var tags []string
	if input != "/skip" && strings.TrimSpace(input) != "" {
		tags = parseTags(input)
	}

	session := h.state.Get(chatID)

	slog.Info("Processing tags input",
		slog.Int64("chat_id", chatID),
		slog.String("url", session.Link),
		slog.Any("tags", tags))

	links, err := h.scrapper.ListLinks(chatID, nil)
	if err != nil {
		slog.Warn("Failed to check for duplicates",
			slog.Int64("chat_id", chatID),
			slog.String("error", err.Error()))
	}

	for _, l := range links {
		if l.URL == session.Link && l.ChatID == chatID {
			slog.Info("Duplicate link detected",
				slog.Int64("chat_id", chatID),
				slog.String("url", session.Link))
			h.state.Delete(chatID)
			return h.telegram.SendMessage(chatID, "Ссылка уже отслеживается", 0)
		}
	}

	if err := h.scrapper.RegisterChat(chatID); err != nil {
		slog.Warn("Failed to register chat in scrapper",
			slog.Int64("chat_id", chatID),
			slog.String("error", err.Error()))
	}

	if err := h.scrapper.AddLink(session.Link, tags, chatID); err != nil {
		slog.Error("Failed to add link to scrapper",
			slog.Int64("chat_id", chatID),
			slog.String("url", session.Link),
			slog.Any("tags", tags),
			slog.String("error", err.Error()))
		return h.telegram.SendMessage(chatID, "Ошибка при сохранении ссылки: "+err.Error(), 0)
	}

	slog.Info("Link successfully added",
		slog.Int64("chat_id", chatID),
		slog.String("url", session.Link),
		slog.Any("tags", tags))

	h.state.Delete(chatID)
	return h.telegram.SendMessage(chatID, "Ссылка добавлена в отслеживание!", 0)
}

func isValidURL(s string) bool {
	u, err := url.ParseRequestURI(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func parseTags(input string) []string {
	parts := strings.Split(input, ",")
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}
