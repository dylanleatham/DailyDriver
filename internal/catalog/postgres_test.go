package catalog_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

func seed(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		_, err := pool.Exec(context.Background(),
			`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
			 VALUES ($1, 'B', $2, 's', 2000, 'k', $3)`,
			"car-"+string(rune('a'+i)), "Car "+string(rune('a'+i)), "car-"+string(rune('a'+i))+".png")
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestTodayEmpty(t *testing.T) {
	s := catalog.NewPostgres(dbtest.New(t))
	got, err := s.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != catalog.StateEmpty || got.Car != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestTodayStable(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 5)
	s := catalog.NewPostgres(pool)
	ctx := context.Background()
	first, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first.State != catalog.StateWaiting || first.Car == nil {
		t.Fatalf("got %+v", first)
	}
	for i := 0; i < 5; i++ {
		again, err := s.Today(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if again.State != catalog.StateWaiting || again.Car.ID != first.Car.ID {
			t.Fatalf("changed: %+v vs %+v", again, first)
		}
	}
}

func TestMarkLearnedFlow(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 3)
	s := catalog.NewPostgres(pool)
	ctx := context.Background()

	if _, err := s.MarkLearned(ctx, 1); !errors.Is(err, catalog.ErrNoWaitingCar) {
		t.Fatalf("before offer: %v", err)
	}
	today, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wrong := today.Car.ID + 1000
	if _, err := s.MarkLearned(ctx, wrong); !errors.Is(err, catalog.ErrNotWaitingCar) {
		t.Fatalf("wrong car: %v", err)
	}
	got, err := s.MarkLearned(ctx, today.Car.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != catalog.StateLearned || got.Car.ID != today.Car.ID {
		t.Fatalf("got %+v", got)
	}
	if _, err := s.MarkLearned(ctx, today.Car.ID); !errors.Is(err, catalog.ErrNoWaitingCar) {
		t.Fatalf("second: %v", err)
	}
	after, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.State != catalog.StateLearned || after.Car.ID != today.Car.ID {
		t.Fatalf("after: %+v", after)
	}
	var n int
	var isExtra bool
	if err := pool.QueryRow(ctx, "SELECT count(*), bool_or(is_extra) FROM learned_cars").Scan(&n, &isExtra); err != nil {
		t.Fatal(err)
	}
	if n != 1 || isExtra {
		t.Fatalf("rows=%d extra=%v", n, isExtra)
	}
}

func TestMarkLearnedConcurrent(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 3)
	s := catalog.NewPostgres(pool)
	ctx := context.Background()
	today, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.MarkLearned(ctx, today.Car.ID)
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, catalog.ErrNoWaitingCar):
		default:
			t.Fatalf("unexpected: %v", e)
		}
	}
	if ok != 1 {
		t.Fatalf("successes = %d", ok)
	}
}

func TestGarageOrder(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 2)
	s := catalog.NewPostgres(pool)
	ctx := context.Background()
	g, err := s.Garage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g == nil || len(g) != 0 {
		t.Fatalf("empty garage = %#v", g)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learned_cars (car_id, learned_at) VALUES
		(1, '2026-01-01T00:00:00Z'), (2, '2026-01-02T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	g, err = s.Garage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(g) != 2 || g[0].ID != 2 || g[1].ID != 1 || g[0].Name != "Car b" || g[0].PhotoKey != "car-b.png" {
		t.Fatalf("garage = %+v", g)
	}
}

func TestTodayAllLearnedIsEmpty(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 1)
	if _, err := pool.Exec(context.Background(), "INSERT INTO learned_cars (car_id, learned_at) VALUES (1, now())"); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.NewPostgres(pool).Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != catalog.StateEmpty {
		t.Fatalf("got %+v", got)
	}
}

