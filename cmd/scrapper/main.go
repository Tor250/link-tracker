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
	"link-tracker/internal/application"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/logger"
	"link-tracker/internal/infrastructure/repository"

	"github.com/go-chi/chi/v5"
	"github.com/go-co-op/gocron/v2"
	"google.golang.org/grpc"
)

func main() {
	logLevel := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = "info"
	}
	slog.SetDefault(logger.New(logLevel))

	linkRepo := repository.NewInMemoryLinkRepo()
	chatRepo := repository.NewInMemoryChatRepo()

	ghClient := client.NewGitHubClient(http.DefaultClient)
	soClient := client.NewStackOverflowClient(http.DefaultClient)

	botNotifier, closeBotNotifier, err := buildBotNotifier()
	if err != nil {
		slog.Error("Failed to initialize bot notifier", slog.String("error", err.Error()))
		os.Exit(1)
	}

	uc := application.NewLinkUseCase(linkRepo, chatRepo, ghClient, soClient, botNotifier)

	r := chi.NewRouter()
	r.Post("/tg-chat/{id}", uc.RegisterChat)
	r.Delete("/tg-chat/{id}", uc.UnregisterChat)
	r.Post("/links", uc.AddLink)
	r.Delete("/links", uc.RemoveLink)
	r.Get("/links", uc.ListLinks)

	scheduler, err := gocron.NewScheduler(gocron.WithLocation(time.UTC))
	if err != nil {
		slog.Error("Failed to create scheduler", slog.String("error", err.Error()))
		os.Exit(1)
	}

	_, err = scheduler.NewJob(
		gocron.DurationJob(1*time.Minute),
		gocron.NewTask(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			uc.CheckAllLinks(ctx)
		}),
	)
	if err != nil {
		slog.Error("Failed to register scheduler job", slog.String("error", err.Error()))
		os.Exit(1)
	}
	scheduler.Start()

	httpAddr := strings.TrimSpace(os.Getenv("SCRAPPER_HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	httpSrv := &http.Server{
		Addr:    httpAddr,
		Handler: r,
	}

	go func() {
		slog.Info("Scrapper HTTP server starting", slog.String("addr", httpAddr))
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Scrapper HTTP server failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	grpcAddr := strings.TrimSpace(os.Getenv("SCRAPPER_GRPC_ADDR"))
	if grpcAddr == "" {
		grpcAddr = ":8090"
	}
	scrapperGRPCServer, scrapperGRPCListener, err := startScrapperGRPCServer(grpcAddr, linkRepo, chatRepo)
	if err != nil {
		slog.Error("Failed to start Scrapper gRPC server", slog.String("error", err.Error()))
		os.Exit(1)
	}
	go func() {
		slog.Info("Scrapper gRPC server starting", slog.String("addr", grpcAddr))
		if err := scrapperGRPCServer.Serve(scrapperGRPCListener); err != nil {
			slog.Error("Scrapper gRPC server failed", slog.String("error", err.Error()))
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	slog.Info("Shutdown signal received, stopping scrapper")
	scheduler.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := httpSrv.Shutdown(ctx); err != nil {
		slog.Warn("Failed to shutdown scrapper HTTP server", slog.String("error", err.Error()))
	}
	cancel()

	_ = scrapperGRPCListener.Close()
	stopGRPCServer(scrapperGRPCServer)

	if err := closeBotNotifier(); err != nil {
		slog.Warn("Failed to close bot notifier", slog.String("error", err.Error()))
	}
}

func buildBotNotifier() (domain.BotNotifier, func() error, error) {
	transport := strings.ToLower(strings.TrimSpace(os.Getenv("BOT_TRANSPORT")))
	if transport == "grpc" {
		grpcAddr := strings.TrimSpace(os.Getenv("BOT_GRPC_ADDR"))
		if grpcAddr == "" {
			grpcAddr = "localhost:8091"
		}

		grpcClient, err := client.NewBotGRPCClient(grpcAddr)
		if err != nil {
			return nil, nil, err
		}
		return grpcClient, grpcClient.Close, nil
	}

	botBaseURL := strings.TrimSpace(os.Getenv("BOT_URL"))
	if botBaseURL == "" {
		botBaseURL = "http://localhost:8081"
	}

	httpClient := client.NewBotClient(botBaseURL, http.DefaultClient)
	return httpClient, func() error { return nil }, nil
}

func startScrapperGRPCServer(
	addr string,
	links domain.LinkRepository,
	chats domain.ChatRepository,
) (*grpc.Server, net.Listener, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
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
	case <-time.After(3 * time.Second):
		server.Stop()
	}
}
