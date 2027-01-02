package catalog_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

func kcCar(t *testing.T, pool *pgxpool.Pool, slug, brand string, year int) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		 VALUES ($1, $2, $1, 's', $3, 'sedan', $1 || '.png') RETURNING id`, slug, brand, year).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func kcLearn(t *testing.T, pool *pgxpool.Pool, id int64, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, $2, false)", id, at)
	if err != nil {
		t.Fatal(err)
	}
}

// kcWaiting makes id the waiting car with the given stored columns.
func kcWaiting(t *testing.T, pool *pgxpool.Pool, id int64, forID *int64, ids []int64) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"UPDATE today_state SET car_id = $1, offered_at = now(), known_for_car_id = $2, known_car_ids = $3 WHERE id = 1",
		id, forID, ids)
	if err != nil {
		t.Fatal(err)
	}
}

func kcStored(t *testing.T, pool *pgxpool.Pool) (*int64, []int64) {
	t.Helper()
	var forID *int64
	var ids []int64
	err := pool.QueryRow(context.Background(),
		"SELECT known_for_car_id, known_car_ids FROM today_state WHERE id = 1").Scan(&forID, &ids)
	if err != nil {
		t.Fatal(err)
	}
	return forID, ids
}

func kcIDs(td catalog.Today) []int64 {
	out := []int64{}
	for _, k := range td.KnownCars {
		out = append(out, k.ID)
	}
	return out
}

func kcWant(t *testing.T, got, want []int64) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

type kcEnv struct {
	pool *pgxpool.Pool
	s    *catalog.Postgres
	w    int64
	a, b int64
	now  time.Time
}

// newKC has waiting car w (brand X, 2000) and learned a (X, 1990), b (Y, 2000).
func newKC(t *testing.T) kcEnv {
	t.Helper()
	pool := dbtest.New(t)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	e := kcEnv{pool: pool, now: now}
	e.w = kcCar(t, pool, "w", "X", 2000)
	e.a = kcCar(t, pool, "a", "X", 1990)
	e.b = kcCar(t, pool, "b", "Y", 2000)
	kcLearn(t, pool, e.a, now.Add(-72*time.Hour))
	kcLearn(t, pool, e.b, now.Add(-96*time.Hour))
	e.s = catalog.NewPostgres(pool,
		catalog.WithClock(catalog.ClockFunc(func() time.Time { return now })),
		catalog.WithRand(catalog.RandFunc(func(int) int { return 0 })))
	return e
}

func TestKnownStoredMatchNoReRank(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, &e.w, []int64{e.b})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.b}) // ranking would give a, b
	if got.KnownCars[0].Reason == "" {
		t.Fatal("no reason")
	}
}

func TestKnownStoredMismatchReRanks(t *testing.T) {
	e := newKC(t)
	other := e.a
	kcWaiting(t, e.pool, e.w, &other, []int64{e.b})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.a, e.b})
	forID, ids := kcStored(t, e.pool)
	if forID == nil || *forID != e.w {
		t.Fatalf("known_for = %v", forID)
	}
	kcWant(t, ids, []int64{e.a, e.b})
}

func TestKnownStoredNullKnownFor(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, nil, []int64{})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.a, e.b})
	_, ids := kcStored(t, e.pool)
	kcWant(t, ids, []int64{e.a, e.b})
}

func TestKnownStoredEmptySet(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, &e.w, []int64{})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.KnownCars == nil || len(got.KnownCars) != 0 {
		t.Fatalf("got %#v", got.KnownCars)
	}
	_, ids := kcStored(t, e.pool)
	kcWant(t, ids, []int64{})
}

func TestKnownStoredStaleIDDropped(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, &e.w, []int64{e.b, 9999, e.a})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.b, e.a})
}

func TestKnownStoredNewPickStores(t *testing.T) {
	e := newKC(t)
	// a stale set for another car must be ignored on a new pick
	kcWaiting(t, e.pool, e.a, &e.a, []int64{e.b})
	got, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != catalog.StateWaiting || got.Car.ID != e.w {
		t.Fatalf("got %+v", got)
	}
	kcWant(t, kcIDs(got), []int64{e.a, e.b})
	forID, ids := kcStored(t, e.pool)
	if forID == nil || *forID != e.w {
		t.Fatalf("known_for = %v", forID)
	}
	kcWant(t, ids, []int64{e.a, e.b})
}

func TestMarkLearnedKeepsStored(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, &e.w, []int64{e.b})
	got, err := e.s.MarkLearned(context.Background(), e.w)
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.b})
	again, err := e.s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(again), []int64{e.b})
}

func TestMarkLearnedRanksWhenNotStored(t *testing.T) {
	e := newKC(t)
	kcWaiting(t, e.pool, e.w, nil, []int64{})
	got, err := e.s.MarkLearned(context.Background(), e.w)
	if err != nil {
		t.Fatal(err)
	}
	kcWant(t, kcIDs(got), []int64{e.a, e.b})
	forID, ids := kcStored(t, e.pool)
	if forID == nil || *forID != e.w {
		t.Fatalf("known_for = %v", forID)
	}
	kcWant(t, ids, []int64{e.a, e.b})
}
