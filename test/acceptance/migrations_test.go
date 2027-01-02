package acceptance_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dylanleatham/DailyDriver/internal/db"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
)

type col struct {
	typ      string
	nullable bool
}

// ADR-1: every table and column.
var wantSchema = map[string]map[string]col{
	"cars": {
		"id": {"bigint", false}, "slug": {"text", false}, "brand": {"text", false},
		"name": {"text", false}, "summary": {"text", false},
		"year_introduced": {"integer", false}, "kind": {"text", false},
		"in_production": {"boolean", false}, "new_price_usd": {"integer", true},
		"price_as_of": {"date", true}, "price_source_url": {"text", true},
		"photo_key": {"text", false}, "photo_source_url": {"text", true},
		"photo_credit": {"text", true}, "photo_license": {"text", true},
		"fact_sources": {"jsonb", false}, "created_at": {"timestamp with time zone", false},
		"updated_at": {"timestamp with time zone", false},
	},
	"learned_cars": {
		"car_id": {"bigint", false}, "learned_at": {"timestamp with time zone", false},
		"is_extra": {"boolean", false},
	},
	"today_state": {
		"id": {"smallint", false}, "car_id": {"bigint", true},
		"offered_at":    {"timestamp with time zone", true},
		"known_car_ids": {"ARRAY", false}, "known_for_car_id": {"bigint", true},
	},
	"schema_migrations": {
		"version": {"integer", false}, "applied_at": {"timestamp with time zone", false},
	},
}

func checkSchema(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT table_name, column_name, data_type, is_nullable
		FROM information_schema.columns WHERE table_schema = current_schema()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]map[string]col{}
	for rows.Next() {
		var tb, cn, dt, nl string
		if err := rows.Scan(&tb, &cn, &dt, &nl); err != nil {
			t.Fatal(err)
		}
		if got[tb] == nil {
			got[tb] = map[string]col{}
		}
		got[tb][cn] = col{dt, nl == "YES"}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for tb, cols := range wantSchema {
		g, ok := got[tb]
		if !ok {
			t.Errorf("table %s missing", tb)
			continue
		}
		for cn, want := range cols {
			if gc, ok := g[cn]; !ok {
				t.Errorf("%s.%s missing", tb, cn)
			} else if gc != want {
				t.Errorf("%s.%s = %+v, want %+v", tb, cn, gc, want)
			}
		}
		for cn := range g {
			if _, ok := cols[cn]; !ok {
				t.Errorf("%s.%s is not in ADR-1", tb, cn)
			}
		}
	}
	for tb := range got {
		if _, ok := wantSchema[tb]; !ok {
			t.Errorf("table %s is not in ADR-1", tb)
		}
	}
}

func checkSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM today_state`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("today_state rows = %d, err %v; want 1", n, err)
	}
	var id int
	var carNull, offNull bool
	if err := pool.QueryRow(ctx, `SELECT id, car_id IS NULL, offered_at IS NULL FROM today_state`).Scan(&id, &carNull, &offNull); err != nil {
		t.Fatal(err)
	}
	if id != 1 || !carNull || !offNull {
		t.Errorf("today_state seed = id %d carNull %v offNull %v", id, carNull, offNull)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cars`).Scan(&n); err != nil || n != 0 {
		t.Errorf("cars rows = %d, err %v; want 0", n, err)
	}
}

// emptyDB creates a database with no migrations applied.
func emptyDB(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	admin, err := pgxpool.New(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	name := "dd_acc_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		admin.Close()
	})
	return pool
}

func TestMigrationsCreateSchemaAndSecondRunAppliesZero(t *testing.T) {
	ctx := context.Background()
	pool := emptyDB(t, ctx)

	n, err := db.Up(ctx, pool)
	if err != nil {
		t.Fatalf("first Up: %v", err)
	}
	if n < 1 {
		t.Errorf("first Up applied %d, want >= 1", n)
	}
	checkSchema(t, ctx, pool)
	checkSeed(t, ctx, pool)

	n, err = db.Up(ctx, pool)
	if err != nil {
		t.Fatalf("second Up: %v", err)
	}
	if n != 0 {
		t.Errorf("second Up applied %d, want 0", n)
	}
	checkSchema(t, ctx, pool)
	checkSeed(t, ctx, pool)
}

func TestMigratedTestDatabaseHasSchemaAndUpIsIdempotent(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	checkSchema(t, ctx, pool)
	checkSeed(t, ctx, pool)
	n, err := db.Up(ctx, pool)
	if err != nil || n != 0 {
		t.Errorf("Up on migrated db = %d, %v; want 0, nil", n, err)
	}
}

func TestSchemaConstraints(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)

	if _, err := pool.Exec(ctx, `INSERT INTO today_state (id) VALUES (2)`); err == nil {
		t.Error("today_state accepted id=2")
	}
	ins := `INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ($1,'B','N','S',2000,'K','p.png')`
	if _, err := pool.Exec(ctx, ins, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, ins, "a"); err == nil {
		t.Error("duplicate slug accepted")
	}
	var id int64
	var inProd bool
	var facts string
	if err := pool.QueryRow(ctx, `SELECT id, in_production, fact_sources::text FROM cars WHERE slug='a'`).Scan(&id, &inProd, &facts); err != nil {
		t.Fatal(err)
	}
	if inProd || facts != "[]" {
		t.Errorf("defaults: in_production=%v fact_sources=%s", inProd, facts)
	}
	lc := `INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`
	if _, err := pool.Exec(ctx, lc, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, lc, id); err == nil {
		t.Error("second learning record for one car accepted")
	}
	if _, err := pool.Exec(ctx, lc, id+1000); err == nil {
		t.Error("learned_cars accepted unknown car")
	}
}
