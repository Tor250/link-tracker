package domain

import "time"

type Link struct {
	URL       string    `json:"url"`
	Tags      []string  `json:"tags"`
	ChatID    int64     `json:"chatId"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Tag struct {
	ChatID int64  `json:"chatId"`
	URL    string `json:"url"`
	Name   string `json:"tag"`
}

type LinkUpdate struct {
	ID          int64   `json:"id"`
	URL         string  `json:"url"`
	Description string  `json:"description"`
	Author      string  `json:"author"`
	TgChatIDs   []int64 `json:"tgChatIds"`
	Priority    string  `json:"priority"`
}
