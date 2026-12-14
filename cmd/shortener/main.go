package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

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

	h := handler.Handler{Logger: logger, Base: cfg.Shortener.BaseURL, AuthKey: []byte(cfg.AuthKey)}
	var store service.Repository
	var counter uint64

	switch {
	case cfg.Storage.DatabaseDSN != "":
		db, err := sql.Open("pgx", cfg.Storage.DatabaseDSN)
		if err != nil {
			logger.Fatal("configure database", zap.Error(err))
		}
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		postgres, next, err := repository.NewPostgres(ctx, db)
		cancel()
		if err != nil {
			logger.Fatal("initialize database storage", zap.Error(err))
		}
		store, counter = postgres, next
		h.PingDB = db.PingContext
	case cfg.Storage.FilePath != "":
		file, err := repository.NewFile(cfg.Storage.FilePath)
		if err != nil {
			logger.Fatal("open storage", zap.Error(err))
		}
		store, counter = file, file.NextCounter()
	default:
		store = repository.NewMemory()
	}

	shortener := service.NewShortener(store, counter)
	h.Shortener = shortener
	deletions := make(chan handler.Deletion, cfg.DeleteQueueSize)
	h.Deletions = deletions
	deletionTicker := time.NewTicker(50 * time.Millisecond)
	defer deletionTicker.Stop()
	go runDeletions(deletions, deletionTicker.C, 128, func(deletion handler.Deletion) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := shortener.DeleteBatch(ctx, deletion.UserID, deletion.IDs); err != nil {
			logger.Error("delete user URLs", zap.Error(err))
		}
	})
	if err := http.ListenAndServe(cfg.Server.Address, h.Router()); err != nil {
		logger.Fatal("serve HTTP", zap.Error(err))
	}
}
