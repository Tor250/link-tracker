package repository

import (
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

func (r *InMemoryLinkRepo) Add(link domain.Link) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.links[link.URL] {
		if r.links[link.URL][i].ChatID == link.ChatID {
			r.links[link.URL][i].Tags = link.Tags
			if !link.UpdatedAt.IsZero() {
				r.links[link.URL][i].UpdatedAt = link.UpdatedAt
			}
			return nil
		}
	}
	r.links[link.URL] = append(r.links[link.URL], link)
	return nil
}

func (r *InMemoryLinkRepo) Remove(chatID int64, url string) error {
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

func (r *InMemoryLinkRepo) List(chatID int64, tag *string) ([]domain.Link, error) {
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
			result = append(result, l)
		}
	}
	return result, nil
}

func (r *InMemoryLinkRepo) FindByURL(url string) ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if links, ok := r.links[url]; ok {
		return links, nil
	}
	return nil, errors.New("not found")
}

func (r *InMemoryLinkRepo) ListAll() ([]domain.Link, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.Link
	for _, links := range r.links {
		result = append(result, links...)
	}
	return result, nil
}
