package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessor_FilterByStopWord(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{StopWords: []string{"spam"}},
		SummarizationConfig{Threshold: 500},
		PrioritizationConfig{},
		&StubSummarizer{},
	)

	_, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "This update contains spam content",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.False(t, accepted)
}

func TestProcessor_FilterByExcludedAuthor(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{ExcludedAuthors: []string{"bot-user"}},
		SummarizationConfig{Threshold: 500},
		PrioritizationConfig{},
		&StubSummarizer{},
	)

	_, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "Useful update",
		Author:      "bot-user",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.False(t, accepted)
}

func TestProcessor_FilterByMinLength(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 20},
		SummarizationConfig{Threshold: 500},
		PrioritizationConfig{},
		&StubSummarizer{},
	)

	_, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "short",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.False(t, accepted)
}

func TestProcessor_PassValidUpdate(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{
			StopWords:       []string{"spam"},
			ExcludedAuthors: []string{"bot-user"},
			MinLength:       10,
		},
		SummarizationConfig{Threshold: 500},
		PrioritizationConfig{
			HighKeywords: []string{"critical", "urgent"},
			LowKeywords:  []string{"minor", "docs"},
		},
		&StubSummarizer{},
	)

	update := domain.LinkUpdate{
		ID:          1,
		Description: "Normal update body that should pass",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	}
	processed, accepted, err := p.Process(context.Background(), update)
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Equal(t, update.Description, processed.Description)
	assert.Equal(t, "MEDIUM", processed.Priority)
}

func TestProcessor_SummarizeLongText(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 1},
		SummarizationConfig{Threshold: 20},
		PrioritizationConfig{},
		&StubSummarizer{},
	)

	processed, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "This is a very long update that definitely should be summarized",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Contains(t, processed.Description, "...")
	assert.LessOrEqual(t, len([]rune(processed.Description)), 23)
}

func TestProcessor_KeepShortTextWithoutSummary(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 1},
		SummarizationConfig{Threshold: 100},
		PrioritizationConfig{},
		&StubSummarizer{},
	)

	update := domain.LinkUpdate{
		Description: "Short but valid text",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	}
	processed, accepted, err := p.Process(context.Background(), update)
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Equal(t, update.Description, processed.Description)
}

func TestProcessor_PriorityHighKeyword(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 1},
		SummarizationConfig{Threshold: 100},
		PrioritizationConfig{
			HighKeywords: []string{"critical", "urgent"},
			LowKeywords:  []string{"minor", "docs"},
		},
		&StubSummarizer{},
	)

	processed, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "critical bug fix in auth flow",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Equal(t, "HIGH", processed.Priority)
}

func TestProcessor_PriorityLowKeyword(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 1},
		SummarizationConfig{Threshold: 100},
		PrioritizationConfig{
			HighKeywords: []string{"critical", "urgent"},
			LowKeywords:  []string{"minor", "docs"},
		},
		&StubSummarizer{},
	)

	processed, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "fix typo in docs",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Equal(t, "LOW", processed.Priority)
}

func TestProcessor_PriorityMediumByDefault(t *testing.T) {
	t.Parallel()

	p := NewProcessor(
		FilterConfig{MinLength: 1},
		SummarizationConfig{Threshold: 100},
		PrioritizationConfig{
			HighKeywords: []string{"critical", "urgent"},
			LowKeywords:  []string{"minor", "docs"},
		},
		&StubSummarizer{},
	)

	processed, accepted, err := p.Process(context.Background(), domain.LinkUpdate{
		Description: "regular update without specific keywords",
		Author:      "alice",
		TgChatIDs:   []int64{1},
	})
	require.NoError(t, err)
	assert.True(t, accepted)
	assert.Equal(t, "MEDIUM", processed.Priority)
}

func TestAISummarizer_Success(t *testing.T) {
	t.Parallel()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"summary":"short summary"}`))
	}))
	defer ts.Close()

	s := NewAISummarizer(ts.URL, "token", time.Second)
	summary, err := s.Summarize(context.Background(), "very long text", 100)
	require.NoError(t, err)
	assert.Equal(t, "short summary", summary)
}
