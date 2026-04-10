package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/application/handler"
	"link-tracker/internal/infrastructure/client"
	"link-tracker/internal/infrastructure/config"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/httpserver"
	"link-tracker/internal/infrastructure/logger"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"google.golang.org/grpc"
)

const (
	shutdownTimeout = 5 * time.Second
	updateTimeout   = 3 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("Bot application failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadBot()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	slog.SetDefault(logger.New(cfg.LogLevel))
	slog.Info("Application starting", slog.String("log_level", cfg.LogLevel))

	tgBot, err := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if err != nil {
		return fmt.Errorf("initialize bot: %w", err)
	}
	tgBot.Debug = cfg.LogLevel == "debug"
	slog.Info("Bot authorized", slog.String("bot_name", tgBot.Self.UserName))

	bot := telegram.NewBotWrapper(tgBot)
	if cmdErr := telegram.RegisterDefaultCommands(tgBot); cmdErr != nil {
		slog.Warn("Failed to register bot commands", slog.Any("error", cmdErr))
	}

	scrapperClient, closeScrapperClient, err := client.NewScrapperClient(cfg)
	if err != nil {
		return fmt.Errorf("initialize scrapper client: %w", err)
	}
	defer func() {
		if closeErr := closeScrapperClient(); closeErr != nil {
			slog.Warn("Failed to close scrapper client", slog.Any("error", closeErr))
		}
	}()

	dispatcher := newBotDispatcher(bot, scrapperClient)

	httpSrv := httpserver.NewServer(bot)
	go serveBotHTTP(httpSrv, cfg.BotHTTPAddr)

	botGRPCServer, botGRPCListener, err := startBotGRPCServer(cfg.BotGRPCAddr, bot)
	if err != nil {
		return fmt.Errorf("start bot grpc server: %w", err)
	}
	go serveBotGRPC(botGRPCServer, botGRPCListener, cfg.BotGRPCAddr)

	updates := newBotUpdates(tgBot)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("Bot started, listening for updates")

	for {
		select {
		case <-ctx.Done():
			slog.Info("Shutdown signal received, stopping bot")
			tgBot.StopReceivingUpdates()
			shutdownBot(httpSrv, botGRPCListener, botGRPCServer)
			return nil
		case update, ok := <-updates:
			if !ok {
				slog.Warn("Updates channel closed")
				return nil
			}
			if update.Message == nil {
				continue
			}
			dispatcher.Handle(ctx, bot, toHandlerMessage(update.Message))
		}
	}
}

func shutdownBot(httpSrv *httpserver.Server, botGRPCListener net.Listener, botGRPCServer *grpc.Server) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown HTTP server", slog.Any("error", shutdownErr))
	}
	cancel()

	if closeErr := botGRPCListener.Close(); closeErr != nil {
		slog.Warn("Failed to close bot gRPC listener", slog.Any("error", closeErr))
	}
	stopGRPCServer(botGRPCServer)
}

func serveBotHTTP(httpSrv *httpserver.Server, addr string) {
	slog.Info("Bot HTTP server starting", slog.String("addr", addr))
	if startErr := httpSrv.Start(addr); startErr != nil && !errors.Is(startErr, http.ErrServerClosed) {
		slog.Error("Bot HTTP server failed", slog.Any("error", startErr))
	}
}

func serveBotGRPC(botGRPCServer *grpc.Server, botGRPCListener net.Listener, addr string) {
	slog.Info("Bot gRPC server starting", slog.String("addr", addr))
	if serveErr := botGRPCServer.Serve(botGRPCListener); serveErr != nil {
		slog.Error("Bot gRPC server failed", slog.Any("error", serveErr))
	}
}

func startBotGRPCServer(addr string, sender grpcinfra.BotSender) (*grpc.Server, net.Listener, error) {
	lc := net.ListenConfig{}
	lis, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen grpc: %w", err)
	}

	server := grpc.NewServer()
	pb.RegisterBotServiceServer(server, grpcinfra.NewBotService(sender))
	return server, lis, nil
}

func stopGRPCServer(server *grpc.Server) {
	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(updateTimeout):
		server.Stop()
	}
}

func newBotDispatcher(bot telegram.BotAPI, scrapperClient handler.ScrapperClient) *handler.Dispatcher {
	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	commandHandler := handler.NewHandler(bot, state, scrapperClient)
	return handler.NewDispatcher(userRepo, commandHandler)
}

func newBotUpdates(tgBot *tgbotapi.BotAPI) <-chan tgbotapi.Update {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	return tgBot.GetUpdatesChan(u)
}

func toHandlerMessage(msg *tgbotapi.Message) handler.Message {
	if msg == nil {
		return handler.Message{}
	}

	message := handler.Message{
		Text:      msg.Text,
		MessageID: msg.MessageID,
	}
	if msg.Chat != nil {
		message.ChatID = msg.Chat.ID
	}
	if msg.From != nil {
		message.UserID = msg.From.ID
		message.Username = msg.From.UserName
	}
	return message
}
