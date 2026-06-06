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
	kafkainfra "link-tracker/internal/infrastructure/kafka"
	metrics "link-tracker/internal/infrastructure/metrics"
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
	rawBot              *tgbotapi.BotAPI
	messageSender       telegram.BotAPI
	dispatcher          *handler.Dispatcher
	metrics             *metrics.BotMetrics
	metricsPushInterval time.Duration
	metricsSrv          *http.Server
	metricsAddr         string
	httpSrv             *httpserver.Server
	httpAddr            string
	grpcServer          *grpc.Server
	grpcListener        net.Listener
	grpcAddr            string
	updates             <-chan tgbotapi.Update
	kafkaConsumer       *kafkainfra.Consumer
}

func New(cfg *config.Config) (_ *App, err error) {
	db, dbErr := pginfra.Open(cfg.DatabaseURL)
	if dbErr != nil {
		return nil, fmt.Errorf("open postgres: %w", dbErr)
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()

	if migrateErr := pginfra.Migrate(cfg.DatabaseURL); migrateErr != nil {
		return nil, fmt.Errorf("run migrations: %w", migrateErr)
	}

	botMetrics := metrics.NewBotMetrics(cfg.MetricsPushGatewayURL)

	userRepo, repoErr := repository.NewPostgresUserRepo(db, cfg.AccessType)
	if repoErr != nil {
		return nil, fmt.Errorf("create user repository: %w", repoErr)
	}

	tgBot, botErr := tgbotapi.NewBotAPI(cfg.TelegramToken)
	if botErr != nil {
		return nil, fmt.Errorf("initialize bot: %w", botErr)
	}
	tgBot.Debug = cfg.LogLevel == "debug"
	slog.Info("Bot authorized", slog.String("bot_name", tgBot.Self.UserName))

	bot := telegram.NewBotWrapper(tgBot)
	if cmdErr := telegram.RegisterDefaultCommands(tgBot); cmdErr != nil {
		slog.Warn("Failed to register bot commands", slog.Any("error", cmdErr))
	}

	scrapperClient, closeScrapperClient, clientErr := client.NewScrapperClient(cfg)
	if clientErr != nil {
		return nil, fmt.Errorf("initialize scrapper client: %w", clientErr)
	}

	dispatcher := newBotDispatcher(userRepo, bot, scrapperClient, botMetrics)

	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", botMetrics.Handler())
	metricsSrv := &http.Server{Addr: cfg.BotMetricsAddr, Handler: metricsMux}
	httpSrv := httpserver.NewServer(
		bot,
		cfg.BotHTTPAddr,
		httpserver.WithBotMetrics(botMetrics),
	)
	grpcServer, grpcListener, grpcErr := startBotGRPCServer(cfg.BotGRPCAddr, bot)
	if grpcErr != nil {
		_ = closeScrapperClient()
		return nil, fmt.Errorf("start bot grpc server: %w", grpcErr)
	}

	var kafkaConsumer *kafkainfra.Consumer
	if cfg.BotTransport == "kafka" {
		consumer, consumerErr := kafkainfra.NewConsumer(cfg, bot)
		if consumerErr != nil {
			_ = closeScrapperClient()
			return nil, fmt.Errorf("initialize kafka consumer: %w", consumerErr)
		}
		kafkaConsumer = consumer
	}

	return &App{
		db:                  db,
		closeScrapperClient: closeScrapperClient,
		rawBot:              tgBot,
		messageSender:       bot,
		dispatcher:          dispatcher,
		metrics:             botMetrics,
		metricsPushInterval: cfg.MetricsPushInterval,
		metricsSrv:          metricsSrv,
		metricsAddr:         cfg.BotMetricsAddr,
		httpSrv:             httpSrv,
		httpAddr:            cfg.BotHTTPAddr,
		grpcServer:          grpcServer,
		grpcListener:        grpcListener,
		grpcAddr:            cfg.BotGRPCAddr,
		updates:             newBotUpdates(tgBot),
		kafkaConsumer:       kafkaConsumer,
	}, nil
}

func (a *App) Run() error {
	errCh := make(chan error, 1)

	go serveBotHTTP(a.httpSrv, a.httpAddr)
	go serveBotMetrics(a.metricsSrv, a.metricsAddr)
	go serveBotGRPC(a.grpcServer, a.grpcListener, a.grpcAddr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if a.kafkaConsumer != nil {
		go func() {
			if err := a.kafkaConsumer.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				errCh <- err
			}
		}()
	}
	if a.metrics != nil && a.metrics.HasPushGateway() {
		go a.runMetricsPush(ctx)
	}

	slog.Info("Bot started, listening for updates")

	for {
		select {
		case runErr := <-errCh:
			slog.Error("Kafka consumer failed", slog.Any("error", runErr))
			a.rawBot.StopReceivingUpdates()
			a.shutdown()
			return fmt.Errorf("run kafka consumer: %w", runErr)
		case <-ctx.Done():
			slog.Info("Shutdown signal received, stopping bot")
			a.rawBot.StopReceivingUpdates()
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
			a.dispatcher.Handle(ctx, a.messageSender, toHandlerMessage(update.Message))
		}
	}
}

func (a *App) Close() {
	if a.kafkaConsumer != nil {
		if closeErr := a.kafkaConsumer.Close(); closeErr != nil {
			slog.Warn("Failed to close kafka consumer", slog.Any("error", closeErr))
		}
	}
	if a.closeScrapperClient != nil {
		if closeErr := a.closeScrapperClient(); closeErr != nil {
			slog.Warn("Failed to close scrapper client", slog.Any("error", closeErr))
		}
	}
	if a.db != nil {
		if closeErr := a.db.Close(); closeErr != nil {
			slog.Warn("Failed to close postgres connection", slog.Any("error", closeErr))
		}
	}
}

func (a *App) runMetricsPush(ctx context.Context) {
	if a.metrics == nil || a.metricsPushInterval <= 0 {
		return
	}

	ticker := time.NewTicker(a.metricsPushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			if pushErr := a.metrics.Push(context.Background()); pushErr != nil {
				slog.Warn("Failed to push bot metrics on shutdown", slog.Any("error", pushErr))
			}
			return
		case <-ticker.C:
			if pushErr := a.metrics.Push(ctx); pushErr != nil {
				slog.Warn("Failed to push bot metrics", slog.Any("error", pushErr))
			}
		}
	}
}

