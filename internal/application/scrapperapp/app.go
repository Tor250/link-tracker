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

	"github.com/go-chi/chi/v5"
	"github.com/go-co-op/gocron/v2"
	"google.golang.org/grpc"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/application"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"link-tracker/internal/infrastructure/config"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/postgres"
	"link-tracker/internal/infrastructure/repository"
)

const (
	shutdownTimeout = 5 * time.Second
	contextTimeout  = 30 * time.Second
	updateTimeout   = 3 * time.Second
)

type App struct {
	db               *sql.DB
	closeBotNotifier func() error
	linkRepo         domain.LinkRepository
	chatRepo         domain.ChatRepository
	botNotifier      domain.BotNotifier
	uc               *application.LinkUseCase
	httpSrv          *http.Server
	grpcServer       *grpc.Server
	grpcListener     net.Listener
	scheduler        gocron.Scheduler
}

func New(cfg *config.Config) (*App, error) {
	db, dbErr := postgres.Open(cfg.DatabaseURL)
	if dbErr != nil {
		return nil, fmt.Errorf("open postgres: %w", dbErr)
	}

	if migrateErr := postgres.Migrate(cfg.DatabaseURL); migrateErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("run migrations: %w", migrateErr)
	}

	linkRepo, linkErr := repository.NewPostgresLinkRepo(db, cfg.AccessType)
	if linkErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create link repository: %w", linkErr)
	}

	chatRepo, chatErr := repository.NewPostgresChatRepo(db, cfg.AccessType)
	if chatErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create chat repository: %w", chatErr)
	}

	ghClient, soClient := newScrapperClients()
	botNotifier, closeBotNotifier, notifierErr := buildBotNotifier()
	if notifierErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize bot notifier: %w", notifierErr)
	}

	uc := application.NewLinkUseCase(linkRepo, chatRepo, ghClient, soClient, botNotifier)
	httpSrv := &http.Server{Addr: getEnvOrDefault("SCRAPPER_HTTP_ADDR", ":8080"), Handler: buildScrapperRouter(uc)}

	grpcAddr := getEnvOrDefault("SCRAPPER_GRPC_ADDR", ":8090")
	grpcServer, grpcListener, grpcErr := startScrapperGRPCServer(grpcAddr, linkRepo, chatRepo)
	if grpcErr != nil {
		_ = closeBotNotifier()
		_ = db.Close()
		return nil, fmt.Errorf("start scrapper grpc server: %w", grpcErr)
	}

	scheduler, schedulerErr := startScrapperScheduler(uc)
	if schedulerErr != nil {
		_ = closeBotNotifier()
		_ = db.Close()
		return nil, schedulerErr
	}

	return &App{
		db:               db,
		closeBotNotifier: closeBotNotifier,
		linkRepo:         linkRepo,
		chatRepo:         chatRepo,
		botNotifier:      botNotifier,
		uc:               uc,
		httpSrv:          httpSrv,
		grpcServer:       grpcServer,
		grpcListener:     grpcListener,
		scheduler:        scheduler,
	}, nil
}

func (a *App) Run() {
	go serveScrapperHTTP(a.httpSrv, a.httpSrv.Addr)
	go serveScrapperGRPC(a.grpcServer, a.grpcListener, a.grpcListener.Addr().String())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	slog.Info("Shutdown signal received, stopping scrapper")
	a.shutdown()
}

func (a *App) Close() {
	if a.closeBotNotifier != nil {
		if closeErr := a.closeBotNotifier(); closeErr != nil {
			slog.Warn("Failed to close bot notifier", slog.String("error", closeErr.Error()))
		}
	}
	if a.db != nil {
		if closeErr := a.db.Close(); closeErr != nil {
			slog.Warn("Failed to close postgres connection", slog.String("error", closeErr.Error()))
		}
	}
}

func (a *App) shutdown() {
	if schedErr := a.scheduler.Shutdown(); schedErr != nil {
		slog.Warn("Failed to shutdown scheduler", slog.String("error", schedErr.Error()))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := a.httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown scrapper HTTP server", slog.String("error", shutdownErr.Error()))
	}
	cancel()

	if closeErr := a.grpcListener.Close(); closeErr != nil {
		slog.Warn("Failed to close scrapper gRPC listener", slog.String("error", closeErr.Error()))
	}
	stopGRPCServer(a.grpcServer)
}

func buildBotNotifier() (domain.BotNotifier, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(os.Getenv("BOT_TRANSPORT")))
	if transport == "grpc" {
		grpcAddr := getEnvOrDefault("BOT_GRPC_ADDR", "localhost:8091")
		grpcClient, err := client.NewBotGRPCClient(grpcAddr)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize bot grpc client: %w", err)
		}
		return grpcClient, grpcClient.Close, nil
	}

	botBaseURL := getEnvOrDefault("BOT_URL", "http://localhost:8081")
	httpClient := client.NewBotClient(botBaseURL, http.DefaultClient)
	return httpClient, func() error { return nil }, nil
}

func serveScrapperHTTP(httpSrv *http.Server, addr string) {
	slog.Info("Scrapper HTTP server starting", slog.String("addr", addr))
	if listenErr := httpSrv.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		slog.Error("Scrapper HTTP server failed", slog.String("error", listenErr.Error()))
	}
}

func serveScrapperGRPC(scrapperGRPCServer *grpc.Server, scrapperGRPCListener net.Listener, addr string) {
	slog.Info("Scrapper gRPC server starting", slog.String("addr", addr))
	if serveErr := scrapperGRPCServer.Serve(scrapperGRPCListener); serveErr != nil {
		slog.Error("Scrapper gRPC server failed", slog.String("error", serveErr.Error()))
	}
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

func newScrapperClients() (domain.GitHubClient, domain.StackOverflowClient) {
	return client.NewGitHubClient(http.DefaultClient), client.NewStackOverflowClient(http.DefaultClient)
}

func buildScrapperRouter(uc *application.LinkUseCase) *chi.Mux {
	router := chi.NewRouter()
	router.Post("/tg-chat/{id}", uc.RegisterChat)
	router.Delete("/tg-chat/{id}", uc.UnregisterChat)
	router.Post("/links", uc.AddLink)
	router.Delete("/links", uc.RemoveLink)
	router.Get("/links", uc.ListLinks)
	return router
}

func startScrapperScheduler(uc *application.LinkUseCase) (gocron.Scheduler, error) {
	scheduler, err := gocron.NewScheduler(gocron.WithLocation(time.UTC))
	if err != nil {
		return nil, fmt.Errorf("create scheduler: %w", err)
	}

	if _, jobErr := scheduler.NewJob(
		gocron.DurationJob(time.Minute),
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

func getEnvOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
