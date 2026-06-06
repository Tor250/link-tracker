package application

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"link-tracker/internal/domain"
	metrics "link-tracker/internal/infrastructure/metrics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockLinkRepo struct{ mock.Mock }

func (m *mockLinkRepo) Add(ctx context.Context, l domain.Link) error {
	args := m.Called(ctx, l)
	return args.Error(0)
}
func (m *mockLinkRepo) Update(ctx context.Context, l domain.Link) error {
	args := m.Called(ctx, l)
	return args.Error(0)
}
func (m *mockLinkRepo) UpdateWithOutbox(ctx context.Context, l domain.Link, u domain.LinkUpdate) error {
	args := m.Called(ctx, l, u)
	return args.Error(0)
}
func (m *mockLinkRepo) Remove(ctx context.Context, cid int64, url string) error {
	args := m.Called(ctx, cid, url)
	return args.Error(0)
}
func (m *mockLinkRepo) List(ctx context.Context, cid int64, tag *string) ([]domain.Link, error) {
	args := m.Called(ctx, cid, tag)
	return args.Get(0).([]domain.Link), args.Error(1)
}
func (m *mockLinkRepo) ListPage(ctx context.Context, limit, offset int) ([]domain.Link, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0).([]domain.Link), args.Error(1)
}
func (m *mockLinkRepo) FindByURL(ctx context.Context, url string) ([]domain.Link, error) {
	args := m.Called(ctx, url)
	return args.Get(0).([]domain.Link), args.Error(1)
}
func (m *mockLinkRepo) ListAll(ctx context.Context) ([]domain.Link, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Link), args.Error(1)
}

type mockChatRepo struct{ mock.Mock }

func (m *mockChatRepo) Add(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockChatRepo) Remove(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockChatRepo) Exists(ctx context.Context, id int64) (bool, error) {
	args := m.Called(ctx, id)
	return args.Bool(0), args.Error(1)
}

type mockGHClient struct{ mock.Mock }

func (m *mockGHClient) GetLastUpdated(ctx context.Context, owner, repo string) (time.Time, error) {
	args := m.Called(ctx, owner, repo)
	return args.Get(0).(time.Time), args.Error(1)
}
func (m *mockGHClient) GetSnapshot(ctx context.Context, owner, repo string) (domain.LinkUpdate, error) {
	args := m.Called(ctx, owner, repo)
	return args.Get(0).(domain.LinkUpdate), args.Error(1)
}

type mockSOClient struct{ mock.Mock }

func (m *mockSOClient) GetLastUpdated(ctx context.Context, questionID string) (time.Time, error) {
	args := m.Called(ctx, questionID)
	return args.Get(0).(time.Time), args.Error(1)
}
func (m *mockSOClient) GetSnapshot(ctx context.Context, questionID string) (domain.LinkUpdate, error) {
	args := m.Called(ctx, questionID)
	return args.Get(0).(domain.LinkUpdate), args.Error(1)
}

type mockBotNotifier struct{ mock.Mock }

func (m *mockBotNotifier) Notify(ctx context.Context, u domain.LinkUpdate) error {
	return m.Called(ctx, u).Error(0)
}

type mockDeferredBotNotifier struct{ mock.Mock }

func (m *mockDeferredBotNotifier) Notify(ctx context.Context, u domain.LinkUpdate) error {
	return m.Called(ctx, u).Error(0)
}

func (m *mockDeferredBotNotifier) Deferred() bool {
	return true
}

func TestLinkUseCase_AddLink_Success(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Add", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == "https://github.com/a/b" && l.ChatID == 1 && !l.UpdatedAt.IsZero()
	})).Return(nil)

	link, err := uc.AddLink(ctx, 1, "https://github.com/a/b", []string{"go"})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/a/b", link.URL)
	assert.Equal(t, int64(1), link.ChatID)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_AddLink_UpdatesTrackedLinksMetric(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	scrapperMetrics := metrics.NewScrapperMetrics("")
	metricsSrv := httptest.NewServer(scrapperMetrics.Handler())
	defer metricsSrv.Close()

	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil, WithMetrics(scrapperMetrics))

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Add", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == "https://github.com/a/b" && l.ChatID == 1 && !l.UpdatedAt.IsZero()
	})).Return(nil)

	_, err := uc.AddLink(ctx, 1, "https://github.com/a/b", []string{"go"})
	require.NoError(t, err)

	resp, err := http.Get(metricsSrv.URL)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `links_on_track_total{tracked_source="github"} 1`)
}

func TestLinkUseCase_AddLink_InvalidChat(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(999)).Return(false, nil)

	_, err := uc.AddLink(ctx, 999, "https://github.com/a/b", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrChatNotFound)
}

