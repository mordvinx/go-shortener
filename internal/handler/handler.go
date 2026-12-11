package handler

import (
	"context"

	"github.com/mordvinx/go-shortener/internal/repository"
	"go.uber.org/zap"
)

type Shortener interface {
	Shorten(ctx context.Context, url, userID string) (string, error)
	ShortenBatch(ctx context.Context, urls []string, userID string) ([]string, error)
	Resolve(ctx context.Context, id string) (string, error)
	ListByUser(ctx context.Context, userID string) ([]repository.Link, error)
}

type Handler struct {
	Logger    *zap.Logger
	Base      string
	Shortener Shortener
	PingDB    func(context.Context) error
	AuthKey   []byte
	Deletions chan<- Deletion
}

func (h *Handler) logger() *zap.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return zap.NewNop()
}
