package turso

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

type DB struct {
	*sql.DB
}

func Open(url, authToken string) (*DB, error) {
	dsn := fmt.Sprintf("%s?authToken=%s", url, authToken)
	db, err := sql.Open("libsql", dsn)
	if err != nil {
		return nil, fmt.Errorf("turso: open: %w", err)
	}
	return &DB{db}, nil
}

func (db *DB) Ping(ctx context.Context) error {
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("turso: ping: %w", err)
	}
	return nil
}
