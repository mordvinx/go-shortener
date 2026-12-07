package service

import (
	"fmt"
	"sync"

	"github.com/mordvinx/go-shortener/internal/repository"
)

type Repository interface {
	Save(repository.Link) error
	SaveBatch([]repository.Link) ([]string, error)
	Get(id string) (string, error)
	ListByUser(userID string) ([]repository.Link, error)
}

type Shortener struct {
	mu         sync.Mutex
	counter    uint64
	repository Repository
}

func NewShortener(repository Repository, initialCounter uint64) *Shortener {
	return &Shortener{repository: repository, counter: initialCounter}
}

func (s *Shortener) Shorten(url, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := generateID(s.counter)
	if err != nil {
		return "", err
	}
	if err := s.repository.Save(repository.Link{ID: id, URL: url, UserID: userID}); err != nil {
		return "", fmt.Errorf("save shortened URL: %w", err)
	}
	s.counter++
	return id, nil
}

func (s *Shortener) ShortenBatch(urls []string, userID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	links := make([]repository.Link, len(urls))
	for i, url := range urls {
		id, err := generateID(s.counter + uint64(i))
		if err != nil {
			return nil, err
		}
		links[i] = repository.Link{ID: id, URL: url, UserID: userID}
	}
	ids, err := s.repository.SaveBatch(links)
	if err != nil {
		return nil, fmt.Errorf("save shortened URLs: %w", err)
	}
	s.counter += uint64(len(links))
	return ids, nil
}

func (s *Shortener) Resolve(short string) (string, error) {
	return s.repository.Get(short)
}

func (s *Shortener) ListByUser(userID string) ([]repository.Link, error) {
	return s.repository.ListByUser(userID)
}
