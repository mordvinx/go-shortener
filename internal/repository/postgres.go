package repository

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Postgres struct {
	db *sql.DB
}

func NewPostgres(ctx context.Context, db *sql.DB) (*Postgres, uint64, error) {
	migrationFiles, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, 0, fmt.Errorf("load migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationFiles)
	if err != nil {
		return nil, 0, fmt.Errorf("configure migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return nil, 0, fmt.Errorf("apply migrations: %w", err)
	}

	var counter uint64
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(sequence), 0) FROM shortened_urls").Scan(&counter); err != nil {
		return nil, 0, fmt.Errorf("load link counter: %w", err)
	}
	return &Postgres{db: db}, counter, nil
}

const insertLink = "INSERT INTO shortened_urls (short_id, original_url) VALUES ($1, $2)"

func (p *Postgres) Save(id, url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := p.db.ExecContext(ctx, insertLink, id, url)
	return err
}

func (p *Postgres) SaveBatch(links []Link) error {
	if len(links) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, link := range links {
		if _, err := tx.ExecContext(ctx, insertLink, link.ID, link.URL); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (p *Postgres) Get(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var url string
	err := p.db.QueryRowContext(ctx, "SELECT original_url FROM shortened_urls WHERE short_id = $1", id).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("short ID %q: %w", id, ErrNotFound)
	}
	return url, err
}
