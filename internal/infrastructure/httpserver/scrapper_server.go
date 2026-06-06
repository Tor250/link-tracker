package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"

	"link-tracker/internal/domain"
	metrics "link-tracker/internal/infrastructure/metrics"
)

const requestSourceHeader = "X-Request-Source"

type ScrapperAPI interface {
	RegisterChat(ctx context.Context, chatID int64) error
	UnregisterChat(ctx context.Context, chatID int64) error
	AddLink(ctx context.Context, chatID int64, linkURL string, tags []string) (domain.Link, error)
	RemoveLink(ctx context.Context, chatID int64, linkURL string) error
	ListLinks(ctx context.Context, chatID int64, tag *string) ([]domain.Link, error)
	ListAllLinks(ctx context.Context, chatID int64) ([]domain.Link, error)
	GetWithCache(ctx context.Context, cacheKey string, result interface{}) error
	Set(ctx context.Context, cacheKey string, result interface{}) error
}

type ScrapperServer struct {
	api            ScrapperAPI
	srv            *http.Server
	router         chi.Router
	limiter        *ipRateLimiter
	metrics        *metrics.ScrapperMetrics
	metricsHandler http.Handler
}

type RateLimiterConfig struct {
	Enabled bool
	Rate    float64
	Burst   int
}

type ScrapperServerOption func(*ScrapperServer)

// WithScrapperMetrics подключает endpoint /metrics и middleware для бизнес-метрик.
func WithScrapperMetrics(m *metrics.ScrapperMetrics) ScrapperServerOption {
	return func(s *ScrapperServer) {
		s.metrics = m
		if m != nil {
			s.metricsHandler = m.Handler()
		}
	}
}

type ipRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	rate     rate.Limit
	burst    int
}

func NewScrapperServer(api ScrapperAPI, addr string, cfg RateLimiterConfig, opts ...ScrapperServerOption) *ScrapperServer {
	router := chi.NewRouter()
	s := &ScrapperServer{
		api:    api,
		srv:    &http.Server{Addr: addr, Handler: router},
		router: router,
	}
	for _, opt := range opts {
		opt(s)
	}
	router.Use(s.metricsMiddleware)
	if cfg.Enabled && cfg.Rate > 0 && cfg.Burst > 0 {
		s.limiter = &ipRateLimiter{
			limiters: make(map[string]*rate.Limiter),
			rate:     rate.Limit(cfg.Rate),
			burst:    cfg.Burst,
		}
		router.Use(s.rateLimitMiddleware)
	}
	router.Post("/tg-chat/{id}", s.HandleRegisterChat)
	router.Delete("/tg-chat/{id}", s.HandleUnregisterChat)
	router.Post("/links", s.HandleAddLink)
	router.Delete("/links", s.HandleRemoveLink)
	router.Get("/links", s.HandleListLinks)
	router.Get("/list", s.HandleListAllLinks)
	if s.metricsHandler != nil {
		router.Get("/metrics", func(w http.ResponseWriter, r *http.Request) {
			s.metricsHandler.ServeHTTP(w, r)
		})
	}
	return s
}

func (s *ScrapperServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *ScrapperServer) Start(addr string) error {
	s.srv.Addr = addr
	if err := s.srv.ListenAndServe(); err != nil {
		return fmt.Errorf("listen and serve: %w", err)
	}
	return nil
}

func (s *ScrapperServer) Shutdown(ctx context.Context) error {
	if err := s.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	return nil
}

