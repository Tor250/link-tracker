package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"link-tracker/internal/domain"

	"github.com/go-chi/chi/v5"
)

type LinkUseCase struct {
	links domain.LinkRepository
	chats domain.ChatRepository
	gh    domain.GitHubClient
	so    domain.StackOverflowClient
	bot   domain.BotNotifier
}

func NewLinkUseCase(
	links domain.LinkRepository,
	chats domain.ChatRepository,
	gh domain.GitHubClient,
	so domain.StackOverflowClient,
	bot domain.BotNotifier,
) *LinkUseCase {
	return &LinkUseCase{
		links: links,
		chats: chats,
		gh:    gh,
		so:    so,
		bot:   bot,
	}
}

func (uc *LinkUseCase) RegisterChat(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	var chatID int64
	if _, err := fmt.Sscan(idStr, &chatID); err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}
	if err := uc.chats.Add(chatID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (uc *LinkUseCase) UnregisterChat(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	var chatID int64
	if _, err := fmt.Sscan(idStr, &chatID); err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}
	if err := uc.chats.Remove(chatID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (uc *LinkUseCase) AddLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link   string   `json:"link"`
		Tags   []string `json:"tags"`
		ChatID int64    `json:"chatId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Link = strings.TrimSpace(req.Link)
	if req.Link == "" || req.ChatID == 0 {
		http.Error(w, "link and chatId are required", http.StatusBadRequest)
		return
	}
	if _, err := url.ParseRequestURI(req.Link); err != nil {
		http.Error(w, "invalid url format", http.StatusBadRequest)
		return
	}

	exists, existsErr := uc.chats.Exists(req.ChatID)
	if existsErr != nil {
		http.Error(w, "failed to check chat: "+existsErr.Error(), http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "chat not registered", http.StatusNotFound)
		return
	}

	link := domain.Link{
		URL:       req.Link,
		Tags:      req.Tags,
		ChatID:    req.ChatID,
		UpdatedAt: time.Now().UTC(),
	}
	if addErr := uc.links.Add(link); addErr != nil {
		http.Error(w, addErr.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (uc *LinkUseCase) RemoveLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link   string `json:"link"`
		ChatID int64  `json:"chatId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	req.Link = strings.TrimSpace(req.Link)
	if req.Link == "" || req.ChatID == 0 {
		http.Error(w, "link and chatId are required", http.StatusBadRequest)
		return
	}

	exists, existsErr := uc.chats.Exists(req.ChatID)
	if existsErr != nil {
		http.Error(w, "failed to check chat: "+existsErr.Error(), http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "chat not registered", http.StatusNotFound)
		return
	}

	if removeErr := uc.links.Remove(req.ChatID, req.Link); removeErr != nil {
		http.Error(w, removeErr.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (uc *LinkUseCase) ListLinks(w http.ResponseWriter, r *http.Request) {
	chatIDStr := r.URL.Query().Get("chatId")
	var chatID int64
	if _, err := fmt.Sscan(chatIDStr, &chatID); err != nil {
		http.Error(w, "invalid chatId", http.StatusBadRequest)
		return
	}

	var tag *string
	if t := strings.TrimSpace(r.URL.Query().Get("tag")); t != "" {
		tag = &t
	}

	links, err := uc.links.List(chatID, tag)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(links)
}

func (uc *LinkUseCase) CheckAllLinks(ctx context.Context) {
	links, listErr := uc.links.ListAll()
	if listErr != nil {
		slog.Error("Failed to list links for checking", slog.String("error", listErr.Error()))
		return
	}

	slog.Debug("Starting link check cycle", slog.Int("count", len(links)))

	for _, link := range links {
		uc.checkLink(ctx, link)
	}
}

func (uc *LinkUseCase) checkLink(ctx context.Context, link domain.Link) {
	lastUpdated, ok := uc.fetchLastUpdated(ctx, link)
	if !ok {
		return
	}

	slog.Debug("Comparing timestamps",
		slog.String("url", link.URL),
		slog.Time("last_updated", lastUpdated),
		slog.Time("stored_updated_at", link.UpdatedAt))

	if !lastUpdated.After(link.UpdatedAt) {
		slog.Debug("No update detected", slog.String("url", link.URL))
		return
	}

	slog.Info("Update detected, sending notification",
		slog.String("url", link.URL),
		slog.Int64("chat_id", link.ChatID))

	if uc.bot != nil {
		_ = uc.bot.Notify(ctx, domain.LinkUpdate{
			URL:         link.URL,
			Description: "Update detected",
			TgChatIDs:   []int64{link.ChatID},
		})
	}

	_ = uc.links.Remove(link.ChatID, link.URL)
	_ = uc.links.Add(domain.Link{
		URL:       link.URL,
		Tags:      link.Tags,
		ChatID:    link.ChatID,
		UpdatedAt: lastUpdated,
	})
}

func (uc *LinkUseCase) fetchLastUpdated(ctx context.Context, link domain.Link) (time.Time, bool) {
	switch {
	case isGitHubURL(link.URL):
		owner, repo := parseGitHubURL(link.URL)
		slog.Debug("Checking GitHub link",
			slog.String("url", link.URL),
			slog.String("owner", owner),
			slog.String("repo", repo))

		if owner == "" || repo == "" {
			slog.Warn("Failed to parse GitHub URL", slog.String("url", link.URL))
			return time.Time{}, false
		}
		if uc.gh == nil {
			slog.Warn("GitHub client is not configured")
			return time.Time{}, false
		}

		lastUpdated, err := uc.gh.GetLastUpdated(ctx, owner, repo)
		if err != nil {
			slog.Warn("Failed to fetch last updated",
				slog.String("url", link.URL),
				slog.String("error", err.Error()))
			return time.Time{}, false
		}
		return lastUpdated, true
	case isStackOverflowURL(link.URL):
		questionID := parseStackOverflowID(link.URL)
		slog.Debug("Checking StackOverflow link",
			slog.String("url", link.URL),
			slog.String("question_id", questionID))

		if questionID == "" {
			slog.Warn("Failed to parse StackOverflow URL", slog.String("url", link.URL))
			return time.Time{}, false
		}
		if uc.so == nil {
			slog.Warn("StackOverflow client is not configured")
			return time.Time{}, false
		}

		lastUpdated, err := uc.so.GetLastUpdated(ctx, questionID)
		if err != nil {
			slog.Warn("Failed to fetch last updated",
				slog.String("url", link.URL),
				slog.String("error", err.Error()))
			return time.Time{}, false
		}
		return lastUpdated, true
	default:
		slog.Debug("Unsupported URL type, skipping", slog.String("url", link.URL))
		return time.Time{}, false
	}
}

func isGitHubURL(s string) bool {
	return strings.Contains(s, "github.com")
}

func isStackOverflowURL(s string) bool {
	return strings.Contains(s, "stackoverflow.com/questions")
}

const minGitHubPathParts = 2

func parseGitHubURL(s string) (owner, repo string) {
	s = strings.Split(s, "#")[0]
	s = strings.Split(s, "?")[0]
	s = strings.TrimSuffix(s, "/")

	u, err := url.Parse(s)
	if err != nil {
		return "", ""
	}
	if u.Host != "github.com" && u.Host != "www.github.com" {
		return "", ""
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < minGitHubPathParts {
		return "", ""
	}
	return parts[0], parts[1]
}

func parseStackOverflowID(s string) string {
	parts := strings.Split(s, "/")
	for i, p := range parts {
		if p == "questions" && i+1 < len(parts) {
			return strings.Split(parts[i+1], "?")[0]
		}
	}
	return ""
}
