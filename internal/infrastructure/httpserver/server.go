package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/metrics"
)

const (
	statusField = "status"
	statusOK    = "ok"
)

type TelegramSender interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

type Server struct {
	sender         TelegramSender
	srv            *http.Server
	mux            *http.ServeMux
	metrics        *metrics.BotMetrics
}

type ServerOption func(*Server)

// WithBotMetrics подключает бизнес-метрики Bot-сервиса.
func WithBotMetrics(m *metrics.BotMetrics) ServerOption {
	return func(s *Server) {
		s.metrics = m
	}
}

func NewServer(sender TelegramSender, addr string, opts ...ServerOption) *Server {
	mux := http.NewServeMux()
	s := &Server{
		sender: sender,
		srv:    &http.Server{Addr: addr, Handler: mux},
		mux:    mux,
	}
	for _, opt := range opts {
		opt(s)
	}
	mux.HandleFunc("/updates", s.HandleUpdates)
	return s
}

func (s *Server) HandleUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var update domain.LinkUpdate
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		slog.Warn("Invalid JSON in /updates", slog.Any("error", err))
		writeJSONError(w, http.StatusBadRequest, "bad request: invalid json")
		return
	}

	if strings.TrimSpace(update.URL) == "" || len(update.TgChatIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "bad request: url and tgChatIds are required")
		return
	}

	for _, chatID := range update.TgChatIDs {
		if err := s.sender.SendMessage(chatID, fmt.Sprintf("Обновление: %s", update.URL), 0); err != nil {
			slog.Error("Failed to send notification",
				slog.Int64("chat_id", chatID),
				slog.Any("error", err))
			continue
		}
		if s.metrics != nil {
			s.metrics.IncSentNotification()
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{statusField: statusOK})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Start(addr string) error {
	s.srv.Addr = addr
	if err := s.srv.ListenAndServe(); err != nil {
		return fmt.Errorf("listen and serve: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	if err := s.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
