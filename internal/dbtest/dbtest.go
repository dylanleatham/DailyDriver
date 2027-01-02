// Package dbtest gives each test a fresh, migrated, throwaway database.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxTestConns caps each test pool. Packages run in parallel against one
// server with a small max_connections, so a test must not hold many.
const maxTestConns = 4

// New creates a database named dd_test_<random>, applies the migrations and
// returns a pool on it. The database is dropped when the test ends. The
// test is skipped when TEST_DATABASE_URL is unset.
//
// Only the test pool stays open during the test: the admin connection is
// used for CREATE DATABASE and, in cleanup, for DROP DATABASE, and is closed
// straight after each use.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	name := "dd_test_" + hex.EncodeToString(randomBytes())
	if err := adminExec(ctx, base, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, _ := url.Parse(base) // db.Open parsed it already
	u.Path = "/" + name
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	cfg.MaxConns = maxTestConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = adminExec(context.Background(), base, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	if _, err := db.Up(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

// adminExec runs one statement on a short-lived connection to the server
// named by base and closes it again.
func adminExec(ctx context.Context, base, stmt string) error {
	admin, err := db.Open(ctx, base)
	if err != nil {
		return fmt.Errorf("open admin pool: %w", err)
	}
	defer admin.Close()
	_, err = admin.Exec(ctx, stmt)
	return err
}

func randomBytes() []byte {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never fails
	return b
}
