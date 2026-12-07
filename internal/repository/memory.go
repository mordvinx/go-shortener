package repository

import (
	"errors"
	"fmt"
	"sync"
)

var ErrNotFound = errors.New("short ID not found")

var ErrAlreadyExists = errors.New("short ID already exists")

type Memory struct {
	mu    sync.Mutex
	links map[string]Link
}

func NewMemory() *Memory {
	return &Memory{links: make(map[string]Link)}
}

type Link struct {
	ID     string
	URL    string
	UserID string
}

func (m *Memory) Save(link Link) error {
	_, err := m.SaveBatch([]Link{link})
	return err
}

func (m *Memory) SaveBatch(links []Link) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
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

func (m *Memory) Get(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	link, ok := m.links[id]
	if !ok {
		return "", fmt.Errorf("short ID %q: %w", id, ErrNotFound)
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

func (m *Memory) ListByUser(userID string) ([]Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var links []Link
	for _, link := range m.links {
		if link.UserID == userID {
			links = append(links, link)
		}
	}
	return links, nil
}
