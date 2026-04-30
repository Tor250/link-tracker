package main

import (
	"fmt"
	"log/slog"
	"os"

	"link-tracker/internal/application/scrapperapp"
	"link-tracker/internal/infrastructure/config"
	"link-tracker/internal/infrastructure/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Scrapper application failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, loadErr := config.LoadScrapper()
	if loadErr != nil {
		return fmt.Errorf("load config: %w", loadErr)
	}

	slog.SetDefault(logger.New(cfg.LogLevel))

	app, appErr := scrapperapp.New(cfg)
	if appErr != nil {
		return fmt.Errorf("initialize scrapper app: %w", appErr)
	}
	defer app.Close()

	if runErr := app.Run(); runErr != nil {
		return fmt.Errorf("run scrapper app: %w", runErr)
	}
	return nil
}
