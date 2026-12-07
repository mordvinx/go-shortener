package handler

import (
	"context"

	"github.com/mordvinx/go-shortener/internal/repository"
	"go.uber.org/zap"
)

type Shortener interface {
	Shorten(url, userID string) (string, error)
	ShortenBatch(urls []string, userID string) ([]string, error)
	Resolve(id string) (string, error)
	ListByUser(userID string) ([]repository.Link, error)
}

type Handler struct {
	Logger    *zap.Logger
	Base      string
	Shortener Shortener
	PingDB    func(context.Context) error
	AuthKey   []byte
}

func (h *Handler) logger() *zap.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return zap.NewNop()
}
