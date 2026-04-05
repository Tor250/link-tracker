package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"link-tracker/internal/domain"
)

type TelegramSender interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

type Server struct {
	sender TelegramSender
	srv    *http.Server
	mux    *http.ServeMux
}

func NewServer(sender TelegramSender) *Server {
	mux := http.NewServeMux()
	s := &Server{
		sender: sender,
		srv:    &http.Server{Addr: ":8081", Handler: mux},
		mux:    mux,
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
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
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
