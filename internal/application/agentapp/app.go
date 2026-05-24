package agentapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"link-tracker/internal/application/agent"
	"link-tracker/internal/infrastructure/config"
	kafkainfra "link-tracker/internal/infrastructure/kafka"
)

type App struct {
	pipeline *kafkainfra.AgentPipeline
}

func New(cfg *config.Config) (*App, error) {
	summarizer, err := newSummarizer(cfg)
	if err != nil {
		return nil, err
	}

	processor := agent.NewProcessor(
		agent.FilterConfig{
			StopWords:       cfg.AIStopWords,
			ExcludedAuthors: cfg.AIExcludedAuthors,
			MinLength:       cfg.AIMinLength,
		},
		agent.SummarizationConfig{
			Threshold: cfg.AISummaryThreshold,
		},
		agent.PrioritizationConfig{
			HighKeywords: cfg.AIPriorityHighWords,
			LowKeywords:  cfg.AIPriorityLowWords,
		},
		summarizer,
	)

	pipeline, err := kafkainfra.NewAgentPipeline(cfg, processor)
	if err != nil {
		return nil, fmt.Errorf("initialize agent pipeline: %w", err)
	}
	return &App{pipeline: pipeline}, nil
}

func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if runErr := a.pipeline.Run(ctx); runErr != nil && !errors.Is(runErr, context.Canceled) {
		return fmt.Errorf("run agent pipeline: %w", runErr)
	}
	return nil
}

func (a *App) Close() {
	if a.pipeline == nil {
		return
	}
	if closeErr := a.pipeline.Close(); closeErr != nil {
		slog.Warn("Failed to close agent pipeline", slog.Any("error", closeErr))
	}
}

func newSummarizer(cfg *config.Config) (agent.Summarizer, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.AISummarizerMode)) {
	case "api":
		if strings.TrimSpace(cfg.AISummarizerURL) == "" {
			return nil, errors.New("AI_SUMMARIZER_URL is required for api summarizer mode")
		}
		return agent.NewAISummarizer(cfg.AISummarizerURL, cfg.AISummarizerToken, cfg.AISummarizerTimeout), nil
	default:
		return &agent.StubSummarizer{}, nil
	}
}
