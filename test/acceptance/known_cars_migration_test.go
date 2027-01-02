package acceptance_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/db"
)

func TestKnownCarsMigrationOnEmptyDB(t *testing.T) {
	ctx := context.Background()
	pool := emptyDB(t, ctx)

	n, err := db.Up(ctx, pool)
	if err != nil || n != 2 {
		t.Fatalf("first Up = %d, %v; want 2, nil", n, err)
	}
	n, err = db.Up(ctx, pool)
	if err != nil || n != 0 {
		t.Fatalf("second Up = %d, %v; want 0, nil", n, err)
	}
	checkSchema(t, ctx, pool)
	checkSeed(t, ctx, pool)

	var ids string
	var forNull bool
	if err := pool.QueryRow(ctx, `SELECT known_car_ids::text, known_for_car_id IS NULL FROM today_state`).Scan(&ids, &forNull); err != nil {
		t.Fatal(err)
	}
	if ids != "{}" || !forNull {
		t.Errorf("seed known_car_ids = %q, known_for_car_id null = %v; want {} and true", ids, forNull)
	}
}

func TestKnownCarsMigrationUpgradesV1(t *testing.T) {
	ctx := context.Background()
	pool := emptyDB(t, ctx)

	if _, err := pool.Exec(ctx, `CREATE TABLE schema_migrations (
		version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	sql, err := os.ReadFile("../../internal/db/migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	var w int64
	if err := pool.QueryRow(ctx, `INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ('w','B','W','S',2000,'K','w.png') RETURNING id`).Scan(&w); err != nil {
		t.Fatal(err)
	}
	offered := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `UPDATE today_state SET car_id = $1, offered_at = $2 WHERE id = 1`, w, offered); err != nil {
		t.Fatal(err)
	}

	n, err := db.Up(ctx, pool)
	if err != nil || n != 1 {
		t.Fatalf("Up = %d, %v; want 1, nil", n, err)
	}

	var carID int64
	var off time.Time
	var ids string
	var forNull bool
	if err := pool.QueryRow(ctx, `SELECT car_id, offered_at, known_car_ids::text, known_for_car_id IS NULL
		FROM today_state`).Scan(&carID, &off, &ids, &forNull); err != nil {
		t.Fatal(err)
	}
	if carID != w || !off.Equal(offered) {
		t.Errorf("today_state car_id = %d offered_at = %v; want %d, %v", carID, off, w, offered)
	}
	if ids != "{}" || !forNull {
		t.Errorf("known_car_ids = %q, known_for_car_id null = %v; want {} and true", ids, forNull)
	}
	checkSchema(t, ctx, pool)
}
