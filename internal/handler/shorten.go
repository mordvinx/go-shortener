package handler

import (
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/mordvinx/go-shortener/internal/middleware"
	"github.com/mordvinx/go-shortener/internal/service"
	"go.uber.org/zap"
)

const maxOriginalURLBytes = 2048
const originalURLTooLong = "URL must be at most 2048 bytes"

func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, middleware.MaxBodyBytes))

	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
			return
		}
		h.logger().Error("failed to read request body", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	if len(body) == 0 {
		http.Error(w, "URL not provided", http.StatusBadRequest)
		return
	}
	if len(body) > maxOriginalURLBytes {
		http.Error(w, originalURLTooLong, http.StatusBadRequest)
		return
	}

	parsed, err := url.Parse(string(body))
	if err != nil {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		http.Error(w, "Expected an absolute HTTP or HTTPS URL", http.StatusBadRequest)
		return
	}

	id, err := h.Shortener.Shorten(r.Context(), string(body), userFrom(r).id)

	status := http.StatusCreated
	var duplicate *service.DuplicateURL
	if errors.As(err, &duplicate) {
		status = http.StatusConflict
		id = duplicate.ID
	} else if err != nil {
		h.logger().Error("failed to shorten URL", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	shortURL, err := url.JoinPath(h.Base, id)
	if err != nil {
		h.logger().Error("failed to build short URL", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(status)

	io.WriteString(w, shortURL)
}
