package botapp

import (
	"context"
	"database/sql"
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

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"google.golang.org/grpc"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/application/handler"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"link-tracker/internal/infrastructure/config"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/httpserver"
	pginfra "link-tracker/internal/infrastructure/postgres"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/telegram"
)

const (
	shutdownTimeout = 5 * time.Second
	updateTimeout   = 3 * time.Second
)

type App struct {
	db                  *sql.DB
	closeScrapperClient func() error
	tgBot               *tgbotapi.BotAPI
	bot                 telegram.BotAPI
	dispatcher          *handler.Dispatcher
	httpSrv             *httpserver.Server
	grpcServer          *grpc.Server
	grpcListener        net.Listener
	updates             <-chan tgbotapi.Update
}

func New(cfg *config.Config) (*App, error) {
	db, dbErr := pginfra.Open(cfg.DatabaseURL)
	if dbErr != nil {
		return nil, fmt.Errorf("open postgres: %w", dbErr)
	}

	if migrateErr := pginfra.Migrate(cfg.DatabaseURL); migrateErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("run migrations: %w", migrateErr)
	}

	userRepo, repoErr := repository.NewPostgresUserRepo(db, cfg.AccessType)
	if repoErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create user repository: %w", repoErr)
	}

	tgBot, botErr := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if botErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize bot: %w", botErr)
	}
	tgBot.Debug = cfg.LogLevel == "debug"
	slog.Info("Bot authorized", slog.String("bot_name", tgBot.Self.UserName))

	bot := telegram.NewBotWrapper(tgBot)
	if cmdErr := telegram.RegisterDefaultCommands(tgBot); cmdErr != nil {
		slog.Warn("Failed to register bot commands", slog.String("error", cmdErr.Error()))
	}

	scrapperClient, closeScrapperClient, clientErr := buildScrapperClient()
	if clientErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize scrapper client: %w", clientErr)
	}

	dispatcher := newBotDispatcher(userRepo, bot, scrapperClient)

	httpSrv := httpserver.NewServer(bot)
	grpcAddr := getEnvOrDefault("BOT_GRPC_ADDR", ":8091")
	grpcServer, grpcListener, grpcErr := startBotGRPCServer(grpcAddr, bot)
	if grpcErr != nil {
		_ = closeScrapperClient()
		_ = db.Close()
		return nil, fmt.Errorf("start bot grpc server: %w", grpcErr)
	}

	return &App{
		db:                  db,
		closeScrapperClient: closeScrapperClient,
		tgBot:               tgBot,
		bot:                 bot,
		dispatcher:          dispatcher,
		httpSrv:             httpSrv,
		grpcServer:          grpcServer,
		grpcListener:        grpcListener,
		updates:             newBotUpdates(tgBot),
	}, nil
}

func (a *App) Run() error {
	httpAddr := getEnvOrDefault("BOT_HTTP_ADDR", ":8081")
	go serveBotHTTP(a.httpSrv, httpAddr)
	go serveBotGRPC(a.grpcServer, a.grpcListener, getEnvOrDefault("BOT_GRPC_ADDR", ":8091"))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("Bot started, listening for updates")

	for {
		select {
		case <-ctx.Done():
			slog.Info("Shutdown signal received, stopping bot")
			a.tgBot.StopReceivingUpdates()
			a.shutdown()
			return nil
		case update, ok := <-a.updates:
			if !ok {
				slog.Warn("Updates channel closed")
				a.shutdown()
				return nil
			}
			if update.Message == nil {
				continue
			}
			a.dispatcher.Handle(ctx, a.bot, update.Message)
		}
	}
}

func (a *App) Close() {
	if a.closeScrapperClient != nil {
		if closeErr := a.closeScrapperClient(); closeErr != nil {
			slog.Warn("Failed to close scrapper client", slog.String("error", closeErr.Error()))
		}
	}
	if a.db != nil {
		if closeErr := a.db.Close(); closeErr != nil {
			slog.Warn("Failed to close postgres connection", slog.String("error", closeErr.Error()))
		}
	}
}

func (a *App) shutdown() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := a.httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown HTTP server", slog.String("error", shutdownErr.Error()))
	}
	cancel()

	if closeErr := a.grpcListener.Close(); closeErr != nil {
		slog.Warn("Failed to close bot gRPC listener", slog.String("error", closeErr.Error()))
	}
	stopGRPCServer(a.grpcServer)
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

func newBotDispatcher(userRepo domain.UserRepository, bot telegram.BotAPI, scrapperClient handler.ScrapperClient) *handler.Dispatcher {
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
