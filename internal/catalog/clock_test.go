package catalog_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
)

func TestLoadZone(t *testing.T) {
	loc, err := catalog.LoadZone(catalog.Zone)
	if err != nil || loc.String() != catalog.Zone {
		t.Fatalf("loc=%v err=%v", loc, err)
	}
	if _, err := catalog.LoadZone("Mars/Olympus"); err == nil || !strings.Contains(err.Error(), "Mars/Olympus") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewRandInRange(t *testing.T) {
	r := catalog.NewRand()
	for i := 0; i < 100; i++ {
		if v := r.IntN(3); v < 0 || v >= 3 {
			t.Fatalf("out of range: %d", v)
		}
	}
}

func TestPacificDayRules(t *testing.T) {
	pool := dbtest.New(t)
	seed(t, pool, 4)
	ctx := context.Background()
	now := time.Date(2026, 3, 8, 7, 59, 0, 0, time.UTC) // 23:59 PST, day before DST starts
	pick := 2
	calls := 0
	s := catalog.NewPostgres(pool,
		catalog.WithClock(catalog.ClockFunc(func() time.Time { return now })),
		catalog.WithRand(catalog.RandFunc(func(n int) int { calls++; return pick })))

	first, err := s.Today(ctx)
	if err != nil || first.Car.ID != 3 || calls != 1 {
		t.Fatalf("first=%+v err=%v calls=%d", first, err, calls)
	}
	// Missed days: still the same waiting car, no new pick.
	now = now.AddDate(0, 0, 5)
	again, _ := s.Today(ctx)
	if again.State != catalog.StateWaiting || again.Car.ID != 3 || calls != 1 {
		t.Fatalf("again=%+v calls=%d", again, calls)
	}
	// Learn it; later the same Pacific day it stays learned.
	if _, err := s.MarkLearned(ctx, 3); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	same, _ := s.Today(ctx)
	if same.State != catalog.StateLearned || calls != 1 {
		t.Fatalf("same=%+v calls=%d", same, calls)
	}
	// Next Pacific midnight a new car is picked from the unlearned ones.
	y, m, d := now.In(mustLA(t)).Date()
	now = time.Date(y, m, d+1, 0, 1, 0, 0, mustLA(t))
	pick = 0
	next, err := s.Today(ctx)
	if err != nil || next.State != catalog.StateWaiting || next.Car.ID != 1 || calls != 2 {
		t.Fatalf("next=%+v err=%v calls=%d", next, err, calls)
	}
}

func mustLA(t *testing.T) *time.Location {
	t.Helper()
	loc, err := catalog.LoadZone(catalog.Zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