func TestLinkUseCase_RemoveLink_Success(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Remove", ctx, int64(1), "https://github.com/a/b").Return(nil)

	err := uc.RemoveLink(ctx, 1, "https://github.com/a/b")
	require.NoError(t, err)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RemoveLink_ChatNotFound(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(2)).Return(false, nil)

	err := uc.RemoveLink(ctx, 2, "https://github.com/a/b")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrChatNotFound)
}

func TestLinkUseCase_RemoveLink_NotFound(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(linkRepo, chatRepo, nil, nil, nil)

	chatRepo.On("Exists", ctx, int64(1)).Return(true, nil)
	linkRepo.On("Remove", ctx, int64(1), "https://missing").Return(errors.New("not found"))

	err := uc.RemoveLink(ctx, 1, "https://missing")
	require.Error(t, err)
	chatRepo.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_ListLinks_WithTagFilter(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	uc := NewLinkUseCase(linkRepo, nil, nil, nil, nil)

	expected := []domain.Link{{URL: "https://a.com", Tags: []string{"work"}}}
	linkRepo.On("List", ctx, int64(1), mock.MatchedBy(func(t *string) bool {
		return t != nil && *t == "work"
	})).Return(expected, nil)

	tag := "work"
	links, err := uc.ListLinks(ctx, 1, &tag)
	require.NoError(t, err)
	assert.Equal(t, expected, links)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_GitHub_UpdateDetected(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	gh := new(mockGHClient)
	bot := new(mockBotNotifier)

	uc := NewLinkUseCase(
		linkRepo,
		chatRepo,
		gh,
		nil,
		bot,
		WithCheckBatchSize(1),
		WithCheckWorkers(4),
	)

	oldTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()
	testURL := "https://github.com/owner/repo"

	linkRepo.On("ListPage", ctx, 1, 0).Return([]domain.Link{
		{URL: testURL, ChatID: 1, UpdatedAt: oldTime, Tags: []string{}},
	}, nil)
	linkRepo.On("ListPage", ctx, 1, 1).Return([]domain.Link{}, nil)
	gh.On("GetLastUpdated", ctx, "owner", "repo").Return(newTime, nil)
	linkRepo.On("Update", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == testURL && l.ChatID == 1 && l.UpdatedAt.Equal(newTime)
	})).Return(nil)
	gh.On("GetSnapshot", ctx, "owner", "repo").Return(domain.LinkUpdate{
		Description: "GitHub Issue\nТема: repo\nАвтор: octocat\nСоздано: 2024-01-01T10:00:00Z\nПревью: update",
	}, nil)
	bot.On("Notify", ctx, mock.MatchedBy(func(u domain.LinkUpdate) bool {
		return strings.TrimSpace(u.URL) == testURL &&
			len(u.TgChatIDs) == 1 &&
			strings.Contains(u.Description, "GitHub Issue")
	})).Return(nil)

	uc.CheckAllLinks(ctx)

	gh.AssertExpectations(t)
	bot.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_StackOverflow_UpdateDetected(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	chatRepo := new(mockChatRepo)
	so := new(mockSOClient)
	bot := new(mockBotNotifier)

	uc := NewLinkUseCase(
		linkRepo,
		chatRepo,
		nil,
		so,
		bot,
		WithCheckBatchSize(1),
		WithCheckWorkers(1),
	)

	oldTime := time.Now().Add(-2 * time.Hour)
	newTime := time.Now()
	testURL := "https://stackoverflow.com/questions/12345/test"

	linkRepo.On("ListPage", ctx, 1, 0).Return([]domain.Link{
		{URL: testURL, ChatID: 2, UpdatedAt: oldTime},
	}, nil)
	linkRepo.On("ListPage", ctx, 1, 1).Return([]domain.Link{}, nil)
	so.On("GetLastUpdated", ctx, "12345").Return(newTime, nil)
	linkRepo.On("Update", ctx, mock.MatchedBy(func(l domain.Link) bool {
		return l.URL == testURL && l.ChatID == 2 && l.UpdatedAt.Equal(newTime)
	})).Return(nil)
	so.On("GetSnapshot", ctx, "12345").Return(domain.LinkUpdate{
		Description: "StackOverflow ответ\nТема: test\nАвтор: alice\nСоздано: 2024-01-01T11:00:00Z\nПревью: answer",
	}, nil)
	bot.On("Notify", ctx, mock.MatchedBy(func(u domain.LinkUpdate) bool {
		return strings.TrimSpace(u.URL) == testURL &&
			len(u.TgChatIDs) == 1 &&
			strings.Contains(u.Description, "StackOverflow ответ")
	})).Return(nil)

	uc.CheckAllLinks(ctx)

	so.AssertExpectations(t)
	bot.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_UsesTransactionalOutboxForDeferredNotifier(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	gh := new(mockGHClient)
	bot := new(mockDeferredBotNotifier)

	uc := NewLinkUseCase(
		linkRepo,
		nil,
		gh,
		nil,
		bot,
		WithCheckBatchSize(1),
		WithCheckWorkers(1),
	)

	oldTime := time.Now().Add(-1 * time.Hour).UTC()
	newTime := time.Now().UTC()
	testURL := "https://github.com/owner/repo"

	linkRepo.On("ListPage", ctx, 1, 0).Return([]domain.Link{
		{URL: testURL, ChatID: 1, UpdatedAt: oldTime},
	}, nil)
	linkRepo.On("ListPage", ctx, 1, 1).Return([]domain.Link{}, nil)
	gh.On("GetLastUpdated", ctx, "owner", "repo").Return(newTime, nil)
	gh.On("GetSnapshot", ctx, "owner", "repo").Return(domain.LinkUpdate{
		Description: "GitHub Issue\nТема: repo\nАвтор: octocat\nСоздано: 2024-01-01T10:00:00Z\nПревью: update",
	}, nil)
	linkRepo.On("UpdateWithOutbox", ctx,
		mock.MatchedBy(func(l domain.Link) bool {
			return l.URL == testURL && l.ChatID == 1 && l.UpdatedAt.Equal(newTime)
		}),
		mock.MatchedBy(func(u domain.LinkUpdate) bool {
			return strings.TrimSpace(u.URL) == testURL &&
				len(u.TgChatIDs) == 1 &&
				u.TgChatIDs[0] == 1 &&
				strings.Contains(u.Description, "GitHub Issue")
		}),
	).Return(nil)

	uc.CheckAllLinks(ctx)

	linkRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	bot.AssertNotCalled(t, "Notify", mock.Anything, mock.Anything)
	gh.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestCheckAllLinks_BatchesAndContinuesAfterFailure(t *testing.T) {
	ctx := context.Background()
	linkRepo := &fakePagedLinkRepo{
		pages: map[int][]domain.Link{
			0: []domain.Link{
				{URL: "https://github.com/owner/success-1", ChatID: 1, UpdatedAt: time.Now().Add(-time.Hour)},
				{URL: "https://github.com/owner/failure", ChatID: 2, UpdatedAt: time.Now().Add(-time.Hour)},
			},
			2: []domain.Link{
				{URL: "https://github.com/owner/success-2", ChatID: 3, UpdatedAt: time.Now().Add(-time.Hour)},
				{URL: "https://github.com/owner/success-3", ChatID: 4, UpdatedAt: time.Now().Add(-time.Hour)},
			},
		},
	}
	chatRepo := new(mockChatRepo)
	bot := new(recordingBotNotifier)
	gh := new(blockingGitHubClient)

	release := make(chan struct{})
	gh.release = release
	gh.results = map[string]blockingGitHubResult{
		"https://github.com/owner/success-1": {
			lastUpdated: time.Now(),
			snapshot: domain.LinkUpdate{
				Description: "GitHub Issue success-1",
			},
		},
		"https://github.com/owner/failure": {
			lastErr: errors.New("temporary API error"),
		},
		"https://github.com/owner/success-2": {
			lastUpdated: time.Now(),
			snapshot: domain.LinkUpdate{
				Description: "GitHub Issue success-2",
			},
		},
		"https://github.com/owner/success-3": {
			lastUpdated: time.Now(),
			snapshot: domain.LinkUpdate{
				Description: "GitHub Issue success-3",
			},
		},
	}

	uc := NewLinkUseCase(
		linkRepo,
		chatRepo,
		gh,
		nil,
		bot,
		WithCheckBatchSize(2),
		WithCheckWorkers(2),
	)

	done := make(chan struct{})
	go func() {
		uc.CheckAllLinks(ctx)
		close(done)
	}()

	require.Eventually(t, func() bool {
		return linkRepo.pageCalls() >= 1 && gh.startedCount() >= 2
	}, 3*time.Second, 10*time.Millisecond)
	close(release)

	require.Eventually(t, func() bool {
		return linkRepo.pageCalls() >= 3 && bot.count() >= 4
	}, 3*time.Second, 10*time.Millisecond)
	<-done

	updates := bot.updates()
	require.Len(t, updates, 4)
	successCount := 0
	failureCount := 0
	for _, update := range updates {
		switch {
		case strings.Contains(update.Description, "Не удалось обработать"):
			failureCount++
		case strings.Contains(update.Description, "GitHub Issue"):
			successCount++
		}
	}
	assert.Equal(t, 1, failureCount)
	assert.Equal(t, 3, successCount)
	assert.GreaterOrEqual(t, gh.maxConcurrent(), int32(2))
	assert.Equal(t, []pageCall{{limit: 2, offset: 0}, {limit: 2, offset: 2}, {limit: 2, offset: 4}}, linkRepo.calls())
}

func TestCheckAllLinks_APIError_Continues(t *testing.T) {
	ctx := context.Background()
	linkRepo := new(mockLinkRepo)
	gh := new(mockGHClient)
	uc := NewLinkUseCase(linkRepo, nil, gh, nil, nil, WithCheckBatchSize(1))

	linkRepo.On("ListPage", ctx, 1, 0).Return([]domain.Link{
		{URL: "https://github.com/owner/repo", ChatID: 1},
	}, nil)
	linkRepo.On("ListPage", ctx, 1, 1).Return([]domain.Link{}, nil)
	gh.On("GetLastUpdated", ctx, "owner", "repo").Return(time.Time{}, errors.New("rate limited"))

	uc.CheckAllLinks(ctx)

	gh.AssertExpectations(t)
	linkRepo.AssertExpectations(t)
}

func TestLinkUseCase_RegisterChat_Success(t *testing.T) {
	ctx := context.Background()
	chatRepo := new(mockChatRepo)
	uc := NewLinkUseCase(nil, chatRepo, nil, nil, nil)
	chatRepo.On("Add", ctx, int64(1)).Return(nil)

	err := uc.RegisterChat(ctx, 1)
	require.NoError(t, err)
	chatRepo.AssertExpectations(t)
}

type pageCall struct {
	limit  int
	offset int
}

type fakePagedLinkRepo struct {
	mu     sync.Mutex
	callsV []pageCall
	pages  map[int][]domain.Link
}

func (r *fakePagedLinkRepo) Add(context.Context, domain.Link) error      { return nil }
func (r *fakePagedLinkRepo) Update(context.Context, domain.Link) error   { return nil }
func (r *fakePagedLinkRepo) Remove(context.Context, int64, string) error { return nil }
func (r *fakePagedLinkRepo) List(context.Context, int64, *string) ([]domain.Link, error) {
	return nil, nil
}
func (r *fakePagedLinkRepo) FindByURL(context.Context, string) ([]domain.Link, error) {
	return nil, nil
}
func (r *fakePagedLinkRepo) ListAll(context.Context) ([]domain.Link, error) {
	var result []domain.Link
	for _, page := range r.pages {
		result = append(result, page...)
	}
	return result, nil
}
func (r *fakePagedLinkRepo) ListPage(_ context.Context, limit, offset int) ([]domain.Link, error) {
	r.mu.Lock()
	r.callsV = append(r.callsV, pageCall{limit: limit, offset: offset})
	page := append([]domain.Link(nil), r.pages[offset]...)
	r.mu.Unlock()
	return page, nil
}
func (r *fakePagedLinkRepo) calls() []pageCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]pageCall(nil), r.callsV...)
}
func (r *fakePagedLinkRepo) pageCalls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.callsV)
}