func (s *ScrapperServer) HandleRegisterChat(w http.ResponseWriter, r *http.Request) {
	chatID, ok := parseChatID(w, r)
	if !ok {
		return
	}
	if err := s.api.RegisterChat(r.Context(), chatID); err != nil {
		writeScrapperError(w, err, "register chat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{statusField: statusOK})
}

func (s *ScrapperServer) HandleUnregisterChat(w http.ResponseWriter, r *http.Request) {
	chatID, ok := parseChatID(w, r)
	if !ok {
		return
	}
	if err := s.api.UnregisterChat(r.Context(), chatID); err != nil {
		writeScrapperError(w, err, "unregister chat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{statusField: statusOK})
}

func (s *ScrapperServer) HandleAddLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link   string   `json:"link"`
		Tags   []string `json:"tags"`
		ChatID int64    `json:"chatId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Link) == "" || req.ChatID == 0 {
		writeJSONError(w, http.StatusBadRequest, "link and chatId are required")
		return
	}

	link, err := s.api.AddLink(r.Context(), req.ChatID, req.Link, req.Tags)
	if err != nil {
		writeScrapperError(w, err, "add link")
		return
	}

	writeJSON(w, http.StatusOK, map[string]domain.Link{"link": link})
}

func (s *ScrapperServer) HandleRemoveLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link   string `json:"link"`
		ChatID int64  `json:"chatId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Link) == "" || req.ChatID == 0 {
		writeJSONError(w, http.StatusBadRequest, "link and chatId are required")
		return
	}

	if err := s.api.RemoveLink(r.Context(), req.ChatID, req.Link); err != nil {
		writeScrapperError(w, err, "remove link")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{statusField: statusOK})
}

func (s *ScrapperServer) HandleListLinks(w http.ResponseWriter, r *http.Request) {
	chatID, err := strconv.ParseInt(r.URL.Query().Get("chatId"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid chatId")
		return
	}

	var tag *string
	if rawTag := strings.TrimSpace(r.URL.Query().Get("tag")); rawTag != "" {
		tag = &rawTag
	}

	links, listErr := s.api.ListLinks(r.Context(), chatID, tag)
	if listErr != nil {
		writeScrapperError(w, listErr, "list links")
		return
	}

	writeJSON(w, http.StatusOK, links)
}

func (s *ScrapperServer) HandleListAllLinks(w http.ResponseWriter, r *http.Request) {
	chatIDStr := r.Header.Get("Tg-Chat-Id")
	if chatIDStr == "" {
		chatIDStr = r.URL.Query().Get("chatId")
	}
	if chatIDStr == "" {
		writeJSONError(w, http.StatusBadRequest, "Tg-Chat-Id header is required")
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid Tg-Chat-Id header")
		return
	}

	var cachedLinks []domain.Link
	cacheKey := fmt.Sprintf("list:chat:%d", chatID)
	if cacheErr := s.api.GetWithCache(r.Context(), cacheKey, &cachedLinks); cacheErr == nil {
		writeJSON(w, http.StatusOK, cachedLinks)
		return
	}

	links, listErr := s.api.ListAllLinks(r.Context(), chatID)
	if listErr != nil {
		writeScrapperError(w, listErr, "list all links")
		return
	}

	_ = s.api.Set(r.Context(), cacheKey, links)
	writeJSON(w, http.StatusOK, links)
}

func (s *ScrapperServer) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.metrics == nil || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		startedAt := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)

		source := strings.TrimSpace(r.Header.Get(requestSourceHeader))
		s.metrics.ObserveAPIRequest(source, recorder.status, time.Since(startedAt))
	})
}

func parseChatID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	idStr := chi.URLParam(r, "id")
	chatID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid chat id")
		return 0, false
	}
	return chatID, true
}

func writeScrapperError(w http.ResponseWriter, err error, op string) {
	switch {
	case errors.Is(err, domain.ErrChatNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrLinkAlreadyTracked):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrInvalidLink):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		slog.Warn("Scrapper request failed", slog.String("operation", op), slog.Any("error", err))
		writeJSONError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *ScrapperServer) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.limiter == nil {
			next.ServeHTTP(w, r)
			return
		}

		ip := clientIP(r)
		if ip == "" {
			ip = "unknown"
		}
		limiter := s.getOrCreateLimiter(ip)
		if !limiter.Allow() {
			writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *ScrapperServer) getOrCreateLimiter(ip string) *rate.Limiter {
	s.limiter.mu.Lock()
	defer s.limiter.mu.Unlock()

	if limiter, ok := s.limiter.limiters[ip]; ok {
		return limiter
	}

	limiter := rate.NewLimiter(s.limiter.rate, s.limiter.burst)
	s.limiter.limiters[ip] = limiter
	return limiter
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		if len(parts) > 0 {
			ip := strings.TrimSpace(parts[0])
			if ip != "" {
				return ip
			}
		}
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
