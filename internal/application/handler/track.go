package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"link-tracker/internal/domain"
)

func (h *Handler) HandleTrackStart(chatID int64) error {
	slog.Info("Starting track dialog", slog.Int64("chat_id", chatID))
	h.state.Set(chatID, UserSession{State: StateWaitingLink})
	return h.sendMessage(chatID, "Отправь ссылку для отслеживания:\n(или /cancel для отмены)")
}

func (h *Handler) HandleUserInput(ctx context.Context, chatID int64, text string) error {
	session := h.state.Get(chatID)
	command := firstToken(text)

	if command == "/cancel" {
		slog.Info("Dialog cancelled by user", slog.Int64("chat_id", chatID))
		h.state.Delete(chatID)
		return h.sendMessage(chatID, "Операция отменена")
	}

	switch session.State {
	case StateIdle:
		return nil
	case StateWaitingLink:
		return h.handleWaitingLink(chatID, text)
	case StateWaitingTags:
		if command == "/skip" {
			return h.handleWaitingTags(ctx, chatID, text)
		}
		if strings.HasPrefix(command, "/") {
			slog.Info("Dialog interrupted by command",
				slog.Int64("chat_id", chatID),
				slog.String("command", text))
			h.state.Delete(chatID)
			return h.sendMessage(chatID, "Диалог прерван. Введите /track для начала заново.")
		}
		return h.handleWaitingTags(ctx, chatID, text)
	}
	return nil
}

func (h *Handler) handleWaitingLink(chatID int64, linkText string) error {
	if strings.HasPrefix(linkText, "/") {
		slog.Info("Dialog interrupted by command in waiting link",
			slog.Int64("chat_id", chatID),
			slog.String("command", linkText))
		h.state.Delete(chatID)
		return h.sendMessage(chatID, "Диалог прерван. Введите /track для начала заново.")
	}

	if !isValidURL(linkText) {
		slog.Warn("Invalid URL received",
			slog.Int64("chat_id", chatID),
			slog.String("input", linkText))
		return h.sendMessage(chatID, "Некорректная ссылка. Попробуй ещё раз:")
	}

	slog.Info("Link received, waiting for tags",
		slog.Int64("chat_id", chatID),
		slog.String("url", linkText))

	h.state.Set(chatID, UserSession{
		State: StateWaitingTags,
		Link:  linkText,
	})

	return h.sendMessage(chatID,
		"Введите теги через запятую (или /skip для пропуска):\nПример: работа, баг, документация",
	)
}

func (h *Handler) handleWaitingTags(ctx context.Context, chatID int64, input string) error {
	var tags []string
	if firstToken(input) != "/skip" && strings.TrimSpace(input) != "" {
		tags = parseTags(input)
	}

	session := h.state.Get(chatID)

	slog.Info("Processing tags input",
		slog.Int64("chat_id", chatID),
		slog.String("url", session.Link),
		slog.Any("tags", tags))

	if registerErr := h.scrapper.RegisterChat(ctx, chatID); registerErr != nil {
		slog.Warn("Failed to register chat in scrapper",
			slog.Int64("chat_id", chatID),
			slog.Any("error", registerErr))
	}

	if addErr := h.scrapper.AddLink(session.Link, tags, chatID); addErr != nil {
		if errors.Is(addErr, domain.ErrLinkAlreadyTracked) {
			h.state.Delete(chatID)
			return h.sendMessage(chatID, "Ссылка уже отслеживается")
		}
		slog.Error("Failed to add link to scrapper",
			slog.Int64("chat_id", chatID),
			slog.String("url", session.Link),
			slog.Any("tags", tags),
			slog.Any("error", addErr))
		return h.sendMessage(chatID, "Ошибка при сохранении ссылки")
	}

	slog.Info("Link successfully added",
		slog.Int64("chat_id", chatID),
		slog.String("url", session.Link),
		slog.Any("tags", tags))

	h.state.Delete(chatID)
	return h.sendMessage(chatID, "Ссылка добавлена в отслеживание!")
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

func firstToken(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return normalizeCommand(fields[0])
}
