package agent

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"link-tracker/internal/domain"
)

const (
	priorityHigh   = "HIGH"
	priorityMedium = "MEDIUM"
	priorityLow    = "LOW"
)

type FilterConfig struct {
	StopWords       []string
	ExcludedAuthors []string
	MinLength       int
}

type SummarizationConfig struct {
	Threshold int
}

type PrioritizationConfig struct {
	HighKeywords []string
	LowKeywords  []string
}

type Summarizer interface {
	Summarize(ctx context.Context, text string, threshold int) (string, error)
}

type Processor struct {
	stopWords       []string
	excludedAuthors map[string]struct{}
	minLength       int
	threshold       int
	highKeywords    []string
	lowKeywords     []string
	summarizer      Summarizer
}

func NewProcessor(
	filterCfg FilterConfig,
	summaryCfg SummarizationConfig,
	priorityCfg PrioritizationConfig,
	summarizer Summarizer,
) *Processor {
	return &Processor{
		stopWords:       normalizeWordList(filterCfg.StopWords),
		excludedAuthors: normalizeAuthorSet(filterCfg.ExcludedAuthors),
		minLength:       filterCfg.MinLength,
		threshold:       summaryCfg.Threshold,
		highKeywords:    normalizeWordList(priorityCfg.HighKeywords),
		lowKeywords:     normalizeWordList(priorityCfg.LowKeywords),
		summarizer:      summarizer,
	}
}

func (p *Processor) Process(ctx context.Context, update domain.LinkUpdate) (domain.LinkUpdate, bool, error) {
	description := strings.TrimSpace(update.Description)
	author := strings.ToLower(strings.TrimSpace(update.Author))

	if p.minLength > 0 && utf8.RuneCountInString(description) < p.minLength {
		return domain.LinkUpdate{}, false, nil
	}
	if _, excluded := p.excludedAuthors[author]; excluded {
		return domain.LinkUpdate{}, false, nil
	}
	if p.containsStopWord(description) {
		return domain.LinkUpdate{}, false, nil
	}

	processed := update
	if p.threshold > 0 && utf8.RuneCountInString(description) > p.threshold && p.summarizer != nil {
		summary, err := p.summarizer.Summarize(ctx, description, p.threshold)
		if err != nil {
			return domain.LinkUpdate{}, false, fmt.Errorf("summarize update: %w", err)
		}
		processed.Description = summary
	}
	processed.Priority = p.detectPriority(description)
	return processed, true, nil
}

func (p *Processor) containsStopWord(text string) bool {
	lowerText := strings.ToLower(text)
	for _, word := range p.stopWords {
		if strings.Contains(lowerText, word) {
			return true
		}
	}
	return false
}

func normalizeWordList(values []string) []string {
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		word := strings.ToLower(strings.TrimSpace(value))
		if word == "" {
			continue
		}
		normalized = append(normalized, word)
	}
	return normalized
}

func normalizeAuthorSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		author := strings.ToLower(strings.TrimSpace(value))
		if author == "" {
			continue
		}
		result[author] = struct{}{}
	}
	return result
}

func (p *Processor) detectPriority(description string) string {
	lowerText := strings.ToLower(strings.TrimSpace(description))
	for _, keyword := range p.highKeywords {
		if strings.Contains(lowerText, keyword) {
			return priorityHigh
		}
	}
	for _, keyword := range p.lowKeywords {
		if strings.Contains(lowerText, keyword) {
			return priorityLow
		}
	}
	return priorityMedium
}
