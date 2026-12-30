package catalog_test

import (
	"context"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
)

func TestGarageIsExtraAndCatalogCount(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 3)
	s := catalog.NewPostgres(pool)
	ctx := context.Background()
	n, err := s.CatalogCount(ctx)
	if err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES (1, now(), false), (2, now(), true)`); err != nil {
		t.Fatal(err)
	}
	got, err := s.Garage(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("garage = %v, %v", got, err)
	}
	extra := map[int64]bool{}
	for _, c := range got {
		extra[c.ID] = c.IsExtra
	}
	if extra[1] || !extra[2] {
		t.Fatalf("is_extra = %v", extra)
	}
	if n, _ := s.CatalogCount(ctx); n != 3 {
		t.Fatalf("count after learning = %d", n)
	}
}
