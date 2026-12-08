package handler

import (
	"context"
	"net/http"
	"time"

	"go.uber.org/zap"
)

func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	if h.PingDB == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := h.PingDB(ctx); err != nil {
		h.logger().Warn("database ping failed", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}
