package telegram

import (
	"fmt"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// BotAPI interface для работы с Telegram Bot API
// Для тестируемости (можно подменить мок-объектом)
type BotAPI interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

// BotWrapper - обёртка над tgbotapi.BotAPI для совместимости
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
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}
	return nil
}
