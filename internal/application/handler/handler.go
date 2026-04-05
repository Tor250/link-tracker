package handler

import (
	"context"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/telegram"
)

// ScrapperClient - клиент для взаимодействия с сервисом Scrapper со стороны бота
type ScrapperClient interface {
	AddLink(linkURL string, tags []string, chatID int64) error
	RemoveLink(linkURL string, chatID int64) error
	ListLinks(chatID int64, tag *string) ([]domain.Link, error)
	RegisterChat(ctx context.Context, chatID int64) error
}

// Handler содержит логику обработки команд track/list/untrack
type Handler struct {
	telegram telegram.BotAPI
	state    StateStorage
	scrapper ScrapperClient
}

func NewHandler(
	telegram telegram.BotAPI,
	state StateStorage,
	scrapper ScrapperClient,
) *Handler {
	return &Handler{
		telegram: telegram,
		state:    state,
		scrapper: scrapper,
	}
}
