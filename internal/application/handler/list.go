package handler

import (
	"fmt"
	"strings"
)

// HandleList обрабатывает команду /list [tag].
func (h *Handler) HandleList(chatID int64, tag *string) error {
	links, err := h.scrapper.ListLinks(chatID, tag)
	if err != nil {
		return h.telegram.SendMessage(chatID, "Не удалось получить список ссылок", 0)
	}
	if len(links) == 0 {
		return h.telegram.SendMessage(chatID, "У вас нет отслеживаемых ссылок", 0)
	}

	var sb strings.Builder
	sb.WriteString("Ваши ссылки:\n\n")
	for i, link := range links {
		sb.WriteString(fmt.Sprintf("%d. %s", i+1, link.URL))
		if len(link.Tags) > 0 {
			sb.WriteString(fmt.Sprintf(" [%s]", strings.Join(link.Tags, ", ")))
		}
		sb.WriteString("\n")
	}
	return h.telegram.SendMessage(chatID, sb.String(), 0)
}
