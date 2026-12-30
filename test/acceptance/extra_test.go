package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

type extraEnv struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    http.Handler
}

type extraResp struct {
	Status int
	Body   []byte
	State  string
	Car    *struct {
		ID int64 `json:"id"`
	}
	IsExtra *bool
	ErrCode string
}

func extraNew(t *testing.T) *extraEnv {
	t.Helper()
	pool := dbtest.New(t)
	h := server.New(server.Config{
		Service: "dailydriver",
		Version: "test",
		Store:   catalog.NewPostgres(pool),
		Photos:  photos.NewDirStore(t.TempDir()),
		WebDir:  t.TempDir(),
	})
	return &extraEnv{t: t, pool: pool, h: h}
}

func (e *extraEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *extraEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return n
}

func (e *extraEnv) seed(n int) []int64 {
	e.t.Helper()
	ids := make([]int64, 0, n)
	for i := 1; i <= n; i++ {
		var id int64
		err := e.pool.QueryRow(context.Background(), `INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
			VALUES ($1, 'Fixture', $2, 'Test data', 2000, 'coupe', $3) RETURNING id`,
			fmt.Sprintf("extra-%d", i), fmt.Sprintf("Extra Car %d", i), fmt.Sprintf("extra-%d-abcdef123456.png", i)).Scan(&id)
		if err != nil {
			e.t.Fatalf("seed: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

// learnDaily marks id as learned daily car and today's car.
func (e *extraEnv) learnDaily(id int64) {
	e.t.Helper()
	e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, now(), false)`, id)
	e.exec(`UPDATE today_state SET car_id=$1, offered_at=now() WHERE id=1`, id)
}

// reset puts the state back to: only id learned (daily), and it is today's car.
func (e *extraEnv) resetTo(id int64) {
	e.t.Helper()
	e.exec(`DELETE FROM learned_cars`)
	e.exec(`UPDATE today_state SET car_id=NULL, offered_at=NULL, is_extra=false WHERE id=1`)
	e.learnDaily(id)
}

func extraParse(status int, body []byte) extraResp {
	r := extraResp{Status: status, Body: body}
	var m struct {
		State string `json:"state"`
		Car   *struct {
			ID int64 `json:"id"`
		} `json:"car"`
		IsExtra *bool `json:"is_extra"`
		Error   *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &m)
	r.State, r.Car, r.IsExtra = m.State, m.Car, m.IsExtra
	if m.Error != nil {
		r.ErrCode = m.Error.Code
	}
	return r
}

func (e *extraEnv) do(method, path string, body any) extraResp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return extraParse(rec.Code, rec.Body.Bytes())
}

func (e *extraEnv) learn(id int64) extraResp {
	return e.do("POST", "/api/today/learned", map[string]any{"car_id": id})
}

func extraWant(t *testing.T, r extraResp, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d; body %s", r.Status, status, r.Body)
	}
}

func extraWantExtra(t *testing.T, r extraResp, want bool) {
	t.Helper()
	if r.IsExtra == nil {
		t.Fatalf("is_extra missing in %s", r.Body)
	}
	if *r.IsExtra != want {
		t.Fatalf("is_extra = %v, want %v; body %s", *r.IsExtra, want, r.Body)
	}
}

func extraIn(id int64, ids ...int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// learnedToday sets up: n cars, first learned via the API as today's car.
func (e *extraEnv) learnedToday(n int) []int64 {
	e.t.Helper()
	ids := e.seed(n)
	today := e.do("GET", "/api/today", nil)
	extraWant(e.t, today, 200)
	extraWant(e.t, e.learn(today.Car.ID), 200)
	return ids
}

func TestExtraAC1PullsUnlearnedCar(t *testing.T) {
	e := extraNew(t)
	ids := e.seed(3)
	today := e.do("GET", "/api/today", nil)
	first := today.Car.ID
	extraWant(t, e.learn(first), 200)
	if g := e.do("GET", "/api/today", nil); g.State != "learned" {
		t.Fatalf("state = %q, want learned", g.State)
	}
	r := e.do("POST", "/api/extra", nil)
	extraWant(t, r, 200)
	if r.State != "waiting" || r.Car == nil {
		t.Fatalf("body = %s", r.Body)
	}
	extraWantExtra(t, r, true)
	if r.Car.ID == first || !extraIn(r.Car.ID, ids...) {
		t.Fatalf("car id %d should be one of the unlearned cars (first=%d, all=%v)", r.Car.ID, first, ids)
	}
	g := e.do("GET", "/api/today", nil)
	extraWant(t, g, 200)
	if g.State != "waiting" || g.Car == nil || g.Car.ID != r.Car.ID {
		t.Fatalf("GET today = %s, want waiting car %d", g.Body, r.Car.ID)
	}
	extraWantExtra(t, g, true)
}

func TestExtraAC2NeverLearned(t *testing.T) {
	e := extraNew(t)
	ids := e.seed(4)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now()), ($2, now()), ($3, now())`, ids[0], ids[1], ids[2])
	e.exec(`UPDATE today_state SET car_id=$1, offered_at=now() WHERE id=1`, ids[1])
	if g := e.do("GET", "/api/today", nil); g.State != "learned" {
		t.Fatalf("state = %q, want learned", g.State)
	}
	r := e.do("POST", "/api/extra", nil)
	extraWant(t, r, 200)
	if r.Car == nil || r.Car.ID != ids[3] {
		t.Fatalf("body = %s, want car %d", r.Body, ids[3])
	}
}

func TestExtraAC3Random(t *testing.T) {
	e := extraNew(t)
	ids := e.seed(3)
	seen := map[int64]bool{}
	for i := 0; i < 40; i++ {
		e.resetTo(ids[0])
		r := e.do("POST", "/api/extra", nil)
		extraWant(t, r, 200)
		if r.Car == nil || r.Car.ID == ids[0] || !extraIn(r.Car.ID, ids...) {
			t.Fatalf("unexpected body %s", r.Body)
		}
		seen[r.Car.ID] = true
	}
	if !seen[ids[1]] || !seen[ids[2]] {
		t.Fatalf("not both unlearned cars seen in 40 draws: %v", seen)
	}
}

func TestExtraAC4Unlimited(t *testing.T) {
	e := extraNew(t)
	ids := e.learnedToday(6)
	_ = ids
	for i := 0; i < 5; i++ {
		r := e.do("POST", "/api/extra", nil)
		extraWant(t, r, 200)
		if r.Car == nil {
			t.Fatalf("no car: %s", r.Body)
		}
		extraWant(t, e.learn(r.Car.ID), 200)
	}
	g := e.do("GET", "/api/garage", nil)
	extraWant(t, g, 200)
	var gj struct {
		Cars []struct {
			ID      int64 `json:"id"`
			IsExtra bool  `json:"is_extra"`
		} `json:"cars"`
	}
	if err := json.Unmarshal(g.Body, &gj); err != nil {
		t.Fatal(err)
	}
	if len(gj.Cars) != 6 {
		t.Fatalf("garage has %d cars, want 6", len(gj.Cars))
	}
	extras := 0
	for _, c := range gj.Cars {
		if c.IsExtra {
			extras++
		}
	}
	if extras != 5 {
		t.Fatalf("extras = %d, want 5", extras)
	}
}

func TestExtraAC5RefusedWhileWaiting(t *testing.T) {
	e := extraNew(t)
	e.seed(4)
	// Daily car waiting.
	d := e.do("GET", "/api/today", nil)
	extraWant(t, d, 200)
	r := e.do("POST", "/api/extra", nil)
	extraWant(t, r, 409)
	if r.ErrCode != "car_waiting" {
		t.Fatalf("code = %q; body %s", r.ErrCode, r.Body)
	}
	g := e.do("GET", "/api/today", nil)
	if g.State != "waiting" || g.Car == nil || g.Car.ID != d.Car.ID {
		t.Fatalf("today changed: %s", g.Body)
	}
	extraWantExtra(t, g, false)

	// Waiting extra.
	extraWant(t, e.learn(d.Car.ID), 200)
	x := e.do("POST", "/api/extra", nil)
	extraWant(t, x, 200)
	r = e.do("POST", "/api/extra", nil)
	extraWant(t, r, 409)
	if r.ErrCode != "car_waiting" {
		t.Fatalf("code = %q; body %s", r.ErrCode, r.Body)
	}
	g = e.do("GET", "/api/today", nil)
	if g.State != "waiting" || g.Car == nil || g.Car.ID != x.Car.ID {
		t.Fatalf("today changed: %s", g.Body)
	}
	extraWantExtra(t, g, true)
}

func TestExtraAC6RefusedBeforeOffer(t *testing.T) {
	e := extraNew(t)
	e.seed(2)
	before := e.count(`SELECT count(*) FROM learned_cars`)
	r := e.do("POST", "/api/extra", nil)
	extraWant(t, r, 409)
	if r.ErrCode != "car_waiting" {
		t.Fatalf("code = %q; body %s", r.ErrCode, r.Body)
	}
	if n := e.count(`SELECT count(*) FROM today_state WHERE id=1 AND car_id IS NULL`); n != 1 {
		t.Fatal("today_state.car_id is no longer NULL")
	}
	if n := e.count(`SELECT count(*) FROM learned_cars`); n != before {
		t.Fatalf("learned_cars rows = %d, want %d", n, before)
	}
}

func TestExtraAC7EmptyWhenAllLearned(t *testing.T) {
	e := extraNew(t)
	ids := e.seed(3)
	for _, id := range ids {
		e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`, id)
	}
	e.exec(`UPDATE today_state SET car_id=$1, offered_at=now() WHERE id=1`, ids[2])
	r := e.do("POST", "/api/extra", nil)
	extraWant(t, r, 200)
	if r.State != "empty" || strings.Contains(string(r.Body), `"car":{`) {
		t.Fatalf("body = %s", r.Body)
	}
	var m map[string]any
	_ = json.Unmarshal(r.Body, &m)
	if v, ok := m["car"]; !ok || v != nil {
		t.Fatalf("car should be null: %s", r.Body)
	}
	extraWantExtra(t, r, false)
	if n := e.count(`SELECT count(*) FROM today_state WHERE id=1 AND car_id=$1 AND is_extra=false`, ids[2]); n != 1 {
		t.Fatal("today_state changed")
	}
	if n := e.count(`SELECT count(*) FROM learned_cars`); n != 3 {
		t.Fatalf("learned_cars rows = %d, want 3", n)
	}
}

func TestExtraAC8LearningRecordsExtra(t *testing.T) {
	e := extraNew(t)
	e.learnedToday(3)
	x := e.do("POST", "/api/extra", nil)
	extraWant(t, x, 200)
	l := e.learn(x.Car.ID)
	extraWant(t, l, 200)
	if l.State != "learned" || l.Car == nil || l.Car.ID != x.Car.ID {
		t.Fatalf("body = %s", l.Body)
	}
	extraWantExtra(t, l, true)
	if n := e.count(`SELECT count(*) FROM learned_cars WHERE car_id=$1 AND is_extra=true AND learned_at > now() - interval '5 seconds' AND learned_at <= now() + interval '5 seconds'`, x.Car.ID); n != 1 {
		t.Fatalf("expected 1 learned extra row for car %d, got %d", x.Car.ID, n)
	}
	if n := e.count(`SELECT count(*) FROM learned_cars WHERE car_id=$1`, x.Car.ID); n != 1 {
		t.Fatalf("rows for car = %d, want 1", n)
	}
}

func TestExtraAC9DailyNotExtra(t *testing.T) {
	e := extraNew(t)
	e.seed(3)
	g := e.do("GET", "/api/today", nil)
	extraWant(t, g, 200)
	extraWantExtra(t, g, false)
	l := e.learn(g.Car.ID)
	extraWant(t, l, 200)
	extraWantExtra(t, l, false)
	if n := e.count(`SELECT count(*) FROM learned_cars WHERE car_id=$1 AND is_extra=false`, g.Car.ID); n != 1 {
		t.Fatalf("learned row not is_extra=false")
	}
}

func TestExtraAC10WaitingExtraSurvivesDay(t *testing.T) {
	e := extraNew(t)
	e.learnedToday(3)
	x := e.do("POST", "/api/extra", nil)
	extraWant(t, x, 200)
	e.exec(`UPDATE today_state SET offered_at = (date_trunc('day', now() AT TIME ZONE 'America/Los_Angeles') - interval '12 hours') AT TIME ZONE 'America/Los_Angeles' WHERE id=1`)
	rows := e.count(`SELECT count(*) FROM learned_cars`)
	g := e.do("GET", "/api/today", nil)
	extraWant(t, g, 200)
	if g.State != "waiting" || g.Car == nil || g.Car.ID != x.Car.ID {
		t.Fatalf("body = %s, want waiting car %d", g.Body, x.Car.ID)
	}
	extraWantExtra(t, g, true)
	if n := e.count(`SELECT count(*) FROM today_state WHERE id=1 AND car_id=$1`, x.Car.ID); n != 1 {
		t.Fatal("today_state.car_id changed")
	}
	if n := e.count(`SELECT count(*) FROM learned_cars`); n != rows {
		t.Fatalf("learned_cars rows = %d, want %d", n, rows)
	}
}

func TestExtraAC11GarageCarriesIsExtra(t *testing.T) {
	e := extraNew(t)
	ids := e.seed(3)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, now() - interval '1 hour', false), ($2, now(), true)`, ids[0], ids[1])
	g := e.do("GET", "/api/garage", nil)
	extraWant(t, g, 200)
	var gj struct {
		Cars []map[string]any `json:"cars"`
	}
	if err := json.Unmarshal(g.Body, &gj); err != nil {
		t.Fatal(err)
	}
	if len(gj.Cars) != 2 {
		t.Fatalf("cars = %d, want 2", len(gj.Cars))
	}
	for _, c := range gj.Cars {
		id := int64(c["id"].(float64))
		v, ok := c["is_extra"].(bool)
		if !ok {
			t.Fatalf("is_extra missing or not boolean: %v", c)
		}
		if want := id == ids[1]; v != want {
			t.Fatalf("car %d is_extra = %v, want %v", id, v, want)
		}
	}
}

func TestExtraAC13Concurrent(t *testing.T) {
	e := extraNew(t)
	e.learnedToday(4)
	srv := httptest.NewServer(e.h)
	defer srv.Close()

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]extraResp, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			resp, err := http.Post(srv.URL+"/api/extra", "application/json", nil)
			if err != nil {
				results[i] = extraResp{Status: -1, Body: []byte(err.Error())}
				return
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			results[i] = extraParse(resp.StatusCode, b)
		}(i)
	}
	time.Sleep(10 * time.Millisecond)
	close(start)
	wg.Wait()

	var okR, conflict []extraResp
	for _, r := range results {
		switch r.Status {
		case 200:
			okR = append(okR, r)
		case 409:
			conflict = append(conflict, r)
		default:
			t.Fatalf("unexpected status %d: %s", r.Status, r.Body)
		}
	}
	if len(okR) != 1 || len(conflict) != 1 {
		t.Fatalf("got %d x 200 and %d x 409, want 1 and 1", len(okR), len(conflict))
	}
	if okR[0].State != "waiting" || okR[0].Car == nil {
		t.Fatalf("body = %s", okR[0].Body)
	}
	extraWantExtra(t, okR[0], true)
	if conflict[0].ErrCode != "car_waiting" {
		t.Fatalf("code = %q", conflict[0].ErrCode)
	}
	g := e.do("GET", "/api/today", nil)
	if g.Car == nil || g.Car.ID != okR[0].Car.ID {
		t.Fatalf("today = %s, want car %d", g.Body, okR[0].Car.ID)
	}
}
