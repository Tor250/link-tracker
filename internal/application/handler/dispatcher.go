package handler

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/telegram"
)

type Dispatcher struct {
	userRepo domain.UserRepository
	handler  *Handler
	handlers map[string]CommandHandler
}

type CommandHandler func(ctx context.Context, bot telegram.BotAPI, msg Message)

const minCommandArgs = 2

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

func (d *Dispatcher) Handle(ctx context.Context, bot telegram.BotAPI, msg Message) {
	if msg.ChatID == 0 || msg.UserID == 0 {
		slog.Warn("Received message without sender")
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}

	if d.handler != nil {
		session := d.handler.state.Get(msg.ChatID)
		if session.State != StateIdle {
			if inputErr := d.handler.HandleUserInput(ctx, msg.ChatID, text); inputErr != nil {
				slog.Error("Failed to handle user input",
					slog.Int64("chat_id", msg.ChatID),
					slog.Any("error", inputErr))
			}
			return
		}
	}

	parts := strings.Fields(text)
	if len(parts) == 0 {
		return
	}
	cmd := normalizeCommand(parts[0])

	if handler, ok := d.handlers[cmd]; ok {
		startedAt := time.Now()
		handler(ctx, bot, msg)
		d.observeCommand(cmd, startedAt)
		return
	}

	startedAt := time.Now()
	d.handleUnknown(ctx, bot, msg)
	d.observeCommand("unknown", startedAt)
}

func (d *Dispatcher) handleStart(ctx context.Context, bot telegram.BotAPI, msg Message) {
	user := &domain.User{
		ID:       msg.UserID,
		Username: msg.Username,
	}
	if upsertErr := d.userRepo.Upsert(ctx, user); upsertErr != nil {
		slog.Error("Failed to save user",
			slog.Int64("user_id", msg.UserID),
			slog.Any("error", upsertErr))
	}

	text := "Добро пожаловать! Используйте /help, чтобы посмотреть доступные команды."
	if sendErr := bot.SendMessage(msg.ChatID, text, msg.MessageID); sendErr != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", sendErr))
	}

	slog.Info("Command /start executed", slog.Int64("user_id", msg.UserID))
}

func (d *Dispatcher) handleHelp(_ context.Context, bot telegram.BotAPI, msg Message) {
	text := "Доступные команды:\n" +
		"/start - начать работу с ботом\n" +
		"/help - показать эту справку\n" +
		"/track - начать отслеживание ссылки (диалог)\n" +
		"/list [tag] - показать отслеживаемые ссылки\n" +
		"/untrack <url> - прекратить отслеживание\n" +
		"/cancel - прервать текущий диалог"

	if sendErr := bot.SendMessage(msg.ChatID, text, msg.MessageID); sendErr != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", sendErr))
	}

	slog.Info("Command /help executed", slog.Int64("user_id", msg.UserID))
}

func (d *Dispatcher) handleUnknown(_ context.Context, bot telegram.BotAPI, msg Message) {
	text := "Неизвестная команда. Воспользуйтесь /help, чтобы посмотреть список доступных команд."

	if sendErr := bot.SendMessage(msg.ChatID, text, msg.MessageID); sendErr != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", sendErr))
	}

	slog.Warn("Unknown command received",
		slog.Int64("user_id", msg.UserID),
		slog.String("command", msg.Text))
}

func (d *Dispatcher) handleTrack(_ context.Context, bot telegram.BotAPI, msg Message) {
	if d.handler == nil {
		if sendErr := bot.SendMessage(msg.ChatID, "Команда недоступна", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	if startErr := d.handler.HandleTrackStart(msg.ChatID); startErr != nil {
		slog.Error("Failed to start track flow",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", startErr))
	}
}

func (d *Dispatcher) handleList(_ context.Context, bot telegram.BotAPI, msg Message) {
	if d.handler == nil {
		if sendErr := bot.SendMessage(msg.ChatID, "Команда недоступна", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	var tag *string
	if args := strings.Fields(msg.Text); len(args) > 1 {
		t := args[1]
		tag = &t
	}

	if listErr := d.handler.HandleList(msg.ChatID, tag); listErr != nil {
		slog.Error("Failed to handle list",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", listErr))
	}
}

func (d *Dispatcher) handleUntrack(_ context.Context, bot telegram.BotAPI, msg Message) {
	if d.handler == nil {
		if sendErr := bot.SendMessage(msg.ChatID, "Команда недоступна", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	args := strings.Fields(msg.Text)
	if len(args) < minCommandArgs {
		if sendErr := bot.SendMessage(msg.ChatID, "Укажите ссылку: /untrack <url>", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	if untrackErr := d.handler.HandleUntrack(msg.ChatID, args[1]); untrackErr != nil {
		slog.Error("Failed to handle untrack",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", untrackErr))
	}
}

func (d *Dispatcher) handleCancel(_ context.Context, bot telegram.BotAPI, msg Message) {
	if d.handler == nil {
		if sendErr := bot.SendMessage(msg.ChatID, "Команда недоступна", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	session := d.handler.state.Get(msg.ChatID)
	if session.State == StateIdle {
		if sendErr := bot.SendMessage(msg.ChatID, "Нет активного диалога", msg.MessageID); sendErr != nil {
			slog.Error("Failed to send message",
				slog.Int64("chat_id", msg.ChatID),
				slog.Any("error", sendErr))
		}
		return
	}

	d.handler.state.Delete(msg.ChatID)
	if sendErr := bot.SendMessage(msg.ChatID, "Операция отменена", msg.MessageID); sendErr != nil {
		slog.Error("Failed to send message",
			slog.Int64("chat_id", msg.ChatID),
			slog.Any("error", sendErr))
	}
}

func (d *Dispatcher) observeCommand(command string, startedAt time.Time) {
	if d == nil || d.handler == nil {
		return
	}
	d.handler.observeCommand(command, startedAt)
}

func (d *Dispatcher) registerCommands() {
	d.handlers["/start"] = d.handleStart
	d.handlers["/help"] = d.handleHelp
	d.handlers["/track"] = d.handleTrack
	d.handlers["/list"] = d.handleList
	d.handlers["/untrack"] = d.handleUntrack
	d.handlers["/cancel"] = d.handleCancel
}

func normalizeCommand(raw string) string {
	cmd := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(cmd, "@"); i >= 0 {
		cmd = cmd[:i]
	}
	return cmd
}