type blockingGitHubResult struct {
	lastUpdated time.Time
	lastErr     error
	snapshot    domain.LinkUpdate
}

type blockingGitHubClient struct {
	mu      sync.Mutex
	results map[string]blockingGitHubResult
	started []string
	active  int32
	maxSeen int32
	release <-chan struct{}
}

func (c *blockingGitHubClient) GetLastUpdated(_ context.Context, owner, repo string) (time.Time, error) {
	url := "https://github.com/" + owner + "/" + repo
	c.mu.Lock()
	c.started = append(c.started, url)
	c.active++
	if c.active > c.maxSeen {
		c.maxSeen = c.active
	}
	c.mu.Unlock()

	<-c.release

	c.mu.Lock()
	defer func() {
		c.active--
		c.mu.Unlock()
	}()
	if result, ok := c.results[url]; ok {
		return result.lastUpdated, result.lastErr
	}
	return time.Time{}, nil
}

func (c *blockingGitHubClient) GetSnapshot(_ context.Context, owner, repo string) (domain.LinkUpdate, error) {
	url := "https://github.com/" + owner + "/" + repo
	c.mu.Lock()
	defer c.mu.Unlock()
	if result, ok := c.results[url]; ok {
		return result.snapshot, nil
	}
	return domain.LinkUpdate{Description: url}, nil
}

func (c *blockingGitHubClient) startedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.started)
}

func (c *blockingGitHubClient) maxConcurrent() int32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.maxSeen
}

type recordingBotNotifier struct {
	mu       sync.Mutex
	updatesV []domain.LinkUpdate
}

func (b *recordingBotNotifier) Notify(_ context.Context, update domain.LinkUpdate) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.updatesV = append(b.updatesV, update)
	return nil
}

func (b *recordingBotNotifier) updates() []domain.LinkUpdate {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]domain.LinkUpdate(nil), b.updatesV...)
}

func (b *recordingBotNotifier) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.updatesV)
}
