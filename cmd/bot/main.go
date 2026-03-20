package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"

	"link-tracker/internal/application/handler"
	"link-tracker/internal/infrastructure/config"
	"link-tracker/internal/infrastructure/logger"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func main() {
	// 1. Загрузка конфигурации
	cfg, err := config.Load()
	if err != nil {
		slog.Error("Failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// 2. Инициализация логгера
	log := logger.New(cfg.LogLevel)
	slog.SetDefault(log)
	slog.Info("Application starting", slog.String("log_level", cfg.LogLevel))

	// 3. Инициализация Telegram бота
	tgBot, err := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if err != nil {
		slog.Error("Failed to initialize bot", slog.String("error", err.Error()))
		os.Exit(1)
	}
	tgBot.Debug = cfg.LogLevel == "debug"
	slog.Info("Bot authorized", slog.String("bot_name", tgBot.Self.UserName))

	// 4. Обёртка бота для интерфейса
	bot := telegram.NewBotWrapper(tgBot)

	// 5. Регистрация команд в меню
	err = registerCommands(tgBot)
	if err != nil {
		slog.Warn("Failed to register bot commands", slog.String("error", err.Error()))
	}

	// 6. Инициализация зависимостей
	userRepo := repository.NewInMemoryUserRepo()
	dispatcher := handler.NewDispatcher(userRepo)

	// 7. Запуск обработки сообщений
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := tgBot.GetUpdatesChan(u)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	slog.Info("Bot started, listening for updates")

	for {
		select {
		case <-ctx.Done():
			slog.Info("Shutdown signal received, stopping bot")
			return
		case update, ok := <-updates:
			if !ok {
				slog.Warn("Updates channel closed")
				return
			}
			if update.Message == nil {
				continue
			}
			dispatcher.Handle(ctx, bot, update.Message)
		}
	}
}

func registerCommands(bot *tgbotapi.BotAPI) error {
	commands := []tgbotapi.BotCommand{
		{Command: "start", Description: "Начать работу с ботом"},
		{Command: "help", Description: "Показать список доступных команд"},
	}
	if _, err := bot.Request(tgbotapi.NewSetMyCommands(commands...)); err != nil {
		return fmt.Errorf("failed to register bot commands: %w", err)
	}
	return nil
}
