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
	"link-tracker/internal/application"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	"link-tracker/internal/infrastructure/config"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/logger"
	"link-tracker/internal/infrastructure/repository"

	"github.com/go-chi/chi/v5"
	"github.com/go-co-op/gocron/v2"
	"google.golang.org/grpc"
)

const (
	shutdownTimeout = 5 * time.Second
	contextTimeout  = 30 * time.Second
	updateTimeout   = 3 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("Scrapper application failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadScrapper()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	slog.SetDefault(logger.New(cfg.LogLevel))

	linkRepo, chatRepo := newScrapperRepos()
	ghClient, soClient := newScrapperClients(cfg)

	botNotifier, closeBotNotifier, err := client.NewBotNotifier(cfg)
	if err != nil {
		return fmt.Errorf("initialize bot notifier: %w", err)
	}
	defer func() {
		if closeErr := closeBotNotifier(); closeErr != nil {
			slog.Warn("Failed to close bot notifier", slog.Any("error", closeErr))
		}
	}()

	uc := application.NewLinkUseCase(linkRepo, chatRepo, ghClient, soClient, botNotifier)
	router := buildScrapperRouter(uc)

	scheduler, err := startScrapperScheduler(uc)
	if err != nil {
		return err
	}

	httpSrv := &http.Server{Addr: cfg.ScrapperHTTPAddr, Handler: router}
	go serveScrapperHTTP(httpSrv, cfg.ScrapperHTTPAddr)

	scrapperGRPCServer, scrapperGRPCListener, err := startScrapperGRPCServer(cfg.ScrapperGRPCAddr, linkRepo, chatRepo)
	if err != nil {
		return fmt.Errorf("start scrapper grpc server: %w", err)
	}
	go serveScrapperGRPC(scrapperGRPCServer, scrapperGRPCListener, cfg.ScrapperGRPCAddr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	slog.Info("Shutdown signal received, stopping scrapper")
	if schedErr := scheduler.Shutdown(); schedErr != nil {
		slog.Warn("Failed to shutdown scheduler", slog.Any("error", schedErr))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	if shutdownErr := httpSrv.Shutdown(shutdownCtx); shutdownErr != nil {
		slog.Warn("Failed to shutdown scrapper HTTP server", slog.Any("error", shutdownErr))
	}
	cancel()

	if closeErr := scrapperGRPCListener.Close(); closeErr != nil {
		slog.Warn("Failed to close scrapper gRPC listener", slog.Any("error", closeErr))
	}
	stopGRPCServer(scrapperGRPCServer)
	return nil
}

func serveScrapperHTTP(httpSrv *http.Server, addr string) {
	slog.Info("Scrapper HTTP server starting", slog.String("addr", addr))
	if listenErr := httpSrv.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		slog.Error("Scrapper HTTP server failed", slog.Any("error", listenErr))
	}
}

func serveScrapperGRPC(scrapperGRPCServer *grpc.Server, scrapperGRPCListener net.Listener, addr string) {
	slog.Info("Scrapper gRPC server starting", slog.String("addr", addr))
	if serveErr := scrapperGRPCServer.Serve(scrapperGRPCListener); serveErr != nil {
		slog.Error("Scrapper gRPC server failed", slog.Any("error", serveErr))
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

func newScrapperRepos() (domain.LinkRepository, domain.ChatRepository) {
	return repository.NewInMemoryLinkRepo(), repository.NewInMemoryChatRepo()
}

func newScrapperClients(cfg *config.Config) (domain.GitHubClient, domain.StackOverflowClient) {
	ghClient := client.NewGitHubClient(nil)
	ghClient.SetBaseURL(cfg.GitHubBaseURL)
	ghClient.SetToken(cfg.GitHubToken)

	soClient := client.NewStackOverflowClient(nil)
	soClient.SetBaseURL(cfg.StackOverflowBaseURL)

	return ghClient, soClient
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
