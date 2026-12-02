package service

import (
	"fmt"
	"sync"

	"github.com/mordvinx/go-shortener/internal/repository"
)

type Repository interface {
	Save(id, url string) error
	SaveBatch([]repository.Link) error
	Get(id string) (string, error)
}

type Shortener struct {
	mu         sync.Mutex
	counter    uint64
	repository Repository
}

func NewShortener(repository Repository, initialCounter uint64) *Shortener {
	return &Shortener{repository: repository, counter: initialCounter}
}

func (s *Shortener) Shorten(url string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := generateID(s.counter)
	if err != nil {
		return "", err
	}
	if err := s.repository.Save(id, url); err != nil {
		return "", fmt.Errorf("save shortened URL: %w", err)
	}
	s.counter++
	return id, nil
}

func (s *Shortener) ShortenBatch(urls []string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	links := make([]repository.Link, len(urls))
	ids := make([]string, len(urls))
	for i, url := range urls {
		id, err := generateID(s.counter + uint64(i))
		if err != nil {
			return nil, err
		}
		links[i] = repository.Link{ID: id, URL: url}
		ids[i] = id
	}
	if err := s.repository.SaveBatch(links); err != nil {
		return nil, fmt.Errorf("save shortened URLs: %w", err)
	}
	s.counter += uint64(len(links))
	return ids, nil
}

func (s *Shortener) Resolve(short string) (string, error) {
	return s.repository.Get(short)
}
