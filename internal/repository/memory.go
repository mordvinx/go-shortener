package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrNotFound = errors.New("short ID not found")

var ErrAlreadyExists = errors.New("short ID already exists")

type Memory struct {
	mu    sync.Mutex
	links map[string]string
}

func NewMemory() *Memory {
	return &Memory{links: make(map[string]string)}
}

type Link struct {
	ID  string
	URL string
}

func (m *Memory) Save(ctx context.Context, id, url string) error {
	_, err := m.SaveBatch(ctx, []Link{{ID: id, URL: url}})
	return err
}

func (m *Memory) SaveBatch(ctx context.Context, links []Link) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(links))
	for _, link := range links {
		if _, exists := m.links[link.ID]; exists || seen[link.ID] {
			return nil, fmt.Errorf("save short ID %q: %w", link.ID, ErrAlreadyExists)
		}
		seen[link.ID] = true
	}
	ids := make([]string, len(links))
	for i, link := range links {
		m.links[link.ID] = link.URL
		ids[i] = link.ID
	}
	return ids, nil
}

func (m *Memory) Get(ctx context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	url, ok := m.links[id]
	if !ok {
		return "", fmt.Errorf("short ID %q: %w", id, ErrNotFound)
	}
	return url, nil
}

func (m *Memory) removeBatch(links []Link) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, link := range links {
		delete(m.links, link.ID)
	}
}
