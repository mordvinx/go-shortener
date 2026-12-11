package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/mordvinx/go-shortener/internal/middleware"
)

type Deletion struct {
	UserID string
	IDs    []string
}

func (h *Handler) DeleteUserURLs(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	if user.id == "" || user.invalidCookie {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, middleware.MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	var ids []string
	if err := json.Unmarshal(body, &ids); err != nil || len(ids) == 0 {
		http.Error(w, "Expected a non-empty JSON array of short IDs", http.StatusBadRequest)
		return
	}
	for _, id := range ids {
		if id == "" {
			http.Error(w, "Short IDs must not be empty", http.StatusBadRequest)
			return
		}
	}
	if h.Deletions == nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}

	select {
	case h.Deletions <- Deletion{UserID: user.id, IDs: ids}:
		w.WriteHeader(http.StatusAccepted)
	case <-r.Context().Done():
	}
}
