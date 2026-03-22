package main

import (
	"fmt"
	"log/slog"
	"os"

	"link-tracker/internal/application/botapp"
	"link-tracker/internal/infrastructure/config"
	"link-tracker/internal/infrastructure/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Bot application failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, loadErr := config.Load()
	if loadErr != nil {
		return fmt.Errorf("load config: %w", loadErr)
	}

	slog.SetDefault(logger.New(cfg.LogLevel))
	slog.Info("Application starting", slog.String("log_level", cfg.LogLevel))

	app, appErr := botapp.New(cfg)
	if appErr != nil {
		return fmt.Errorf("initialize bot app: %w", appErr)
	}
	defer app.Close()

	if runErr := app.Run(); runErr != nil {
		return fmt.Errorf("run bot app: %w", runErr)
	}
	return nil
}
