package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/mordvinx/go-shortener/internal/middleware"
	"go.uber.org/zap"
)

type batchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}

type batchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

func (h *Handler) ShortenBatch(w http.ResponseWriter, r *http.Request) {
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

	var request []batchRequestItem
	if err := json.Unmarshal(body, &request); err != nil || len(request) == 0 {
		http.Error(w, "Expected a non-empty JSON array", http.StatusBadRequest)
		return
	}
	urls := make([]string, len(request))
	for i, item := range request {
		if len(item.OriginalURL) > maxOriginalURLBytes {
			http.Error(w, originalURLTooLong, http.StatusBadRequest)
			return
		}
		parsed, err := url.Parse(item.OriginalURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
			http.Error(w, "Expected an absolute HTTP or HTTPS URL", http.StatusBadRequest)
			return
		}
		urls[i] = item.OriginalURL
	}

	base, err := url.Parse(h.Base)
	if err != nil {
		h.logger().Error("failed to parse base URL", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	ids, err := h.Shortener.ShortenBatch(r.Context(), urls, userFrom(r).id)
	if err != nil {
		h.logger().Error("failed to shorten URLs", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	response := make([]batchResponseItem, len(request))
	for i, item := range request {
		response[i] = batchResponseItem{CorrelationID: item.CorrelationID, ShortURL: base.JoinPath(ids[i]).String()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.logger().Error("failed to write JSON response", zap.Error(err))
	}
}
