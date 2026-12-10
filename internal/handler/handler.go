package handler

import (
	"context"

	"go.uber.org/zap"
)

type Shortener interface {
	Shorten(ctx context.Context, url string) (string, error)
	ShortenBatch(ctx context.Context, urls []string) ([]string, error)
	Resolve(ctx context.Context, id string) (string, error)
}

type Handler struct {
	Logger    *zap.Logger
	Base      string
	Shortener Shortener
	PingDB    func(context.Context) error
}

func (h *Handler) logger() *zap.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return zap.NewNop()
}
