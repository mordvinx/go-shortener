package service

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/mordvinx/go-shortener/internal/repository"
)

type Repository interface {
	Save(context.Context, repository.Link) error
	SaveBatch(context.Context, []repository.Link) ([]string, error)
	Get(ctx context.Context, id string) (string, error)
	ListByUser(ctx context.Context, userID string) ([]repository.Link, error)
	DeleteBatch(ctx context.Context, userID string, ids []string) error
}

type DuplicateURL struct {
	ID string
}

func (e *DuplicateURL) Error() string { return "original URL already shortened" }

type Shortener struct {
	mu         sync.Mutex
	counter    uint64
	repository Repository
}

func NewShortener(repository Repository, initialCounter uint64) *Shortener {
	return &Shortener{repository: repository, counter: initialCounter}
}

func (s *Shortener) Shorten(ctx context.Context, url, userID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := generateID(s.counter)
	if err != nil {
		return "", err
	}
	if err := s.repository.Save(ctx, repository.Link{ID: id, URL: url, UserID: userID}); err != nil {
		var duplicate *repository.DuplicateURL
		if errors.As(err, &duplicate) {
			return "", &DuplicateURL{ID: duplicate.ID}
		}
		return "", fmt.Errorf("save shortened URL: %w", err)
	}
	s.counter++
	return id, nil
}

func (s *Shortener) ShortenBatch(ctx context.Context, urls []string, userID string) ([]string, error) {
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
	ids, err := s.repository.SaveBatch(ctx, links)
	if err != nil {
		return nil, fmt.Errorf("save shortened URLs: %w", err)
	}
	s.counter += uint64(len(links))
	return ids, nil
}

func (s *Shortener) Resolve(ctx context.Context, short string) (string, error) {
	return s.repository.Get(ctx, short)
}

func (s *Shortener) ListByUser(ctx context.Context, userID string) ([]repository.Link, error) {
	return s.repository.ListByUser(ctx, userID)
}

func (s *Shortener) DeleteBatch(ctx context.Context, userID string, ids []string) error {
	return s.repository.DeleteBatch(ctx, userID, ids)
}