func (a *App) shutdown() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := a.httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown HTTP server", slog.Any("error", shutdownErr))
	}
	if a.metricsSrv != nil {
		metricsShutdownCtx, metricsCancel := context.WithTimeout(context.Background(), shutdownTimeout)
		if shutdownErr := a.metricsSrv.Shutdown(metricsShutdownCtx); shutdownErr != nil {
			slog.Warn("Failed to shutdown metrics HTTP server", slog.Any("error", shutdownErr))
		}
		metricsCancel()
	}
	cancel()

	if closeErr := a.grpcListener.Close(); closeErr != nil {
		slog.Warn("Failed to close bot gRPC listener", slog.Any("error", closeErr))
	}
	stopGRPCServer(a.grpcServer)
}

func serveBotHTTP(httpSrv *httpserver.Server, addr string) {
	slog.Info("Bot HTTP server starting", slog.String("addr", addr))
	if startErr := httpSrv.Start(addr); startErr != nil && !errors.Is(startErr, http.ErrServerClosed) {
		slog.Error("Bot HTTP server failed", slog.Any("error", startErr))
	}
}

func serveBotMetrics(metricsSrv *http.Server, addr string) {
	if metricsSrv == nil {
		return
	}
	slog.Info("Bot metrics server starting", slog.String("addr", addr))
	if startErr := metricsSrv.ListenAndServe(); startErr != nil && !errors.Is(startErr, http.ErrServerClosed) {
		slog.Error("Bot metrics server failed", slog.Any("error", startErr))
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

func newBotDispatcher(userRepo domain.UserRepository, bot telegram.BotAPI, scrapperClient handler.ScrapperClient, botMetrics *metrics.BotMetrics) *handler.Dispatcher {
	state := handler.NewInMemoryState()
	commandHandler := handler.NewHandler(bot, state, scrapperClient, handler.WithMetrics(botMetrics))
	return handler.NewDispatcher(userRepo, commandHandler)
}

func newBotUpdates(tgBot *tgbotapi.BotAPI) <-chan tgbotapi.Update {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	return tgBot.GetUpdatesChan(u)
}

func toHandlerMessage(msg *tgbotapi.Message) handler.Message {
	handlerMsg := handler.Message{
		ChatID:    msg.Chat.ID,
		Text:      msg.Text,
		MessageID: msg.MessageID,
	}
	if msg.From != nil {
		handlerMsg.UserID = msg.From.ID
		handlerMsg.Username = msg.From.UserName
	}
	return handlerMsg
}
