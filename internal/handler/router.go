package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/mordvinx/go-shortener/internal/middleware"
)

func (h *Handler) Router() http.Handler {
	mux := chi.NewRouter()
	mux.Use(middleware.Logging(h.logger()))
	mux.Use(middleware.Gzip(h.logger()))
	mux.Use(userAuthentication(h.AuthKey))

	mux.Post("/", h.Shorten)
	mux.Post("/api/shorten", h.ShortenJSON)
	mux.Post("/api/shorten/batch", h.ShortenBatch)

	mux.Get("/ping", h.Ping)
	mux.Get("/api/user/urls", h.UserURLs)
	mux.Delete("/api/user/urls", h.DeleteUserURLs)
	mux.Get("/{id}", h.Resolve)

	badRequest := func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Invalid request", http.StatusBadRequest)
	}

	mux.NotFound(badRequest)
	mux.MethodNotAllowed(badRequest)

	return mux
}
