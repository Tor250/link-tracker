package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"link-tracker/internal/domain"
)

type LinkUseCase struct {
	links domain.LinkRepository
	chats domain.ChatRepository
	gh    domain.GitHubClient
	so    domain.StackOverflowClient
	bot   domain.BotNotifier
	cache domain.CacheClient

	checkBatchSize int
	checkWorkers   int
}

const defaultCheckBatchSize = 100

type LinkUseCaseOption func(*LinkUseCase)

func WithCheckBatchSize(batchSize int) LinkUseCaseOption {
	return func(uc *LinkUseCase) {
		if batchSize > 0 {
			uc.checkBatchSize = batchSize
		}
	}
}

func WithCheckWorkers(workers int) LinkUseCaseOption {
	return func(uc *LinkUseCase) {
		if workers > 0 {
			uc.checkWorkers = workers
		}
	}
}

func WithCache(cache domain.CacheClient) LinkUseCaseOption {
	return func(uc *LinkUseCase) {
		uc.cache = cache
	}
}

func NewLinkUseCase(
	links domain.LinkRepository,
	chats domain.ChatRepository,
	gh domain.GitHubClient,
	so domain.StackOverflowClient,
	bot domain.BotNotifier,
	opts ...LinkUseCaseOption,
) *LinkUseCase {
	uc := &LinkUseCase{
		links:          links,
		chats:          chats,
		gh:             gh,
		so:             so,
		bot:            bot,
		checkBatchSize: defaultCheckBatchSize,
		checkWorkers:   1,
	}
	for _, opt := range opts {
		opt(uc)
	}
	return uc
}

func (uc *LinkUseCase) RegisterChat(ctx context.Context, chatID int64) error {
	if err := uc.chats.Add(ctx, chatID); err != nil {
		return fmt.Errorf("add chat: %w", err)
	}
	return nil
}

func (uc *LinkUseCase) UnregisterChat(ctx context.Context, chatID int64) error {
	if err := uc.chats.Remove(ctx, chatID); err != nil {
		return fmt.Errorf("remove chat: %w", err)
	}
	return nil
}

func (uc *LinkUseCase) AddLink(ctx context.Context, chatID int64, linkURL string, tags []string) (domain.Link, error) {
	normalizedURL := strings.TrimSpace(linkURL)
	if normalizedURL == "" {
		return domain.Link{}, domain.ErrInvalidLink
	}
	if _, err := url.ParseRequestURI(normalizedURL); err != nil {
		return domain.Link{}, domain.ErrInvalidLink
	}

	exists, existsErr := uc.chats.Exists(ctx, chatID)
	if existsErr != nil {
		return domain.Link{}, fmt.Errorf("check chat exists: %w", existsErr)
	}
	if !exists {
		return domain.Link{}, domain.ErrChatNotFound
	}

	link := domain.Link{
		URL:       normalizedURL,
		Tags:      append([]string(nil), tags...),
		ChatID:    chatID,
		UpdatedAt: time.Now().UTC(),
	}
	if addErr := uc.links.Add(ctx, link); addErr != nil {
		if errors.Is(addErr, domain.ErrLinkAlreadyTracked) {
			return domain.Link{}, domain.ErrLinkAlreadyTracked
		}
		return domain.Link{}, fmt.Errorf("add link: %w", addErr)
	}

	uc.InvalidateChatCache(ctx, chatID)

	return link, nil
}

func (uc *LinkUseCase) RemoveLink(ctx context.Context, chatID int64, linkURL string) error {
	normalizedURL := strings.TrimSpace(linkURL)
	if normalizedURL == "" {
		return domain.ErrInvalidLink
	}
	if _, err := url.ParseRequestURI(normalizedURL); err != nil {
		return domain.ErrInvalidLink
	}

	exists, existsErr := uc.chats.Exists(ctx, chatID)
	if existsErr != nil {
		return fmt.Errorf("check chat exists: %w", existsErr)
	}
	if !exists {
		return domain.ErrChatNotFound
	}

	if removeErr := uc.links.Remove(ctx, chatID, normalizedURL); removeErr != nil {
		return fmt.Errorf("remove link: %w", removeErr)
	}

	uc.InvalidateChatCache(ctx, chatID)

	return nil
}

func (uc *LinkUseCase) ListLinks(ctx context.Context, chatID int64, tag *string) ([]domain.Link, error) {
	links, err := uc.links.List(ctx, chatID, tag)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	return links, nil
}

