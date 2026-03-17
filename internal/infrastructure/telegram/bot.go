package telegram

import (
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Интерфейс для работы с Telegram Bot API
// Для тестируемости (можно подменить мок-объектом)
type BotAPI interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

// Обёртка над tgbotapi.BotAPI для совместимости
type BotWrapper struct {
	api *tgbotapi.BotAPI
}

func NewBotWrapper(bot *tgbotapi.BotAPI) *BotWrapper {
	return &BotWrapper{api: bot}
}

func (w *BotWrapper) SendMessage(chatID int64, text string, replyTo int) error {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyToMessageID = replyTo

	_, err := w.api.Send(msg)
	return err
}
