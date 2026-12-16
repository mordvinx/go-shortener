package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/mordvinx/go-shortener/internal/middleware"
	"github.com/mordvinx/go-shortener/internal/service"
	"go.uber.org/zap"
)

type shortenRequest struct {
	URL string `json:"url"`
}

type shortenResponse struct {
	Result string `json:"result"`
}

func (h *Handler) ShortenJSON(w http.ResponseWriter, r *http.Request) {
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
	var request shortenRequest
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if len(request.URL) > maxOriginalURLBytes {
		http.Error(w, originalURLTooLong, http.StatusBadRequest)
		return
	}
	parsed, err := url.Parse(request.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		http.Error(w, "Expected an absolute HTTP or HTTPS URL", http.StatusBadRequest)
		return
	}
	id, err := h.Shortener.Shorten(r.Context(), request.URL, userFrom(r).id)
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(shortenResponse{Result: shortURL}); err != nil {
		h.logger().Error("failed to write JSON response", zap.Error(err))
	}
}
