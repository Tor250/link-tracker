package repository

import (
	"context"
	"errors"
	"link-tracker/internal/domain"
	"sync"
)

type InMemoryLinkRepo struct {
	mu    sync.RWMutex
	links map[string][]domain.Link
}

func NewInMemoryLinkRepo() *InMemoryLinkRepo {
	return &InMemoryLinkRepo{
		links: make(map[string][]domain.Link),
	}
}

func (r *InMemoryLinkRepo) Add(_ context.Context, link domain.Link) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	storedLink := cloneLink(link)
	for i := range r.links[link.URL] {
		if r.links[link.URL][i].ChatID == link.ChatID {
			r.links[link.URL][i].Tags = storedLink.Tags
			if !storedLink.UpdatedAt.IsZero() {
				r.links[link.URL][i].UpdatedAt = storedLink.UpdatedAt
			}
			return nil
		}
	}
	r.links[link.URL] = append(r.links[link.URL], storedLink)
	return nil
}

func (r *InMemoryLinkRepo) Update(_ context.Context, link domain.Link) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	storedLink := cloneLink(link)
	links, ok := r.links[link.URL]
	if !ok {
		r.links[link.URL] = []domain.Link{storedLink}
		return nil
	}
	for i := range links {
		if links[i].ChatID == link.ChatID {
			links[i] = storedLink
			r.links[link.URL] = links
			return nil
		}
	}
	r.links[link.URL] = append(links, storedLink)
	return nil
}

func (r *InMemoryLinkRepo) Remove(_ context.Context, chatID int64, url string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	links, ok := r.links[url]
	if !ok {
		return errors.New("link not found")
	}
	for i, l := range links {
		if l.ChatID == chatID {
			r.links[url] = append(links[:i], links[i+1:]...)
			if len(r.links[url]) == 0 {
				delete(r.links, url)
			}
			return nil
		}
	}
	return errors.New("link not found for chat")
}

func (r *InMemoryLinkRepo) List(_ context.Context, chatID int64, tag *string) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.Link
	for _, links := range r.links {
		for _, l := range links {
			if l.ChatID != chatID {
				continue
			}
			if tag != nil {
				hasTag := false
				for _, t := range l.Tags {
					if t == *tag {
						hasTag = true
						break
					}
				}
				if !hasTag {
					continue
				}
			}
			result = append(result, cloneLink(l))
		}
	}
	return result, nil
}

func (r *InMemoryLinkRepo) FindByURL(_ context.Context, url string) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if links, ok := r.links[url]; ok {
		copied := make([]domain.Link, 0, len(links))
		for _, link := range links {
			copied = append(copied, cloneLink(link))
		}
		return copied, nil
	}
	return nil, errors.New("not found")
}

func (r *InMemoryLinkRepo) ListAll(_ context.Context) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.Link
	for _, links := range r.links {
		for _, link := range links {
			result = append(result, cloneLink(link))
		}
	}
	return result, nil
}

func cloneLink(link domain.Link) domain.Link {
	cloned := link
	if len(link.Tags) > 0 {
		cloned.Tags = append([]string(nil), link.Tags...)
	}
	return cloned
}
