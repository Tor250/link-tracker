package handler

import (
	"context"
	"log/slog"
	"strings"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type Dispatcher struct {
	userRepo domain.UserRepository
	handlers map[string]CommandHandler
}

type CommandHandler func(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message)

func NewDispatcher(userRepo *repository.InMemoryUserRepo) *Dispatcher {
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
	if msg.Text == "" {
		return
	}

	cmd := strings.ToLower(strings.Split(msg.Text, " ")[0])

	if handler, ok := d.handlers[cmd]; ok {
		handler(ctx, bot, msg)
		return
	}

	d.handleUnknown(ctx, bot, msg)
}

func (d *Dispatcher) handleStart(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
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
	reply := tgbotapi.NewMessage(msg.Chat.ID, text)
	reply.ReplyToMessageID = msg.MessageID
	_, _ = bot.Send(reply)

	slog.Info("Command /start executed", slog.Int64("user_id", msg.From.ID))
}

func (d *Dispatcher) handleHelp(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	text := "Доступные команды:\n" +
		"/start - начать работу с ботом\n" +
		"/help - показать эту справку"

	reply := tgbotapi.NewMessage(msg.Chat.ID, text)
	reply.ReplyToMessageID = msg.MessageID
	_, _ = bot.Send(reply)

	slog.Info("Command /help executed", slog.Int64("user_id", msg.From.ID))
}

func (d *Dispatcher) handleUnknown(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	text := "Неизвестная команда. Воспользуйтесь /help, чтобы посмотреть список доступных команд."

	reply := tgbotapi.NewMessage(msg.Chat.ID, text)
	reply.ReplyToMessageID = msg.MessageID
	_, _ = bot.Send(reply)

	slog.Warn("Unknown command received",
		slog.Int64("user_id", msg.From.ID),
		slog.String("command", msg.Text))
}
