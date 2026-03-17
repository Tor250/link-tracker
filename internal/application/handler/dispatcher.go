package handler

import (
	"context"
	"log/slog"
	"strings"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type Dispatcher struct {
	userRepo domain.UserRepository
	handlers map[string]CommandHandler
}

type CommandHandler func(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message)

func NewDispatcher(userRepo domain.UserRepository) *Dispatcher {
	d := &Dispatcher{
		userRepo: userRepo,
		handlers: make(map[string]CommandHandler),
	}
	d.registerCommands()
	return d
}

func (d *Dispatcher) registerCommands() {
	d.handlers["/start"] = d.handleStart
	d.handlers["/help"] = d.handleHelp
}

func (d *Dispatcher) Handle(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if msg == nil || msg.From == nil {
		slog.Warn("Received message without sender")
		return
	}

	if msg.Text == "" {
		return
	}

	cmd := msg.Command()
	if cmd != "" {
		cmd = "/" + cmd // унифицируем оба случая (msg.Command и fallback случай для тестирования)
	} else {
		cmd = strings.ToLower(strings.Split(msg.Text, " ")[0]) // вариант для тестирования
	}

	if handler, ok := d.handlers[cmd]; ok {
		handler(ctx, bot, msg)
		return
	}

	d.handleUnknown(ctx, bot, msg)
}

func (d *Dispatcher) handleStart(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if msg.From == nil {
		slog.Warn("handleStart: msg.From is nil")
		return
	}
	user := &domain.User{
		ID:       msg.From.ID,
		Username: msg.From.UserName,
	}
	if err := d.userRepo.Upsert(ctx, user); err != nil {
		slog.Error("Failed to save user",
			slog.Int64("user_id", msg.From.ID),
			slog.String("error", err.Error()))
	}

	text := "Добро пожаловать! Используйте /help, чтобы посмотреть доступные команды."
	if err := bot.SendMessage(msg.Chat.ID, text, msg.MessageID); err != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}

	slog.Info("Command /start executed", slog.Int64("user_id", msg.From.ID))
}

func (d *Dispatcher) handleHelp(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if msg.From == nil {
		slog.Warn("handleHelp: msg.From is nil")
		return
	}
	text := "Доступные команды:\n" +
		"/start - начать работу с ботом\n" +
		"/help - показать эту справку"

	if err := bot.SendMessage(msg.Chat.ID, text, msg.MessageID); err != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}

	slog.Info("Command /help executed", slog.Int64("user_id", msg.From.ID))
}

func (d *Dispatcher) handleUnknown(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	text := "Неизвестная команда. Воспользуйтесь /help, чтобы посмотреть список доступных команд."

	if err := bot.SendMessage(msg.Chat.ID, text, msg.MessageID); err != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}

	slog.Warn("Unknown command received",
		slog.Int64("user_id", msg.From.ID),
		slog.String("command", msg.Text))
}
