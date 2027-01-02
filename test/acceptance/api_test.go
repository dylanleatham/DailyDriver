package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/dbtest"
	"github.com/dylanleatham/DailyDriver/internal/photos"
	"github.com/dylanleatham/DailyDriver/internal/server"
)

type env struct {
	h     http.Handler
	exec  func(sql string, args ...any)
	count func(sql string, args ...any) int
}

type carJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Brand    string `json:"brand"`
	Year     int    `json:"year_introduced"`
	PhotoURL string `json:"photo_url"`
}

type todayJSON struct {
	State string   `json:"state"`
	Car   *carJSON `json:"car"`
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	h := server.New(server.Config{
		Service: "dailydriver",
		Version: "test",
		Store:   catalog.NewPostgres(pool),
		Photos:  photos.NewDirStore(t.TempDir()),
		WebDir:  t.TempDir(),
	})
	return &env{
		h: h,
		exec: func(sql string, args ...any) {
			t.Helper()
			if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
				t.Fatalf("exec %q: %v", sql, err)
			}
		},
		count: func(sql string, args ...any) int {
			t.Helper()
			var n int
			if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
				t.Fatalf("query %q: %v", sql, err)
			}
			return n
		},
	}
}

func (e *env) seed(n int) []int64 {
	ids := make([]int64, 0, n)
	for i := 1; i <= n; i++ {
		e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
			VALUES ($1, 'Fixture', $2, 'Test data', 2000, 'coupe', $3)`,
			fmt.Sprintf("fixture-%d", i), fmt.Sprintf("Fixture Car %d", i), fmt.Sprintf("fixture-%d-abcdef123456.png", i))
	}
	for i := 1; i <= n; i++ {
		ids = append(ids, int64(e.count(`SELECT id FROM cars WHERE slug=$1`, fmt.Sprintf("fixture-%d", i))))
	}
	return ids
}

func (e *env) do(method, path string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) today(t *testing.T) todayJSON {
	t.Helper()
	rec := e.do("GET", "/api/today", nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/today = %d: %s", rec.Code, rec.Body)
	}
	var td todayJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &td); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return td
}

func (e *env) learn(id int64) *httptest.ResponseRecorder {
	return e.do("POST", "/api/today/learned", map[string]any{"car_id": id})
}

func (e *env) learnedCount() int { return e.count(`SELECT count(*) FROM learned_cars`) }

func TestTodayWaiting(t *testing.T) {
	e := newEnv(t)
	ids := e.seed(3)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`, ids[0])
	rec := e.do("GET", "/api/today", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type %q", ct)
	}
	var td todayJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &td); err != nil {
		t.Fatal(err)
	}
	if td.State != "waiting" || td.Car == nil {
		t.Fatalf("got %+v", td)
	}
	if td.Car.ID != ids[1] && td.Car.ID != ids[2] {
		t.Fatalf("offered learned or unknown car %d", td.Car.ID)
	}
	if td.Car.Name == "" || td.Car.PhotoURL == "" {
		t.Fatalf("incomplete car %+v", td.Car)
	}
}

func TestTodayRandom(t *testing.T) {
	seen := map[int64]bool{}
	for i := 0; i < 50; i++ {
		// Each fresh database is closed when its subtest ends, so the
		// connections of earlier iterations do not pile up until the test does.
		t.Run(fmt.Sprintf("db-%d", i), func(t *testing.T) {
			e := newEnv(t)
			e.seed(3)
			td := e.today(t)
			if td.Car == nil {
				t.Fatal("no car")
			}
			seen[td.Car.ID] = true
		})
		if t.Failed() {
			return
		}
	}
	if len(seen) < 2 {
		t.Fatalf("first car was identical in 50 fresh databases: %v", seen)
	}
}

func TestTodayStable(t *testing.T) {
	e := newEnv(t)
	e.seed(4)
	first := e.today(t)
	if first.State != "waiting" || first.Car == nil {
		t.Fatalf("got %+v", first)
	}
	for i := 0; i < 5; i++ {
		td := e.today(t)
		if td.State != "waiting" || td.Car == nil || td.Car.ID != first.Car.ID {
			t.Fatalf("call %d changed: %+v", i, td)
		}
	}
}

