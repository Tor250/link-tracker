package telegram

import (
	"fmt"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// RegisterDefaultCommands регистрирует команды по умолчанию для бота
func RegisterDefaultCommands(bot *tgbotapi.BotAPI) error {
	commands := []tgbotapi.BotCommand{
		{Command: "start", Description: "Начать работу с ботом"},
		{Command: "help", Description: "Показать список доступных команд"},
		{Command: "track", Description: "Начать отслеживание ссылки"},
		{Command: "list", Description: "Показать отслеживаемые ссылки"},
		{Command: "untrack", Description: "Прекратить отслеживание ссылки"},
		{Command: "cancel", Description: "Отменить текущий диалог"},
	}

	if _, err := bot.Request(tgbotapi.NewSetMyCommands(commands...)); err != nil {
		return fmt.Errorf("failed to register bot commands: %w", err)
	}
	return nil
}
