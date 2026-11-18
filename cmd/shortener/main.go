package main

import (
	"log"
	"net/http"

	"go.uber.org/zap"

	"github.com/mordvinx/go-shortener/internal/config"
	"github.com/mordvinx/go-shortener/internal/handler"
	"github.com/mordvinx/go-shortener/internal/repository"
	"github.com/mordvinx/go-shortener/internal/service"
)

func main() {
	logger, err := zap.NewDevelopment()
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = logger.Sync() }()

	cfg := config.GetConfig()

	store, err := repository.NewFile(cfg.Storage.FilePath)
	if err != nil {
		logger.Fatal("open storage", zap.Error(err))
	}

	h := handler.Handler{
		Logger:    logger,
		Base:      cfg.Shortener.BaseURL,
		Shortener: service.NewShortener(store, store.NextCounter()),
	}

	if err := http.ListenAndServe(cfg.Server.Address, h.Router()); err != nil {
		logger.Fatal("serve HTTP", zap.Error(err))
	}
}
