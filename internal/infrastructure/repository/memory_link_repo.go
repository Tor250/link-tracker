package repository

import (
	"context"
	"errors"
	"sort"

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
			return domain.ErrLinkAlreadyTracked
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
	return filterLinks(r.links, chatID, tag, 0, 0), nil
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

func (r *InMemoryLinkRepo) ListPage(_ context.Context, limit, offset int) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return filterLinks(r.links, 0, nil, limit, offset), nil
}

func (r *InMemoryLinkRepo) ListAll(_ context.Context) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return filterLinks(r.links, 0, nil, 0, 0), nil
}

func cloneLink(link domain.Link) domain.Link {
	cloned := link
	if len(link.Tags) > 0 {
		cloned.Tags = append([]string(nil), link.Tags...)
	}
	return cloned
}

func filterLinks(source map[string][]domain.Link, chatID int64, tag *string, limit, offset int) []domain.Link {
	flat := make([]domain.Link, 0)
	for _, links := range source {
		for _, l := range links {
			if chatID != 0 && l.ChatID != chatID {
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
			flat = append(flat, cloneLink(l))
		}
	}

	sort.SliceStable(flat, func(i, j int) bool {
		if flat[i].URL == flat[j].URL {
			return flat[i].ChatID < flat[j].ChatID
		}
		return flat[i].URL < flat[j].URL
	})

	if offset > len(flat) {
		return nil
	}
	flat = flat[offset:]
	if limit > 0 && limit < len(flat) {
		flat = flat[:limit]
	}
	return append([]domain.Link(nil), flat...)
}
