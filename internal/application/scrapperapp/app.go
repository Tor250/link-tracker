package scrapperapp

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

	"github.com/go-co-op/gocron/v2"
	"google.golang.org/grpc"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/application"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"link-tracker/internal/infrastructure/config"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/httpserver"
	kafkainfra "link-tracker/internal/infrastructure/kafka"
	metrics "link-tracker/internal/infrastructure/metrics"
	"link-tracker/internal/infrastructure/postgres"
	"link-tracker/internal/infrastructure/repository"
)

const (
	shutdownTimeout = 5 * time.Second
	contextTimeout  = 30 * time.Second
	updateTimeout   = 3 * time.Second
	serverRoutines  = 3
)

type App struct {
	db                  *sql.DB
	closeBotNotifier    func() error
	linkRepo            domain.LinkRepository
	chatRepo            domain.ChatRepository
	botNotifier         domain.BotNotifier
	uc                  *application.LinkUseCase
	metrics             *metrics.ScrapperMetrics
	metricsPushInterval time.Duration
	httpSrv             *httpserver.ScrapperServer
	httpAddr            string
	grpcServer          *grpc.Server
	grpcListener        net.Listener
	scheduler           gocron.Scheduler
	outboxDispatcher    *kafkainfra.OutboxDispatcher
	valkeyClient        *client.ValkeyClient
	closeValkey         func() error
}

