package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
)

func TestCarDetail(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 4)
	ctx := context.Background()
	// Learning order: 3, then 1 and 2 tied on time (id breaks the tie). Car 4 is unlearned.
	if _, err := pool.Exec(ctx, `INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES
		(3, '2026-01-01T00:00:00Z', false),
		(1, '2026-01-02T00:00:00Z', true),
		(2, '2026-01-02T00:00:00Z', false)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE cars SET in_production = false, new_price_usd = 1234,
		price_as_of = '2026-03-04', price_source_url = 'http://p', fact_sources = '["a","b"]',
		photo_credit = 'me' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	s := catalog.NewPostgres(pool)

	d, err := s.CarDetail(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Number != 2 || d.OlderID == nil || *d.OlderID != 3 || d.NewerID == nil || *d.NewerID != 2 || !d.IsExtra {
		t.Fatalf("detail = %+v", d)
	}
	if d.NewPriceUSD == nil || *d.NewPriceUSD != 1234 || d.PriceAsOf == nil || d.PriceAsOf.Format("2006-01-02") != "2026-03-04" {
		t.Fatalf("price not as stored: %+v", d)
	}
	if len(d.FactSources) != 2 || d.PhotoCredit == nil || *d.PhotoCredit != "me" || d.PhotoLicense != nil {
		t.Fatalf("detail = %+v", d)
	}

	first, err := s.CarDetail(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if first.Number != 1 || first.OlderID != nil || first.NewerID == nil || *first.NewerID != 1 {
		t.Fatalf("first = %+v", first)
	}
	if first.FactSources == nil || len(first.FactSources) != 0 {
		t.Fatalf("fact sources = %#v", first.FactSources)
	}
	last, err := s.CarDetail(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if last.Number != 3 || last.NewerID != nil || last.OlderID == nil || *last.OlderID != 1 {
		t.Fatalf("last = %+v", last)
	}

	for _, id := range []int64{4, 99, 0, -1} {
		if _, err := s.CarDetail(ctx, id); !errors.Is(err, catalog.ErrCarNotFound) {
			t.Fatalf("id %d: err = %v", id, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM learned_cars`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("writes: %d %v", n, err)
	}
}

func TestCarDetailErrors(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 2)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO learned_cars (car_id, learned_at) VALUES (1, now()), (2, now())`); err != nil {
		t.Fatal(err)
	}
	// Fact sources that are not a list of strings cannot be decoded.
	if _, err := pool.Exec(ctx, `UPDATE cars SET fact_sources = '{"a":1}' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	s := catalog.NewPostgres(pool)
	if _, err := s.CarDetail(ctx, 1); err == nil || errors.Is(err, catalog.ErrCarNotFound) {
		t.Fatalf("bad fact sources: err = %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.CarDetail(cancelled, 2); err == nil || errors.Is(err, catalog.ErrCarNotFound) {
		t.Fatalf("cancelled: err = %v", err)
	}
}
