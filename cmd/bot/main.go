package main

import (
	"context"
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

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("Failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	log := logger.New(cfg.LogLevel)
	slog.SetDefault(log)
	slog.Info("Application starting", slog.String("log_level", cfg.LogLevel))

	tgBot, err := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if err != nil {
		slog.Error("Failed to initialize bot", slog.String("error", err.Error()))
		os.Exit(1)
	}
	tgBot.Debug = cfg.LogLevel == "debug"
	slog.Info("Bot authorized", slog.String("bot_name", tgBot.Self.UserName))

	bot := telegram.NewBotWrapper(tgBot)

	if err := telegram.RegisterDefaultCommands(tgBot); err != nil {
		slog.Warn("Failed to register bot commands", slog.String("error", err.Error()))
	}

	scrapperClient, closeScrapperClient, err := buildScrapperClient()
	if err != nil {
		slog.Error("Failed to initialize scrapper client", slog.String("error", err.Error()))
		os.Exit(1)
	}

	userRepo := repository.NewInMemoryUserRepo()
	state := handler.NewInMemoryState()
	commandHandler := handler.NewHandler(bot, state, scrapperClient)
	dispatcher := handler.NewDispatcher(userRepo, commandHandler)

	httpAddr := strings.TrimSpace(os.Getenv("BOT_HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":8081"
	}
	httpSrv := httpserver.NewServer(bot)
	go func() {
		slog.Info("Bot HTTP server starting", slog.String("addr", httpAddr))
		if err := httpSrv.Start(httpAddr); err != nil && err != http.ErrServerClosed {
			slog.Error("Bot HTTP server failed", slog.String("error", err.Error()))
		}
	}()

	grpcAddr := strings.TrimSpace(os.Getenv("BOT_GRPC_ADDR"))
	if grpcAddr == "" {
		grpcAddr = ":8091"
	}
	botGRPCServer, botGRPCListener, err := startBotGRPCServer(grpcAddr, bot)
	if err != nil {
		slog.Error("Failed to start Bot gRPC server", slog.String("error", err.Error()))
		os.Exit(1)
	}
	go func() {
		slog.Info("Bot gRPC server starting", slog.String("addr", grpcAddr))
		if err := botGRPCServer.Serve(botGRPCListener); err != nil {
			slog.Error("Bot gRPC server failed", slog.String("error", err.Error()))
		}
	}()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := tgBot.GetUpdatesChan(u)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("Bot started, listening for updates")

	for {
		select {
		case <-ctx.Done():
			slog.Info("Shutdown signal received, stopping bot")
			tgBot.StopReceivingUpdates()

			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := httpSrv.Shutdown(shutdownCtx); err != nil {
				slog.Warn("Failed to shutdown HTTP server", slog.String("error", err.Error()))
			}
			cancel()

			_ = botGRPCListener.Close()
			stopGRPCServer(botGRPCServer)

			if err := closeScrapperClient(); err != nil {
				slog.Warn("Failed to close scrapper client", slog.String("error", err.Error()))
			}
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

func buildScrapperClient() (handler.ScrapperClient, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(os.Getenv("SCRAPPER_TRANSPORT")))
	if transport == "grpc" {
		grpcAddr := strings.TrimSpace(os.Getenv("SCRAPPER_GRPC_ADDR"))
		if grpcAddr == "" {
			grpcAddr = "localhost:8090"
		}

		grpcClient, err := client.NewScrapperGRPCClient(grpcAddr)
		if err != nil {
			return nil, nil, err
		}
		return grpcClient, grpcClient.Close, nil
	}

	scrapperURL := strings.TrimSpace(os.Getenv("SCRAPPER_URL"))
	if scrapperURL == "" {
		scrapperURL = "http://localhost:8080"
	}

	httpClient := client.NewScrapperHTTPClient(scrapperURL, http.DefaultClient)
	return httpClient, func() error { return nil }, nil
}

func startBotGRPCServer(addr string, sender grpcinfra.BotSender) (*grpc.Server, net.Listener, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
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
	case <-time.After(3 * time.Second):
		server.Stop()
	}
}
