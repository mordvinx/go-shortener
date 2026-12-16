package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrNotFound = errors.New("short ID not found")

var ErrDeleted = errors.New("short URL deleted")

var ErrAlreadyExists = errors.New("short ID already exists")

type Memory struct {
	mu    sync.Mutex
	links map[string]Link
}

func NewMemory() *Memory {
	return &Memory{links: make(map[string]Link)}
}

type Link struct {
	ID      string
	URL     string
	UserID  string
	Deleted bool
}

func (m *Memory) Save(ctx context.Context, link Link) error {
	_, err := m.SaveBatch(ctx, []Link{link})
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
		m.links[link.ID] = link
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
	link, ok := m.links[id]
	if !ok {
		return "", fmt.Errorf("short ID %q: %w", id, ErrNotFound)
	}
	if link.Deleted {
		return "", ErrDeleted
	}
	return link.URL, nil
}

func (m *Memory) removeBatch(links []Link) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, link := range links {
		delete(m.links, link.ID)
	}
}

func (m *Memory) ListByUser(ctx context.Context, userID string) ([]Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var links []Link
	for _, link := range m.links {
		if link.UserID == userID && !link.Deleted {
			links = append(links, link)
		}
	}
	return links, nil
}

func (m *Memory) DeleteBatch(ctx context.Context, userID string, ids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		link, ok := m.links[id]
		if ok && link.UserID == userID {
			link.Deleted = true
			m.links[id] = link
		}
	}
	return nil
}
