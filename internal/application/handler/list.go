package handler

import (
	"fmt"
	"strings"
)

// HandleList обрабатывает команду /list [tag]
func (h *Handler) HandleList(chatID int64, tag *string) error {
	links, listErr := h.scrapper.ListLinks(chatID, tag)
	if listErr != nil {
		return h.sendMessage(chatID, "Не удалось получить список ссылок")
	}
	if len(links) == 0 {
		return h.sendMessage(chatID, "У вас нет отслеживаемых ссылок")
	}

	var sb strings.Builder
	sb.WriteString("Ваши ссылки:\n\n")
	for i, link := range links {
		fmt.Fprintf(&sb, "%d. %s", i+1, link.URL)
		if len(link.Tags) > 0 {
			fmt.Fprintf(&sb, " [%s]", strings.Join(link.Tags, ", "))
		}
		sb.WriteString("\n")
	}
	return h.sendMessage(chatID, sb.String())
}