func (uc *LinkUseCase) ListAllLinks(ctx context.Context, chatID int64) ([]domain.Link, error) {
	cacheKey := fmt.Sprintf("list:chat:%d", chatID)

	if uc.cache != nil {
		var links []domain.Link
		if err := uc.cache.Get(ctx, cacheKey, &links); err == nil {
			return links, nil
		}
	}

	links, err := uc.links.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list all links: %w", err)
	}

	if uc.cache != nil {
		if cacheErr := uc.cache.Set(ctx, cacheKey, links); cacheErr != nil {
			slog.Warn("Failed to cache links for chat", slog.Int64("chat_id", chatID), slog.Any("error", cacheErr))
		}
	}

	return links, nil
}

func (uc *LinkUseCase) InvalidateChatCache(ctx context.Context, chatID int64) {
	if uc.cache == nil {
		return
	}
	cacheKey := fmt.Sprintf("list:chat:%d", chatID)
	if cacheErr := uc.cache.Delete(ctx, cacheKey); cacheErr != nil {
		slog.Warn("Failed to invalidate cache for chat", slog.Int64("chat_id", chatID), slog.Any("error", cacheErr))
	}
}

func (uc *LinkUseCase) GetWithCache(ctx context.Context, cacheKey string, result interface{}) error {
	if uc.cache == nil {
		return errors.New("cache is not configured")
	}
	if err := uc.cache.Get(ctx, cacheKey, result); err != nil {
		return fmt.Errorf("cache get failed: %w", err)
	}
	return nil
}

func (uc *LinkUseCase) Set(ctx context.Context, cacheKey string, result interface{}) error {
	if uc.cache == nil {
		return errors.New("cache is not configured")
	}
	if err := uc.cache.Set(ctx, cacheKey, result); err != nil {
		return fmt.Errorf("cache set failed: %w", err)
	}
	return nil
}

func (uc *LinkUseCase) CheckAllLinks(ctx context.Context) {
	batchSize := uc.checkBatchSize
	if batchSize <= 0 {
		batchSize = 1
	}
	workers := uc.checkWorkers
	if workers <= 0 {
		workers = 1
	}

	for offset := 0; ; offset += batchSize {
		links, listErr := uc.links.ListPage(ctx, batchSize, offset)
		if listErr != nil {
			slog.Error("Failed to list links for checking",
				slog.Int("offset", offset),
				slog.Any("error", listErr))
			return
		}
		if len(links) == 0 {
			return
		}

		slog.Debug("Starting link check batch",
			slog.Int("count", len(links)),
			slog.Int("offset", offset))

		failures := uc.processBatch(ctx, links, workers)
		if len(failures) > 0 {
			for _, failure := range failures {
				slog.Warn("Failed to process link",
					slog.String("url", failure.link.URL),
					slog.Int64("chat_id", failure.link.ChatID),
					slog.Any("error", failure.err))
				if uc.bot != nil {
					_ = uc.bot.Notify(ctx, domain.LinkUpdate{
						URL:         failure.link.URL,
						Description: "Не удалось обработать ссылку",
						TgChatIDs:   []int64{failure.link.ChatID},
					})
				}
			}
		}

		if len(links) < batchSize {
			return
		}
	}
}

type linkCheckFailure struct {
	link domain.Link
	err  error
}

func (uc *LinkUseCase) processBatch(ctx context.Context, batch []domain.Link, workers int) []linkCheckFailure {
	if workers <= 1 || len(batch) <= 1 {
		return uc.processBatchSequential(ctx, batch)
	}

	workerCount := workers
	if workerCount > len(batch) {
		workerCount = len(batch)
	}

	jobs := make(chan domain.Link)
	failures := make(chan linkCheckFailure, len(batch))

	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for link := range jobs {
				if err := uc.checkLink(ctx, link); err != nil {
					failures <- linkCheckFailure{link: link, err: err}
				}
			}
		}()
	}

	go func() {
		for _, link := range batch {
			jobs <- link
		}
		close(jobs)
		wg.Wait()
		close(failures)
	}()

	results := make([]linkCheckFailure, 0, len(batch))
	for failure := range failures {
		results = append(results, failure)
	}
	return results
}

func (uc *LinkUseCase) processBatchSequential(ctx context.Context, batch []domain.Link) []linkCheckFailure {
	results := make([]linkCheckFailure, 0)
	for _, link := range batch {
		if err := uc.checkLink(ctx, link); err != nil {
			results = append(results, linkCheckFailure{link: link, err: err})
		}
	}
	return results
}