func learnToday(t *testing.T, s *catalog.Postgres) catalog.Today {
	t.Helper()
	ctx := context.Background()
	today, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.MarkLearned(ctx, today.Car.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPullExtraBranches(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	seed(t, pool, 3)
	s := catalog.NewPostgres(pool)

	if _, err := s.PullExtra(ctx); !errors.Is(err, catalog.ErrCarWaiting) {
		t.Fatalf("before offer: %v", err)
	}
	daily, err := s.Today(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if daily.IsExtra {
		t.Fatal("daily car is extra")
	}
	if _, err := s.PullExtra(ctx); !errors.Is(err, catalog.ErrCarWaiting) {
		t.Fatalf("daily waiting: %v", err)
	}
	if _, err := s.MarkLearned(ctx, daily.Car.ID); err != nil {
		t.Fatal(err)
	}
	extra, err := s.PullExtra(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if extra.State != catalog.StateWaiting || !extra.IsExtra || extra.Car == nil || extra.Car.ID == daily.Car.ID {
		t.Fatalf("extra = %+v", extra)
	}
	if again, err := s.Today(ctx); err != nil || again.Car.ID != extra.Car.ID || !again.IsExtra || again.State != catalog.StateWaiting {
		t.Fatalf("today after extra = %+v, %v", again, err)
	}
	// An old offered_at must not make Today replace a waiting extra (AC-10).
	exec(t, pool, "UPDATE today_state SET offered_at = now() - interval '3 days'")
	if again, err := s.Today(ctx); err != nil || again.Car.ID != extra.Car.ID {
		t.Fatalf("today next day = %+v, %v", again, err)
	}
	if _, err := s.PullExtra(ctx); !errors.Is(err, catalog.ErrCarWaiting) {
		t.Fatalf("extra waiting: %v", err)
	}
	learned, err := s.MarkLearned(ctx, extra.Car.ID)
	if err != nil {
		t.Fatal(err)
	}
	if learned.State != catalog.StateLearned || !learned.IsExtra {
		t.Fatalf("learned = %+v", learned)
	}
	g, err := s.Garage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(g) != 2 || !g[0].IsExtra || g[1].IsExtra {
		t.Fatalf("garage = %+v", g)
	}
	// Last car, then none left.
	last, err := s.PullExtra(ctx)
	if err != nil || !last.IsExtra {
		t.Fatalf("last = %+v, %v", last, err)
	}
	if _, err := s.MarkLearned(ctx, last.Car.ID); err != nil {
		t.Fatal(err)
	}
	empty, err := s.PullExtra(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if empty.State != catalog.StateEmpty || empty.Car != nil || empty.IsExtra {
		t.Fatalf("empty = %+v", empty)
	}
	var carID int64
	if err := pool.QueryRow(ctx, "SELECT car_id FROM today_state").Scan(&carID); err != nil || carID != last.Car.ID {
		t.Fatalf("state changed: %d %v", carID, err)
	}
}

func TestPullExtraRandom(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	seed(t, pool, 3)
	s := catalog.NewPostgres(pool)
	learnToday(t, s)
	seen := map[int64]bool{}
	for i := 0; i < 40; i++ {
		got, err := s.PullExtra(ctx)
		if err != nil {
			t.Fatal(err)
		}
		seen[got.Car.ID] = true
		exec(t, pool, "UPDATE today_state SET car_id = (SELECT car_id FROM learned_cars LIMIT 1), is_extra = false")
	}
	if len(seen) != 2 {
		t.Fatalf("seen %v, want both unlearned cars", seen)
	}
}

func TestPullExtraConcurrent(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	seed(t, pool, 4)
	s := catalog.NewPostgres(pool)
	learnToday(t, s)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.PullExtra(ctx)
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, catalog.ErrCarWaiting):
		default:
			t.Fatalf("unexpected: %v", e)
		}
	}
	if ok != 1 {
		t.Fatalf("successes = %d", ok)
	}
}

func TestPullExtraErrors(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		break_ string
	}{
		{"lock", "ALTER TABLE today_state RENAME TO ts_gone"},
		{"learned check", "ALTER TABLE learned_cars RENAME TO lc_gone"},
		{"update", "ALTER TABLE today_state ADD CONSTRAINT never CHECK (is_extra = false)"},
		{"car", "ALTER TABLE cars RENAME COLUMN photo_key TO pk_gone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := dbtest.New(t)
			seed(t, pool, 2)
			s := catalog.NewPostgres(pool)
			learnToday(t, s)
			exec(t, pool, tc.break_)
			_, err := s.PullExtra(ctx)
			if err == nil || errors.Is(err, catalog.ErrCarWaiting) {
				t.Fatalf("want a database error, got %v", err)
			}
		})
	}
	t.Run("pick", func(t *testing.T) {
		pool := dbtest.New(t)
		seed(t, pool, 2)
		s := catalog.NewPostgres(pool)
		learnToday(t, s)
		exec(t, pool, "ALTER TABLE cars RENAME TO cars_gone")
		if _, err := s.PullExtra(ctx); err == nil || errors.Is(err, catalog.ErrCarWaiting) {
			t.Fatalf("got %v", err)
		}
	})
}

// exec runs DDL that breaks the schema so a store call hits a database error.
func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

func TestStoreErrors(t *testing.T) {
	ctx := context.Background()
	today := func(s *catalog.Postgres) error { _, err := s.Today(ctx); return err }
	mark := func(s *catalog.Postgres) error { _, err := s.MarkLearned(ctx, 1); return err }
	garage := func(s *catalog.Postgres) error { _, err := s.Garage(ctx); return err }

	cases := []struct {
		name    string
		offered bool // call Today first so a car waits (car 1 is the only car)
		break_  string
		call    func(*catalog.Postgres) error
	}{
		{"today lock", false, "ALTER TABLE today_state RENAME TO ts_gone", today},
		{"today pick", false, "ALTER TABLE learned_cars RENAME TO lc_gone", today},
		{"today update", false, "ALTER TABLE today_state ADD CONSTRAINT never CHECK (car_id IS NULL)", today},
		{"today car", true, "ALTER TABLE cars RENAME COLUMN photo_key TO pk_gone", today},
		{"today learned", true, "ALTER TABLE learned_cars RENAME TO lc_gone", today},
		{"mark lock", false, "ALTER TABLE today_state RENAME TO ts_gone", mark},
		{"mark learned check", true, "ALTER TABLE learned_cars RENAME TO lc_gone", mark},
		{"mark insert", true, "ALTER TABLE learned_cars ADD CONSTRAINT never CHECK (false)", mark},
		{"mark car", true, "ALTER TABLE cars RENAME COLUMN photo_key TO pk_gone", mark},
		{"garage query", false, "ALTER TABLE learned_cars RENAME TO lc_gone", garage},
		{"garage scan", false, "ALTER TABLE learned_cars ALTER COLUMN learned_at TYPE text USING learned_at::text", garage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := dbtest.New(t)
			seed(t, pool, 1)
			s := catalog.NewPostgres(pool)
			if tc.offered {
				if err := today(s); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "garage scan" {
				exec(t, pool, "INSERT INTO learned_cars (car_id, learned_at) VALUES (1, now())")
			}
			exec(t, pool, tc.break_)
			err := tc.call(s)
			if err == nil {
				t.Fatal("want an error")
			}
			if errors.Is(err, catalog.ErrNoWaitingCar) || errors.Is(err, catalog.ErrNotWaitingCar) {
				t.Fatalf("got a domain error, want a database error: %v", err)
			}
		})
	}
}
