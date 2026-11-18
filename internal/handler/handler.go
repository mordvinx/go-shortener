package handler

import "go.uber.org/zap"

type Shortener interface {
	Shorten(url string) (string, error)
	Resolve(id string) (string, error)
}

type Handler struct {
	Logger    *zap.Logger
	Base      string
	Shortener Shortener
}

func (h *Handler) logger() *zap.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return zap.NewNop()
}
