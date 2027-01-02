package acceptance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
	"github.com/dylanleatham/DailyDriver/internal/photos"
	"github.com/dylanleatham/DailyDriver/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
)

type trEnv struct {
	t     *testing.T
	pool  *pgxpool.Pool
	store *catalog.Postgres

	mu   sync.Mutex
	now  time.Time
	pick func(n int) int
	asks []int
}

func trTime(s string) time.Time {
	tm, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return tm
}

// trNewEnv makes a database with cars 1..cars and a store with fake clock and rand.
func trNewEnv(t *testing.T, cars int) *trEnv {
	t.Helper()
	pool := dbtest.New(t)
	loc, err := catalog.LoadZone(catalog.Zone)
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	e := &trEnv{t: t, pool: pool, pick: func(int) int { return 0 }}
	for i := 1; i <= cars; i++ {
		e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
			VALUES ($1, 'GM', $2, 's', 2000, 'car', $3)`,
			fmt.Sprintf("car-%d", i), fmt.Sprintf("Car %d", i), fmt.Sprintf("car-%d-aaaaaaaaaaaa.jpg", i))
	}
	e.store = catalog.NewPostgres(pool,
		catalog.WithClock(catalog.ClockFunc(func() time.Time {
			e.mu.Lock()
			defer e.mu.Unlock()
			return e.now
		})),
		catalog.WithRand(catalog.RandFunc(func(n int) int {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.asks = append(e.asks, n)
			return e.pick(n)
		})),
		catalog.WithLocation(loc),
	)
	return e
}

func (e *trEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *trEnv) offered(carID int64, at string) {
	e.t.Helper()
	e.exec(`UPDATE today_state SET car_id = $1, offered_at = $2 WHERE id = 1`, carID, trTime(at))
}

func (e *trEnv) learned(carID int64, at string) {
	e.t.Helper()
	e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, $2, false)`, carID, trTime(at))
}

func (e *trEnv) today(at string) catalog.Today {
	e.t.Helper()
	e.mu.Lock()
	e.now = trTime(at)
	e.mu.Unlock()
	td, err := e.store.Today(context.Background())
	if err != nil {
		e.t.Fatalf("Today at %s: %v", at, err)
	}
	return td
}

func (e *trEnv) asked() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]int(nil), e.asks...)
}

func (e *trEnv) wantAsked(want ...int) {
	e.t.Helper()
	got := e.asked()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		e.t.Fatalf("random asked %v, want %v", got, want)
	}
}

func trWant(t *testing.T, got catalog.Today, state catalog.State, id int64) {
	t.Helper()
	if got.State != state || got.Car == nil || got.Car.ID != id {
		t.Fatalf("got %+v, want state %s car %d", got, state, id)
	}
}

func trWantOther(t *testing.T, got catalog.Today, state catalog.State, notID int64) {
	t.Helper()
	if got.State != state || got.Car == nil || got.Car.ID == notID {
		t.Fatalf("got %+v, want state %s and a car other than %d", got, state, notID)
	}
}

func TestTodayPicksWithInjectedRand(t *testing.T) { // AC-1
	e := trNewEnv(t, 3)
	e.pick = func(int) int { return 2 }
	trWant(t, e.today("2026-03-02T08:00:00-08:00"), catalog.StateWaiting, 3)
	e.wantAsked(3)
}

func TestTodayNeverOffersLearned(t *testing.T) { // AC-2
	e := trNewEnv(t, 5)
	e.offered(5, "2026-03-01T09:00:00-08:00")
	for _, id := range []int64{1, 2, 4, 5} {
		e.learned(id, "2026-03-01T10:00:00-08:00")
	}
	trWant(t, e.today("2026-03-02T08:00:00-08:00"), catalog.StateWaiting, 3)
	e.wantAsked(1)
}

