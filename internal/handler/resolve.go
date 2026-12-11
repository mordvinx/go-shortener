package handler

import (
	"errors"
	"net/http"

	"github.com/mordvinx/go-shortener/internal/repository"
	"go.uber.org/zap"
)

func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	short := r.PathValue("id")

	url, err := h.Shortener.Resolve(r.Context(), short)

	if err != nil {
		switch {
		case errors.Is(err, repository.ErrDeleted):
			w.WriteHeader(http.StatusGone)
		case errors.Is(err, repository.ErrNotFound):
			http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		default:
			h.logger().Error("resolve URL", zap.Error(err))
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}
		return
	}

	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}
