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
	handler  *Handler
	handlers map[string]CommandHandler
}

type CommandHandler func(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message)

// NewDispatcher сохраняет совместимость конструктора с hw-1 и опционально принимает расширенный handler для hw-2.
func NewDispatcher(userRepo domain.UserRepository, h ...*Handler) *Dispatcher {
	var commandHandler *Handler
	if len(h) > 0 {
		commandHandler = h[0]
	}

	d := &Dispatcher{
		userRepo: userRepo,
		handler:  commandHandler,
		handlers: make(map[string]CommandHandler),
	}
	d.registerCommands()
	return d
}

func (d *Dispatcher) Handle(ctx context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if msg == nil || msg.From == nil {
		slog.Warn("Received message without sender")
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	if d.handler != nil {
		session := d.handler.state.Get(msg.Chat.ID)
		if session.State != StateIdle {
			if err := d.handler.HandleUserInput(msg.Chat.ID, text); err != nil {
				slog.Error("Failed to handle user input",
					slog.Int64("chat_id", msg.Chat.ID),
					slog.String("error", err.Error()))
			}
			return
		}
	}

	cmd := msg.Command()
	if cmd != "" {
		cmd = "/" + strings.ToLower(cmd)
	} else {
		parts := strings.Fields(text)
		if len(parts) == 0 {
			return
		}
		cmd = strings.ToLower(parts[0])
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

func (d *Dispatcher) handleHelp(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if msg.From == nil {
		slog.Warn("handleHelp: msg.From is nil")
		return
	}

	text := "Доступные команды:\n" +
		"/start - начать работу с ботом\n" +
		"/help - показать эту справку\n" +
		"/track - начать отслеживание ссылки (диалог)\n" +
		"/list [tag] - показать отслеживаемые ссылки\n" +
		"/untrack <url> - прекратить отслеживание\n" +
		"/cancel - прервать текущий диалог"

	if err := bot.SendMessage(msg.Chat.ID, text, msg.MessageID); err != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}

	slog.Info("Command /help executed", slog.Int64("user_id", msg.From.ID))
}

func (d *Dispatcher) handleUnknown(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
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

func (d *Dispatcher) handleTrack(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if d.handler == nil {
		if err := bot.SendMessage(msg.Chat.ID, "Команда недоступна", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	if err := d.handler.HandleTrackStart(msg.Chat.ID); err != nil {
		slog.Error("Failed to start track flow",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}
}

func (d *Dispatcher) handleList(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if d.handler == nil {
		if err := bot.SendMessage(msg.Chat.ID, "Команда недоступна", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	var tag *string
	if args := strings.Fields(msg.Text); len(args) > 1 {
		t := args[1]
		tag = &t
	}

	if err := d.handler.HandleList(msg.Chat.ID, tag); err != nil {
		slog.Error("Failed to handle list",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}
}

func (d *Dispatcher) handleUntrack(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if d.handler == nil {
		if err := bot.SendMessage(msg.Chat.ID, "Команда недоступна", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		if err := bot.SendMessage(msg.Chat.ID, "Укажите ссылку: /untrack <url>", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	if err := d.handler.HandleUntrack(msg.Chat.ID, args[1]); err != nil {
		slog.Error("Failed to handle untrack",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}
}

func (d *Dispatcher) handleCancel(_ context.Context, bot telegram.BotAPI, msg *tgbotapi.Message) {
	if d.handler == nil {
		if err := bot.SendMessage(msg.Chat.ID, "Команда недоступна", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	session := d.handler.state.Get(msg.Chat.ID)
	if session.State == StateIdle {
		if err := bot.SendMessage(msg.Chat.ID, "Нет активного диалога", msg.MessageID); err != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.Chat.ID),
				slog.String("error", err.Error()))
		}
		return
	}

	d.handler.state.Delete(msg.Chat.ID)
	if err := bot.SendMessage(msg.Chat.ID, "Операция отменена", msg.MessageID); err != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.Chat.ID),
			slog.String("error", err.Error()))
	}
}

func (d *Dispatcher) registerCommands() {
	d.handlers["/start"] = d.handleStart
	d.handlers["/help"] = d.handleHelp
	d.handlers["/track"] = d.handleTrack
	d.handlers["/list"] = d.handleList
	d.handlers["/untrack"] = d.handleUntrack
	d.handlers["/cancel"] = d.handleCancel
}
