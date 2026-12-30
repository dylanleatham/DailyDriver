package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/db"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
)

func TestUpIsIdempotent(t *testing.T) {
	pool := dbtest.New(t) // already migrated once
	ctx := context.Background()

	n, err := db.Up(ctx, pool)
	if err != nil || n != 0 {
		t.Fatalf("second Up = %d, %v; want 0, nil", n, err)
	}
	for _, table := range []string{"cars", "learned_cars", "today_state", "schema_migrations"} {
		var ok bool
		if err := pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&ok); err != nil || !ok {
			t.Errorf("table %s missing (err %v)", table, err)
		}
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM today_state WHERE id = 1 AND car_id IS NULL").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("today_state seed rows = %d, %v; want 1", rows, err)
	}
}

func TestOpenAndUpErrors(t *testing.T) {
	if _, err := db.Open(context.Background(), "postgres://bad host:x/"); err == nil {
		t.Error("Open with a malformed URL returned nil")
	}
	pool, err := db.Open(context.Background(), "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := db.Up(ctx, pool); err == nil {
		t.Error("Up against an unreachable database returned nil")
	}
}
