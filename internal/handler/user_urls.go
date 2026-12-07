package handler

import (
	"encoding/json"
	"net/http"
	"net/url"

	"go.uber.org/zap"
)

type userURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func (h *Handler) UserURLs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := userFrom(r)
	if user.id == "" || user.invalidCookie {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	links, err := h.Shortener.ListByUser(user.id)
	if err != nil {
		h.logger().Info("failed to list user URLs", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	base, err := url.Parse(h.Base)
	if err != nil {
		h.logger().Info("failed to build short URL", zap.Error(err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	result := make([]userURL, 0, len(links))
	for _, link := range links {
		result = append(result, userURL{ShortURL: base.JoinPath(link.ID).String(), OriginalURL: link.URL})
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		h.logger().Info("failed to write user URLs", zap.Error(err))
	}
}