func TestLearnedMarks(t *testing.T) {
	e := newEnv(t)
	e.seed(3)
	first := e.today(t)
	rec := e.learn(first.Car.ID)
	if rec.Code < 200 || rec.Code > 299 {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body)
	}
	var resp todayJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.State != "learned" || resp.Car == nil || resp.Car.ID != first.Car.ID {
		t.Fatalf("response %+v", resp)
	}
	if n := e.count(`SELECT count(*) FROM learned_cars WHERE car_id=$1`, first.Car.ID); n != 1 {
		t.Fatalf("records for car = %d", n)
	}
	if e.learnedCount() != 1 {
		t.Fatalf("total records = %d", e.learnedCount())
	}
	if n := e.count(`SELECT count(*) FROM learned_cars WHERE car_id=$1 AND abs(extract(epoch FROM (now() - learned_at))) < 5`, first.Car.ID); n != 1 {
		t.Fatalf("learned_at not within 5 seconds")
	}
	td := e.today(t)
	if td.State != "learned" {
		t.Fatalf("state %q", td.State)
	}
}

func assertErrBody(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code < 400 || rec.Code > 499 {
		t.Fatalf("status %d, want 4xx: %s", rec.Code, rec.Body)
	}
	var eb struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &eb); err != nil || eb.Error.Code == "" || eb.Error.Message == "" {
		t.Fatalf("bad error body %q (%v)", rec.Body, err)
	}
}

func TestLearnedTwice(t *testing.T) {
	e := newEnv(t)
	e.seed(3)
	first := e.today(t)
	if rec := e.learn(first.Car.ID); rec.Code != 200 {
		t.Fatalf("first POST %d", rec.Code)
	}
	n := e.learnedCount()
	assertErrBody(t, e.learn(first.Car.ID))
	if e.learnedCount() != n {
		t.Fatalf("records changed from %d to %d", n, e.learnedCount())
	}
}

func TestGarageExact(t *testing.T) {
	e := newEnv(t)
	ids := e.seed(4)

	rec := e.do("GET", "/api/garage", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var empty struct {
		Cars []json.RawMessage `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Cars == nil || len(empty.Cars) != 0 {
		t.Fatalf("empty garage body %s", rec.Body)
	}

	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now()), ($2, now())`, ids[0], ids[2])
	rec = e.do("GET", "/api/garage", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var g struct {
		Cars []carJSON `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cars) != 2 {
		t.Fatalf("got %d cars: %s", len(g.Cars), rec.Body)
	}
	got := map[int64]bool{}
	for _, c := range g.Cars {
		got[c.ID] = true
		if c.Name == "" || c.PhotoURL == "" {
			t.Fatalf("incomplete %+v", c)
		}
	}
	if !got[ids[0]] || !got[ids[2]] {
		t.Fatalf("wrong cars %v", got)
	}
}

func TestPhotoURLs(t *testing.T) {
	e := newEnv(t)
	e.seed(3)
	td := e.today(t)
	check := func(u string) {
		if !strings.HasPrefix(u, "/photos/") || strings.Contains(u, "://") || strings.HasPrefix(u, "//") {
			t.Fatalf("bad photo url %q", u)
		}
	}
	check(td.Car.PhotoURL)
	if rec := e.learn(td.Car.ID); rec.Code != 200 {
		t.Fatalf("POST %d", rec.Code)
	}
	rec := e.do("GET", "/api/garage", nil)
	var g struct {
		Cars []carJSON `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cars) != 1 {
		t.Fatalf("garage %s", rec.Body)
	}
	for _, c := range g.Cars {
		check(c.PhotoURL)
	}
}

// AC-19: the Go handlers for today, learned and garage work together.
func TestHandlers(t *testing.T) {
	e := newEnv(t)
	e.seed(2)
	td := e.today(t)
	if rec := e.learn(td.Car.ID); rec.Code != 200 {
		t.Fatalf("learn %d", rec.Code)
	}
	if rec := e.do("GET", "/api/garage", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), td.Car.Name) {
		t.Fatalf("garage %d %s", rec.Code, rec.Body)
	}
}
