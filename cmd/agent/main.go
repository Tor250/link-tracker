package main

import (
	"fmt"
	"log/slog"
	"os"

	"link-tracker/internal/application/agentapp"
	"link-tracker/internal/infrastructure/config"
	"link-tracker/internal/infrastructure/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Agent application failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadAgent()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	slog.SetDefault(logger.New(cfg.LogLevel))

	app, err := agentapp.New(cfg)
	if err != nil {
		return fmt.Errorf("initialize agent app: %w", err)
	}
	defer app.Close()

	if runErr := app.Run(); runErr != nil {
		return fmt.Errorf("run agent app: %w", runErr)
	}
	return nil
}