func New(cfg *config.Config) (_ *App, err error) {
	db, dbErr := postgres.Open(cfg.DatabaseURL)
	if dbErr != nil {
		return nil, fmt.Errorf("open postgres: %w", dbErr)
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()

	if migrateErr := postgres.Migrate(cfg.DatabaseURL); migrateErr != nil {
		return nil, fmt.Errorf("run migrations: %w", migrateErr)
	}

	scrapperMetrics := metrics.NewScrapperMetrics(cfg.MetricsPushGatewayURL)

	linkRepo, linkErr := repository.NewPostgresLinkRepo(db, cfg.AccessType)
	if linkErr != nil {
		return nil, fmt.Errorf("create link repository: %w", linkErr)
	}

	chatRepo, chatErr := repository.NewPostgresChatRepo(db, cfg.AccessType)
	if chatErr != nil {
		return nil, fmt.Errorf("create chat repository: %w", chatErr)
	}

	ghClient, soClient := client.NewScrapperDataClients(cfg)
	botNotifier, closeBotNotifier, outboxDispatcher, notifierErr := initializeBotNotifier(cfg, db)
	if notifierErr != nil {
		return nil, notifierErr
	}

	valkeyClient, closeValkey, valkeyErr := client.NewValkeyClientFactory(cfg)
	if valkeyErr != nil {
		_ = closeBotNotifier()
		return nil, fmt.Errorf("initialize valkey client: %w", valkeyErr)
	}

	uc := application.NewLinkUseCase(
		linkRepo,
		chatRepo,
		ghClient,
		soClient,
		botNotifier,
		buildLinkUseCaseOptions(cfg, scrapperMetrics, valkeyClient)...,
	)
	httpSrv := httpserver.NewScrapperServer(uc, cfg.ScrapperHTTPAddr, httpserver.RateLimiterConfig{
		Enabled: cfg.RateLimitEnabled,
		Rate:    cfg.RateLimitRate,
		Burst:   cfg.RateLimitBurst,
	}, httpserver.WithScrapperMetrics(scrapperMetrics))

	grpcServer, grpcListener, grpcErr := startScrapperGRPCServer(cfg.ScrapperGRPCAddr, linkRepo, chatRepo)
	if grpcErr != nil {
		_ = closeBotNotifier()
		_ = closeValkey()
		return nil, fmt.Errorf("start scrapper grpc server: %w", grpcErr)
	}

	scheduler, schedulerErr := startScrapperScheduler(uc, cfg.CheckInterval)
	if schedulerErr != nil {
		_ = closeBotNotifier()
		_ = closeValkey()
		return nil, schedulerErr
	}

	return &App{
		db:                  db,
		closeBotNotifier:    closeBotNotifier,
		linkRepo:            linkRepo,
		chatRepo:            chatRepo,
		botNotifier:         botNotifier,
		uc:                  uc,
		metrics:             scrapperMetrics,
		metricsPushInterval: cfg.MetricsPushInterval,
		httpSrv:             httpSrv,
		httpAddr:            cfg.ScrapperHTTPAddr,
		grpcServer:          grpcServer,
		grpcListener:        grpcListener,
		scheduler:           scheduler,
		outboxDispatcher:    outboxDispatcher,
		valkeyClient:        valkeyClient,
		closeValkey:         closeValkey,
	}, nil
}

func buildLinkUseCaseOptions(
	cfg *config.Config,
	scrapperMetrics *metrics.ScrapperMetrics,
	valkeyClient *client.ValkeyClient,
) []application.LinkUseCaseOption {
	options := []application.LinkUseCaseOption{
		application.WithCheckBatchSize(cfg.CheckBatchSize),
		application.WithCheckWorkers(cfg.CheckWorkers),
		application.WithMetrics(scrapperMetrics),
	}
	if valkeyClient != nil {
		options = append(options, application.WithCache(valkeyClient))
	}
	return options
}

func (a *App) Run() error {
	errCh := make(chan error, serverRoutines)

	go func() {
		if serveErr := serveScrapperHTTP(a.httpSrv, a.httpAddr); serveErr != nil {
			errCh <- serveErr
		}
	}()
	go func() {
		if serveErr := serveScrapperGRPC(a.grpcServer, a.grpcListener, a.grpcListener.Addr().String()); serveErr != nil {
			errCh <- serveErr
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if a.outboxDispatcher != nil {
		go func() {
			if dispatchErr := a.outboxDispatcher.Run(ctx); dispatchErr != nil && !errors.Is(dispatchErr, context.Canceled) {
				errCh <- fmt.Errorf("outbox dispatcher failed: %w", dispatchErr)
			}
		}()
	}
	if a.metrics != nil && a.metrics.HasPushGateway() {
		go a.runMetricsPush(ctx)
	}

	select {
	case <-ctx.Done():
		slog.Info("Shutdown signal received, stopping scrapper")
		a.shutdown()
		return nil
	case runErr := <-errCh:
		a.shutdown()
		return runErr
	}
}

func initializeBotNotifier(
	cfg *config.Config,
	db *sql.DB,
) (domain.BotNotifier, func() error, *kafkainfra.OutboxDispatcher, error) {
	if strings.EqualFold(cfg.BotTransport, "kafka") && cfg.OutboxEnabled {
		producer, producerErr := kafkainfra.NewProducer(cfg)
		if producerErr != nil {
			return nil, nil, nil, fmt.Errorf("initialize outbox producer: %w", producerErr)
		}
		store := kafkainfra.NewOutboxStore(db)
		dispatcher := kafkainfra.NewOutboxDispatcher(
			store,
			producer,
			cfg.OutboxPollInterval,
			cfg.OutboxBatchSize,
			cfg.KafkaMaxRetries,
		)
		return kafkainfra.NewOutboxNotifier(store), producer.Close, dispatcher, nil
	}

	notifier, closeNotifier, notifierErr := client.NewBotNotifier(cfg)
	if notifierErr != nil {
		return nil, nil, nil, fmt.Errorf("initialize bot notifier: %w", notifierErr)
	}
	return notifier, closeNotifier, nil, nil
}

func (a *App) Close() {
	if a.closeBotNotifier != nil {
		if closeErr := a.closeBotNotifier(); closeErr != nil {
			slog.Warn("Failed to close bot notifier", slog.Any("error", closeErr))
		}
	}
	if a.closeValkey != nil {
		if closeErr := a.closeValkey(); closeErr != nil {
			slog.Warn("Failed to close valkey client", slog.Any("error", closeErr))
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
				slog.Warn("Failed to push scrapper metrics on shutdown", slog.Any("error", pushErr))
			}
			return
		case <-ticker.C:
			if pushErr := a.metrics.Push(ctx); pushErr != nil {
				slog.Warn("Failed to push scrapper metrics", slog.Any("error", pushErr))
			}
		}
	}
}

func (a *App) shutdown() {
	if schedErr := a.scheduler.Shutdown(); schedErr != nil {
		slog.Warn("Failed to shutdown scheduler", slog.Any("error", schedErr))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := a.httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown scrapper HTTP server", slog.Any("error", shutdownErr))
	}
	cancel()

	if closeErr := a.grpcListener.Close(); closeErr != nil {
		slog.Warn("Failed to close scrapper gRPC listener", slog.Any("error", closeErr))
	}
	stopGRPCServer(a.grpcServer)
}

func serveScrapperHTTP(httpSrv *httpserver.ScrapperServer, addr string) error {
	slog.Info("Scrapper HTTP server starting", slog.String("addr", addr))
	if listenErr := httpSrv.Start(addr); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		return fmt.Errorf("scrapper http server failed: %w", listenErr)
	}
	return nil
}

func serveScrapperGRPC(scrapperGRPCServer *grpc.Server, scrapperGRPCListener net.Listener, addr string) error {
	slog.Info("Scrapper gRPC server starting", slog.String("addr", addr))
	if serveErr := scrapperGRPCServer.Serve(scrapperGRPCListener); serveErr != nil {
		if errors.Is(serveErr, net.ErrClosed) {
			return nil
		}
		return fmt.Errorf("scrapper grpc server failed: %w", serveErr)
	}
	return nil
}

func startScrapperGRPCServer(
	addr string,
	links domain.LinkRepository,
	chats domain.ChatRepository,
) (*grpc.Server, net.Listener, error) {
	lc := net.ListenConfig{}
	lis, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen grpc: %w", err)
	}

	server := grpc.NewServer()
	pb.RegisterScrapperServiceServer(server, grpcinfra.NewScrapperService(links, chats))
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

func startScrapperScheduler(uc *application.LinkUseCase, interval time.Duration) (gocron.Scheduler, error) {
	scheduler, err := gocron.NewScheduler(gocron.WithLocation(time.UTC))
	if err != nil {
		return nil, fmt.Errorf("create scheduler: %w", err)
	}

	if _, jobErr := scheduler.NewJob(
		gocron.DurationJob(interval),
		gocron.NewTask(func() {
			ctx, cancel := context.WithTimeout(context.Background(), contextTimeout)
			defer cancel()
			uc.CheckAllLinks(ctx)
		}),
	); jobErr != nil {
		return nil, fmt.Errorf("register scheduler job: %w", jobErr)
	}
	scheduler.Start()
	return scheduler, nil
}
