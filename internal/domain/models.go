package domain

import "time"

type Link struct {
	URL       string    `json:"url"`
	Tags      []string  `json:"tags"`
	ChatID    int64     `json:"chatId"`
	UpdatedAt time.Time `json:"updated_at"`
}

type LinkUpdate struct {
	ID          int64   `json:"id"`
	URL         string  `json:"url"`
	Description string  `json:"description"`
	TgChatIDs   []int64 `json:"tgChatIds"`
}
