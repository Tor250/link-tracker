package handler

import (
	"context"
	"time"

	"link-tracker/internal/domain"
	metrics "link-tracker/internal/infrastructure/metrics"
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
	metrics  *metrics.BotMetrics
}

type Option func(*Handler)

// WithMetrics подключает бизнес-метрики Bot-сервиса.
func WithMetrics(m *metrics.BotMetrics) Option {
	return func(h *Handler) {
		h.metrics = m
	}
}

func NewHandler(
	telegram telegram.BotAPI,
	state StateStorage,
	scrapper ScrapperClient,
	opts ...Option,
) *Handler {
	h := &Handler{
		telegram: telegram,
		state:    state,
		scrapper: scrapper,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func (h *Handler) observeCommand(command string, startedAt time.Time) {
	if h == nil || h.metrics == nil {
		return
	}
	h.metrics.ObserveCommand(command, time.Since(startedAt))
}
