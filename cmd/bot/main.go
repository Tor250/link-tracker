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
	"strings"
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
		slog.Error("Bot application failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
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
		slog.Warn("Failed to register bot commands", slog.String("error", cmdErr.Error()))
	}

	scrapperClient, closeScrapperClient, err := buildScrapperClient()
	if err != nil {
		return fmt.Errorf("initialize scrapper client: %w", err)
	}
	defer func() {
		if closeErr := closeScrapperClient(); closeErr != nil {
			slog.Warn("Failed to close scrapper client", slog.String("error", closeErr.Error()))
		}
	}()

	dispatcher := newBotDispatcher(bot, scrapperClient)

	httpAddr := getEnvOrDefault("BOT_HTTP_ADDR", ":8081")
	httpSrv := httpserver.NewServer(bot)
	go serveBotHTTP(httpSrv, httpAddr)

	grpcAddr := getEnvOrDefault("BOT_GRPC_ADDR", ":8091")
	botGRPCServer, botGRPCListener, err := startBotGRPCServer(grpcAddr, bot)
	if err != nil {
		return fmt.Errorf("start bot grpc server: %w", err)
	}
	go serveBotGRPC(botGRPCServer, botGRPCListener, grpcAddr)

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
			dispatcher.Handle(ctx, bot, update.Message)
		}
	}
}

func shutdownBot(httpSrv *httpserver.Server, botGRPCListener net.Listener, botGRPCServer *grpc.Server) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown HTTP server", slog.String("error", shutdownErr.Error()))
	}
	cancel()

	if closeErr := botGRPCListener.Close(); closeErr != nil {
		slog.Warn("Failed to close bot gRPC listener", slog.String("error", closeErr.Error()))
	}
	stopGRPCServer(botGRPCServer)
}

func buildScrapperClient() (handler.ScrapperClient, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(os.Getenv("SCRAPPER_TRANSPORT")))
	if transport == "grpc" {
		grpcAddr := getEnvOrDefault("SCRAPPER_GRPC_ADDR", "localhost:8090")
		grpcClient, err := client.NewScrapperGRPCClient(grpcAddr)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize scrapper grpc client: %w", err)
		}
		return grpcClient, grpcClient.Close, nil
	}

	scrapperURL := getEnvOrDefault("SCRAPPER_URL", "http://localhost:8080")
	httpClient := client.NewScrapperHTTPClient(scrapperURL, http.DefaultClient)
	return httpClient, func() error { return nil }, nil
}

func serveBotHTTP(httpSrv *httpserver.Server, addr string) {
	slog.Info("Bot HTTP server starting", slog.String("addr", addr))
	if startErr := httpSrv.Start(addr); startErr != nil && !errors.Is(startErr, http.ErrServerClosed) {
		slog.Error("Bot HTTP server failed", slog.String("error", startErr.Error()))
	}
}

func serveBotGRPC(botGRPCServer *grpc.Server, botGRPCListener net.Listener, addr string) {
	slog.Info("Bot gRPC server starting", slog.String("addr", addr))
	if serveErr := botGRPCServer.Serve(botGRPCListener); serveErr != nil {
		slog.Error("Bot gRPC server failed", slog.String("error", serveErr.Error()))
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

func getEnvOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