func (uc *LinkUseCase) checkLink(ctx context.Context, link domain.Link) error {
	lastUpdated, supported, err := uc.fetchLastUpdated(ctx, link)
	if err != nil {
		return err
	}
	if !supported {
		return nil
	}

	slog.Debug("Comparing timestamps",
		slog.String("url", link.URL),
		slog.Time("last_updated", lastUpdated),
		slog.Time("stored_updated_at", link.UpdatedAt))

	if !lastUpdated.After(link.UpdatedAt) {
		slog.Debug("No update detected", slog.String("url", link.URL))
		return nil
	}

	notification, err := uc.fetchNotification(ctx, link)
	if err != nil {
		return err
	}
	notification.URL = link.URL
	notification.TgChatIDs = []int64{link.ChatID}

	updatedLink := link
	updatedLink.UpdatedAt = lastUpdated

	if useOutbox(uc.bot) {
		outboxRepo, ok := uc.links.(domain.LinkOutboxRepository)
		if ok {
			if updateErr := outboxRepo.UpdateWithOutbox(ctx, updatedLink, notification); updateErr != nil {
				return fmt.Errorf("update link with outbox: %w", updateErr)
			}
			return nil
		}
	}

	if updateErr := uc.links.Update(ctx, updatedLink); updateErr != nil {
		return fmt.Errorf("update link: %w", updateErr)
	}

	slog.Info("Update detected, sending notification",
		slog.String("url", link.URL),
		slog.Int64("chat_id", link.ChatID))

	if uc.bot != nil {
		if notifyErr := uc.bot.Notify(ctx, notification); notifyErr != nil {
			return fmt.Errorf("notify update: %w", notifyErr)
		}
	}

	return nil
}

func useOutbox(bot domain.BotNotifier) bool {
	deferredNotifier, ok := bot.(domain.DeferredBotNotifier)
	return ok && deferredNotifier.Deferred()
}

func (uc *LinkUseCase) fetchNotification(ctx context.Context, link domain.Link) (domain.LinkUpdate, error) {
	switch {
	case isGitHubURL(link.URL):
		owner, repo := parseGitHubURL(link.URL)
		if owner == "" || repo == "" {
			return domain.LinkUpdate{}, fmt.Errorf("failed to parse GitHub URL: %s", link.URL)
		}
		if uc.gh == nil {
			return domain.LinkUpdate{}, errors.New("GitHub client is not configured")
		}

		snapshot, err := uc.gh.GetSnapshot(ctx, owner, repo)
		if err != nil {
			return domain.LinkUpdate{}, fmt.Errorf("fetch GitHub snapshot: %w", err)
		}
		return snapshot, nil
	case isStackOverflowURL(link.URL):
		questionID := parseStackOverflowID(link.URL)
		if questionID == "" {
			return domain.LinkUpdate{}, fmt.Errorf("failed to parse StackOverflow URL: %s", link.URL)
		}
		if uc.so == nil {
			return domain.LinkUpdate{}, errors.New("StackOverflow client is not configured")
		}

		snapshot, err := uc.so.GetSnapshot(ctx, questionID)
		if err != nil {
			return domain.LinkUpdate{}, fmt.Errorf("fetch StackOverflow snapshot: %w", err)
		}
		return snapshot, nil
	default:
		return domain.LinkUpdate{}, nil
	}
}

func (uc *LinkUseCase) fetchLastUpdated(ctx context.Context, link domain.Link) (time.Time, bool, error) {
	switch {
	case isGitHubURL(link.URL):
		owner, repo := parseGitHubURL(link.URL)
		slog.Debug("Checking GitHub link",
			slog.String("url", link.URL),
			slog.String("owner", owner),
			slog.String("repo", repo))

		if owner == "" || repo == "" {
			return time.Time{}, true, fmt.Errorf("failed to parse GitHub URL: %s", link.URL)
		}
		if uc.gh == nil {
			return time.Time{}, true, errors.New("GitHub client is not configured")
		}

		lastUpdated, err := uc.gh.GetLastUpdated(ctx, owner, repo)
		if err != nil {
			return time.Time{}, true, fmt.Errorf("fetch GitHub last updated: %w", err)
		}
		return lastUpdated, true, nil
	case isStackOverflowURL(link.URL):
		questionID := parseStackOverflowID(link.URL)
		slog.Debug("Checking StackOverflow link",
			slog.String("url", link.URL),
			slog.String("question_id", questionID))

		if questionID == "" {
			return time.Time{}, true, fmt.Errorf("failed to parse StackOverflow URL: %s", link.URL)
		}
		if uc.so == nil {
			return time.Time{}, true, errors.New("StackOverflow client is not configured")
		}

		lastUpdated, err := uc.so.GetLastUpdated(ctx, questionID)
		if err != nil {
			return time.Time{}, true, fmt.Errorf("fetch StackOverflow last updated: %w", err)
		}
		return lastUpdated, true, nil
	default:
		slog.Debug("Unsupported URL type, skipping", slog.String("url", link.URL))
		return time.Time{}, false, nil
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
	s = strings.Split(s, "#")[0]
	parts := strings.Split(s, "/")
	for i, p := range parts {
		if p == "questions" && i+1 < len(parts) {
			return strings.Split(parts[i+1], "?")[0]
		}
	}
	return ""
}
