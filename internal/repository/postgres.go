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
	// Sprint 3 can apply migration 5 before this branch adds migrations 3 and 4.
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationFiles, goose.WithAllowOutofOrder(true))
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

type DuplicateURL struct {
	ID string
}

func (e *DuplicateURL) Error() string { return "original URL already shortened" }

type linkQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func insertLink(ctx context.Context, db linkQuerier, link Link) (id string, duplicate bool, err error) {
	err = db.QueryRowContext(ctx, `INSERT INTO shortened_urls (short_id, original_url, user_id)
		VALUES ($1, $2, $3) ON CONFLICT (original_url) WHERE canonical DO NOTHING
		RETURNING short_id`, link.ID, link.URL, link.UserID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = db.QueryRowContext(ctx, "SELECT short_id FROM shortened_urls WHERE original_url = $1 AND canonical", link.URL).Scan(&id)
		return id, true, err
	}
	return id, false, err
}

func (p *Postgres) Save(ctx context.Context, link Link) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	existing, duplicate, err := insertLink(ctx, p.db, link)
	if err != nil {
		return err
	}
	if duplicate {
		return &DuplicateURL{ID: existing}
	}
	return nil
}

func (p *Postgres) SaveBatch(ctx context.Context, links []Link) ([]string, error) {
	if len(links) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]string, len(links))
	for i, link := range links {
		id, _, err := insertLink(ctx, tx, link)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func (p *Postgres) Get(ctx context.Context, id string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var url string
	var deleted bool
	err := p.db.QueryRowContext(ctx, "SELECT original_url, is_deleted FROM shortened_urls WHERE short_id = $1", id).Scan(&url, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("short ID %q: %w", id, ErrNotFound)
	}
	if deleted {
		return "", ErrDeleted
	}
	return url, err
}

func (p *Postgres) ListByUser(ctx context.Context, userID string) ([]Link, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := p.db.QueryContext(ctx, "SELECT short_id, original_url FROM shortened_urls WHERE user_id = $1 AND NOT is_deleted ORDER BY sequence", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var links []Link
	for rows.Next() {
		link := Link{UserID: userID}
		if err := rows.Scan(&link.ID, &link.URL); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (p *Postgres) DeleteBatch(userID string, ids []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := p.db.ExecContext(ctx, `UPDATE shortened_urls SET is_deleted = TRUE
		WHERE user_id = $1 AND short_id = ANY($2::text[]) AND NOT is_deleted`, userID, ids)
	return err
}
