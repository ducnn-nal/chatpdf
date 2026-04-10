package database

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

var Pool *pgxpool.Pool

func Connect() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL environment variable is required")
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("parse db config: %w", err)
	}

	config.MaxConns = 20
	config.MinConns = 2

	Pool, err = pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}

	if err := Pool.Ping(context.Background()); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	return nil
}

func Migrate(embeddingDims int) error {
	paths := []string{
		"internal/database/migrations/001_init.sql",
		"/app/internal/database/migrations/001_init.sql",
	}

	var sqlBytes []byte
	var err error
	for _, p := range paths {
		sqlBytes, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("read migration: %w", err)
	}

	// Inject the actual embedding dimension at runtime
	sql := strings.ReplaceAll(string(sqlBytes), "EMBEDDING_DIMS_PLACEHOLDER", fmt.Sprintf("%d", embeddingDims))

	ctx := context.Background()
	if _, err = Pool.Exec(ctx, sql); err != nil {
		return err
	}

	// If the chunks table already exists with a different vector dimension,
	// alter the column to match the configured model.
	return syncEmbeddingDims(ctx, embeddingDims)
}

// syncEmbeddingDims alters the embedding column if its dimension doesn't match
// the currently configured model (e.g. switching from OpenAI 1536 to Ollama 768).
func syncEmbeddingDims(ctx context.Context, want int) error {
	var got int
	err := Pool.QueryRow(ctx, `
		SELECT a.atttypmod
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		WHERE c.relname = 'chunks' AND a.attname = 'embedding' AND a.atttypmod > 0
	`).Scan(&got)
	if err != nil {
		// Column doesn't exist yet — nothing to alter
		return nil
	}

	if got == want {
		return nil
	}

	// Drop the ivfflat index (it's tied to the old dimension), then alter the column
	_, err = Pool.Exec(ctx, `
		DROP INDEX IF EXISTS chunks_embedding_idx;
		ALTER TABLE chunks ALTER COLUMN embedding TYPE vector(`+fmt.Sprintf("%d", want)+`);
	`)
	return err
}
