package main

import (
	"database/sql"
	"log"
	"net/http"

	_ "github.com/jackc/pgx/v5/stdlib"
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

	if cfg.Storage.DatabaseDSN != "" {
		db, err := sql.Open("pgx", cfg.Storage.DatabaseDSN)
		if err != nil {
			logger.Fatal("configure database", zap.Error(err))
		}
		defer db.Close()
		h.PingDB = db.PingContext
	}

	if err := http.ListenAndServe(cfg.Server.Address, h.Router()); err != nil {
		logger.Fatal("serve HTTP", zap.Error(err))
	}
}
