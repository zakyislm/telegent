package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"

	"telegent/migrations"
)

// DB wraps *sql.DB and supports both remote Turso (libSQL) and local pure-Go SQLite.
type DB struct {
	*sql.DB
	Driver string
}

// OpenDB opens Turso when tursoURL is provided; otherwise opens a local SQLite database
// at sqlitePath (or ":memory:" for tests).
func OpenDB(tursoURL, tursoAuthToken, sqlitePath string) (*DB, error) {
	if tursoURL != "" {
		dsn := tursoURL
		if tursoAuthToken != "" {
			sep := "?"
			if strings.Contains(dsn, "?") {
				sep = "&"
			}
			dsn = fmt.Sprintf("%s%sauthToken=%s", dsn, sep, tursoAuthToken)
		}
		sqlDB, err := sql.Open("libsql", dsn)
		if err != nil {
			return nil, fmt.Errorf("store: open turso: %w", err)
		}
		return &DB{DB: sqlDB, Driver: "libsql"}, nil
	}

	if sqlitePath == "" {
		sqlitePath = "./data/telegent.db"
	}
	if sqlitePath != ":memory:" && !strings.HasPrefix(sqlitePath, "file:") {
		if err := os.MkdirAll(filepath.Dir(sqlitePath), 0o755); err != nil {
			return nil, fmt.Errorf("store: create sqlite dir: %w", err)
		}
	}

	dsn := sqlitePath
	if sqlitePath != ":memory:" && !strings.Contains(sqlitePath, "?") {
		dsn = sqlitePath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	}

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	// SQLite handles concurrent writers best with a single open connection in local mode.
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("store: enable foreign_keys: %w", err)
	}

	return &DB{DB: sqlDB, Driver: "sqlite"}, nil
}

// Ping verifies database connectivity.
func (db *DB) Ping(ctx context.Context) error {
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("store: ping (%s): %w", db.Driver, err)
	}
	return nil
}

// Migrate applies all embedded SQL migrations in lexicographical order, tracking applied
// versions in schema_migrations so migrations are idempotent.
func (db *DB) Migrate(ctx context.Context) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("store: create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("store: read embedded migrations: %w", err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		var exists int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", name).Scan(&exists); err != nil {
			return fmt.Errorf("store: check migration %s: %w", name, err)
		}
		if exists > 0 {
			continue
		}

		raw, err := migrations.Files.ReadFile(name)
		if err != nil {
			return fmt.Errorf("store: read migration %s: %w", name, err)
		}

		for _, stmt := range splitSQLStatements(string(raw)) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				// Tolerate duplicate column error on re-migrated legacy databases.
				if strings.Contains(strings.ToLower(err.Error()), "duplicate column name") {
					continue
				}
				return fmt.Errorf("store: apply migration %s failed on statement %q: %w", name, stmt, err)
			}
		}

		if _, err := db.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (?)", name); err != nil {
			return fmt.Errorf("store: record migration %s: %w", name, err)
		}
		log.Printf("applied migration: %s", name)
	}

	return nil
}

func splitSQLStatements(sqlText string) []string {
	var stmts []string
	var cur strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		cur.WriteString(line)
		cur.WriteByte('\n')
		if strings.HasSuffix(trimmed, ";") {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}