func TestTodaySameCarAllDay(t *testing.T) { // AC-3
	e := trNewEnv(t, 4)
	e.offered(2, "2026-03-02T08:00:00-08:00")
	for _, at := range []string{"2026-03-02T08:00:01-08:00", "2026-03-02T15:00:00-08:00", "2026-03-02T23:59:59-08:00"} {
		trWant(t, e.today(at), catalog.StateWaiting, 2)
	}
	e.wantAsked()
}

func TestTodayMissedDaysKeepWaitingCar(t *testing.T) { // AC-4
	e := trNewEnv(t, 4)
	e.offered(2, "2026-03-02T09:00:00-08:00")
	trWant(t, e.today("2026-03-09T10:00:00-07:00"), catalog.StateWaiting, 2)
	e.wantAsked()
	var id int64
	var off time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT car_id, offered_at FROM today_state WHERE id = 1`).Scan(&id, &off); err != nil {
		t.Fatal(err)
	}
	if id != 2 || !off.Equal(trTime("2026-03-02T09:00:00-08:00")) {
		t.Fatalf("today_state = (%d, %s), want car 2 offered 2026-03-02T09:00:00-08:00", id, off)
	}
}

func TestTodayDayRules(t *testing.T) { // AC-5 to AC-9
	type call struct {
		at      string
		state   catalog.State
		id      int64 // exact car id when non-zero
		notID   int64 // car must differ from this when non-zero
		askedN  []int // random asks expected after this call (cumulative)
		offered string
	}
	cases := []struct {
		name    string
		cars    int
		offered int64
		offAt   string
		learned int64
		learnAt string
		pick    int
		calls   []call
	}{
		{
			name: "AC5_learned_rest_of_day", cars: 4, offered: 2, offAt: "2026-03-02T08:00:00-08:00",
			learned: 2, learnAt: "2026-03-02T10:00:00-08:00",
			calls: []call{{at: "2026-03-02T23:59:59-08:00", state: catalog.StateLearned, id: 2}},
		},
		{
			name: "AC6_midnight_picks_new", cars: 3, offered: 2, offAt: "2026-03-02T08:00:00-08:00",
			learned: 2, learnAt: "2026-03-02T23:59:59-08:00", pick: 1,
			calls: []call{{at: "2026-03-03T00:00:00-08:00", state: catalog.StateWaiting, id: 3, askedN: []int{2}, offered: "2026-03-03T00:00:00-08:00"}},
		},
		{
			name: "AC7_pacific_not_utc", cars: 4, offered: 2, offAt: "2026-03-02T08:00:00-08:00",
			learned: 2, learnAt: "2026-03-02T16:30:00-08:00",
			calls: []call{
				{at: "2026-03-02T23:00:00-08:00", state: catalog.StateLearned, id: 2},
				{at: "2026-03-03T00:00:00-08:00", state: catalog.StateWaiting, notID: 2, askedN: []int{3}},
			},
		},
		{
			name: "AC8_spring_forward", cars: 4, offered: 2, offAt: "2026-03-07T08:00:00-08:00",
			learned: 2, learnAt: "2026-03-07T23:30:00-08:00",
			calls: []call{{at: "2026-03-08T00:00:00-08:00", state: catalog.StateWaiting, notID: 2, askedN: []int{3}}},
		},
		{
			name: "AC8_fall_back", cars: 4, offered: 2, offAt: "2026-10-31T08:00:00-07:00",
			learned: 2, learnAt: "2026-11-01T00:30:00-07:00",
			calls: []call{
				{at: "2026-11-01T23:30:00-08:00", state: catalog.StateLearned, id: 2},
				{at: "2026-11-02T00:00:00-08:00", state: catalog.StateWaiting, notID: 2, askedN: []int{3}},
			},
		},
		{
			name: "AC9_waited_then_learned", cars: 4, offered: 2, offAt: "2026-03-02T09:00:00-08:00",
			learned: 2, learnAt: "2026-03-05T10:00:00-08:00",
			calls: []call{
				{at: "2026-03-05T20:00:00-08:00", state: catalog.StateLearned, id: 2},
				{at: "2026-03-06T00:00:00-08:00", state: catalog.StateWaiting, notID: 2, askedN: []int{3}},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := trNewEnv(t, c.cars)
			e.pick = func(int) int { return c.pick }
			e.offered(c.offered, c.offAt)
			e.learned(c.learned, c.learnAt)
			for _, cl := range c.calls {
				got := e.today(cl.at)
				if cl.id != 0 {
					trWant(t, got, cl.state, cl.id)
				} else {
					trWantOther(t, got, cl.state, cl.notID)
				}
				e.wantAsked(cl.askedN...)
				if cl.offered != "" {
					var off time.Time
					if err := e.pool.QueryRow(context.Background(), `SELECT offered_at FROM today_state WHERE id = 1`).Scan(&off); err != nil {
						t.Fatal(err)
					}
					if !off.Equal(trTime(cl.offered)) {
						t.Fatalf("offered_at = %s, want %s", off, cl.offered)
					}
				}
			}
		})
	}
}

func TestMarkLearnedUsesClock(t *testing.T) { // AC-10
	e := trNewEnv(t, 3)
	e.offered(2, "2026-03-02T09:00:00-08:00")
	e.mu.Lock()
	e.now = trTime("2026-03-02T21:15:00-08:00")
	e.mu.Unlock()
	got, err := e.store.MarkLearned(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	trWant(t, got, catalog.StateLearned, 2)
	var at time.Time
	var extra bool
	if err := e.pool.QueryRow(context.Background(), `SELECT learned_at, is_extra FROM learned_cars WHERE car_id = 2`).Scan(&at, &extra); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(trTime("2026-03-03T05:15:00Z")) || extra {
		t.Fatalf("learned_at = %s is_extra = %v, want 2026-03-03T05:15:00Z false", at.UTC(), extra)
	}
}

func TestTodayEmptyWhenAllLearned(t *testing.T) { // AC-11
	e := trNewEnv(t, 3)
	e.offered(3, "2026-03-01T09:00:00-08:00")
	for _, id := range []int64{1, 2, 3} {
		e.learned(id, "2026-03-01T10:00:00-08:00")
	}
	got := e.today("2026-03-02T08:00:00-08:00")
	if got.State != catalog.StateEmpty || got.Car != nil {
		t.Fatalf("got %+v, want empty with no car", got)
	}
	e.wantAsked()

	h := server.New(server.Config{
		Service: "dailydriver", Version: "test",
		Store: e.store, Photos: photos.NewDirStore(t.TempDir()), WebDir: t.TempDir(),
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/today", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(rec.Body.String())), &body); err != nil {
		t.Fatal(err)
	}
	if body["state"] != "empty" || body["car"] != nil || len(body) != 3 {
		t.Fatalf("body = %s, want keys state, car and known_cars", rec.Body)
	}
	kc, ok := body["known_cars"].([]any)
	if !ok || kc == nil || len(kc) != 0 {
		t.Fatalf("known_cars = %#v, want empty non-nil array; body %s", body["known_cars"], rec.Body)
	}
	e.wantAsked()
}

func TestTodayConcurrentCallsAgree(t *testing.T) { // AC-12
	e := trNewEnv(t, 11)
	e.offered(1, "2026-03-01T09:00:00-08:00")
	e.learned(1, "2026-03-01T10:00:00-08:00")
	e.pick = func(n int) int { return 4 }
	e.mu.Lock()
	e.now = trTime("2026-03-02T08:00:00-08:00")
	e.mu.Unlock()

	const workers = 20
	res := make([]catalog.Today, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res[i], errs[i] = e.store.Today(context.Background())
		}()
	}
	close(start)
	wg.Wait()
	for i := range res {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
		if res[i].State != catalog.StateWaiting || res[i].Car == nil || res[i].Car.ID != res[0].Car.ID {
			t.Fatalf("call %d = %+v, call 0 = %+v", i, res[i], res[0])
		}
	}
	e.wantAsked(10)
}
