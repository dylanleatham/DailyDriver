package acceptance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/photos"
	"github.com/dylanleatham/DailyDriver/internal/server"
)

type kcsEnv struct {
	*trEnv
	h http.Handler
}

var kcsSeq int

func kcsNew(t *testing.T) *kcsEnv {
	t.Helper()
	e := trNewEnv(t, 0)
	h := server.New(server.Config{
		Service: "dailydriver", Version: "test",
		Store: e.store, Photos: photos.NewDirStore(t.TempDir()), WebDir: t.TempDir(),
	})
	return &kcsEnv{trEnv: e, h: h}
}

func (e *kcsEnv) at(s string) {
	e.mu.Lock()
	e.now = trTime(s)
	e.mu.Unlock()
}

// car inserts a car, learned at the given RFC 3339 time when non-empty.
func (e *kcsEnv) car(brand, kind string, year int, learnedAt string) int64 {
	e.t.Helper()
	kcsSeq++
	slug := fmt.Sprintf("kcs-%d", kcsSeq)
	var id int64
	err := e.pool.QueryRow(context.Background(), `INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ($1,$2,$3,'s',$4,$5,$6) RETURNING id`, slug, brand, "Name "+slug, year, kind, slug+"-aaaaaaaaaaaa.jpg").Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	if learnedAt != "" {
		e.learned(id, learnedAt)
	}
	return id
}

func (e *kcsEnv) call(method, path string, body any) (int, kcToday) {
	e.t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	var out kcToday
	if rec.Code != 200 {
		return rec.Code, out
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out.Raw); err != nil {
		e.t.Error(err)
		return rec.Code, out
	}
	var td todayJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &td); err != nil {
		e.t.Error(err)
	}
	out.State, out.Car = td.State, td.Car
	if err := json.Unmarshal(out.Raw["known_cars"], &out.Known); err != nil || string(out.Raw["known_cars"]) == "null" {
		e.t.Errorf("bad known_cars in %s", rec.Body)
	}
	return rec.Code, out
}

func (e *kcsEnv) get() kcToday {
	e.t.Helper()
	code, td := e.call("GET", "/api/today", nil)
	if code != 200 {
		e.t.Fatalf("GET /api/today = %d", code)
	}
	return td
}

func (e *kcsEnv) post(id int64) kcToday {
	e.t.Helper()
	code, td := e.call("POST", "/api/today/learned", map[string]any{"car_id": id})
	if code != 200 {
		e.t.Fatalf("POST learned = %d", code)
	}
	return td
}

// stored reads known_for_car_id (0 when NULL) and known_car_ids.
func (e *kcsEnv) stored() (int64, []int64) {
	e.t.Helper()
	var f *int64
	var ids []int64
	if err := e.pool.QueryRow(context.Background(),
		`SELECT known_for_car_id, known_car_ids FROM today_state WHERE id = 1`).Scan(&f, &ids); err != nil {
		e.t.Fatal(err)
	}
	if ids == nil {
		ids = []int64{}
	}
	if f == nil {
		return 0, ids
	}
	return *f, ids
}

func (e *kcsEnv) wantStored(forID int64, ids []int64) {
	e.t.Helper()
	f, got := e.stored()
	if f != forID || !reflect.DeepEqual(got, ids) {
		e.t.Fatalf("today_state known_for=%d ids=%v, want %d %v", f, got, forID, ids)
	}
}

func kcsReasons(items []kcItem) []string {
	r := []string{}
	for _, i := range items {
		r = append(r, i.Reason)
	}
	return r
}

func kcsWant(t *testing.T, td kcToday, state string, car int64, ids []int64) {
	t.Helper()
	if td.State != state || td.Car == nil || td.Car.ID != car || !reflect.DeepEqual(kcIDs(td.Known), ids) {
		t.Fatalf("got state %s car %v known %v, want %s %d %v", td.State, td.Car, kcIDs(td.Known), state, car, ids)
	}
}

// kcsWaiting makes W (Pontiac coupe 1980) waiting with a stored set of two
// learned cars of other brands, returning W, the set and its reasons.
func kcsWaiting(e *kcsEnv) (int64, kcToday) {
	e.at("2026-12-20T18:00:00Z")
	e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	e.car("Buick", "sedan", 1990, "2026-12-02T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	e.offered(w, "2026-12-20T18:00:00Z")
	td := e.get()
	if td.State != "waiting" || len(td.Known) != 2 {
		e.t.Fatalf("setup: %+v", td)
	}
	return w, td
}

func TestStoredNewPickStoresSet(t *testing.T) { // AC-3
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	e.car("Buick", "coupe", 1980, "2026-12-02T10:00:00Z")
	pont := e.car("Pontiac", "sedan", 1950, "2026-12-03T10:00:00Z")
	e.car("Ford", "van", 1999, "2026-12-04T10:00:00Z")
	td := e.get()
	if td.State != "waiting" || td.Car.ID != w || len(td.Known) != 3 || td.Known[0].ID != pont {
		t.Fatalf("got %+v known %v", td.Car, kcIDs(td.Known))
	}
	e.wantStored(w, kcIDs(td.Known))
}

func TestStoredRepeatCallsKeepSet(t *testing.T) { // AC-4
	e := kcsNew(t)
	w, first := kcsWaiting(e)
	s := kcIDs(first.Known)
	e.car("Pontiac", "coupe", 1980, "2026-12-10T10:00:00Z")
	again := e.get()
	kcsWant(t, again, "waiting", w, s)
	if !reflect.DeepEqual(kcsReasons(again.Known), kcsReasons(first.Known)) {
		t.Fatalf("reasons %v, want %v", kcsReasons(again.Known), kcsReasons(first.Known))
	}
	e.wantStored(w, s)
}

func TestStoredSetSurvivesMissedDays(t *testing.T) { // AC-5
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	e.car("Buick", "sedan", 1990, "2026-12-02T10:00:00Z")
	e.car("Ford", "van", 1999, "2026-12-03T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	first := e.get()
	if first.State != "waiting" || first.Car == nil || first.Car.ID != w {
		t.Fatalf("got %+v", first.Car)
	}
	s := kcIDs(first.Known)
	e.wantAsked(1)
	e.car("Pontiac", "coupe", 1980, "2026-12-10T10:00:00Z")
	e.at("2026-12-23T18:00:00Z")
	kcsWant(t, e.get(), "waiting", w, s)
	e.wantAsked(1)
}

func TestStoredGotItKeepsSet(t *testing.T) { // AC-6
	e := kcsNew(t)
	w, first := kcsWaiting(e)
	s := kcIDs(first.Known)
	e.car("Pontiac", "coupe", 1980, "2026-12-10T10:00:00Z")
	kcsWant(t, e.post(w), "learned", w, s)
	kcsWant(t, e.get(), "learned", w, s)
	e.wantStored(w, s)
}

func TestStoredNextPickRanksFresh(t *testing.T) { // AC-7
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	e.car("Buick", "sedan", 1990, "2026-12-02T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	v := e.car("Pontiac", "coupe", 1985, "")
	e.get() // picks W (rand index 0)
	e.post(w)
	e.at("2026-12-21T18:00:00Z")
	td := e.get()
	if td.State != "waiting" || td.Car.ID != v || len(td.Known) == 0 || td.Known[0].ID != w || td.Known[0].Reason != "Also a Pontiac" {
		t.Fatalf("got %+v known %+v", td.Car, td.Known)
	}
	e.wantStored(v, kcIDs(td.Known))
}

func TestStoredFirstGetRanksLegacyCar(t *testing.T) { // AC-8
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	a := e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	b := e.car("Pontiac", "sedan", 1950, "2026-12-02T10:00:00Z")
	c := e.car("Buick", "coupe", 1980, "2026-12-03T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	e.offered(w, "2026-12-20T18:00:00Z")
	first := e.get()
	kcsWant(t, first, "waiting", w, []int64{b, c, a})
	e.wantStored(w, []int64{b, c, a})
	e.car("Pontiac", "coupe", 1980, "2026-12-10T10:00:00Z")
	kcsWant(t, e.get(), "waiting", w, []int64{b, c, a})
	e.wantAsked()
}

func TestStoredFirstGotItRanksLegacyCar(t *testing.T) { // AC-9
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	a := e.car("Chevrolet", "coupe", 1980, "2026-12-01T10:00:00Z")
	b := e.car("Pontiac", "sedan", 1950, "2026-12-02T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	e.offered(w, "2026-12-20T18:00:00Z")
	kcsWant(t, e.post(w), "learned", w, []int64{b, a})
	e.wantStored(w, []int64{b, a})
	e.car("Pontiac", "coupe", 1980, "2026-12-10T10:00:00Z")
	kcsWant(t, e.get(), "learned", w, []int64{b, a})
}

func TestStoredSetForOtherCarIgnored(t *testing.T) { // AC-10
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	l1 := e.car("Chevrolet", "truck", 1970, "2026-12-01T10:00:00Z")
	l2 := e.car("Pontiac", "coupe", 1980, "2026-12-02T10:00:00Z")
	x := e.car("Ford", "van", 1999, "2026-12-03T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1981, "")
	e.offered(w, "2026-12-20T18:00:00Z")
	e.exec(`UPDATE today_state SET known_for_car_id=$1, known_car_ids=$2 WHERE id=1`, x, []int64{l1})
	td := e.get()
	kcsWant(t, td, "waiting", w, []int64{l2, l1, x})
	e.wantStored(w, []int64{l2, l1, x})
}

func TestStoredMissingIDDropped(t *testing.T) { // AC-11
	e := kcsNew(t)
	e.at("2026-12-20T18:00:00Z")
	a := e.car("Pontiac", "sedan", 1950, "2026-12-01T10:00:00Z")
	b := e.car("Pontiac", "sedan", 1951, "2026-12-02T10:00:00Z")
	c := e.car("Pontiac", "sedan", 1952, "2026-12-03T10:00:00Z")
	w := e.car("Pontiac", "coupe", 1980, "")
	e.offered(w, "2026-12-20T18:00:00Z")
	first := e.get()
	s := kcIDs(first.Known)
	if len(s) != 3 {
		t.Fatalf("setup %v", s)
	}
	// 1952, 1951, 1950 are ranked closest first: c, b, a.
	if !reflect.DeepEqual(s, []int64{c, b, a}) {
		t.Fatalf("setup order %v", s)
	}
	e.exec(`DELETE FROM learned_cars WHERE car_id=$1`, b)
	e.car("Ford", "van", 1999, "2026-12-11T10:00:00Z")
	kcsWant(t, e.get(), "waiting", w, []int64{c, a})
	e.wantStored(w, s)
}

func TestStoredConcurrentFirstCalls(t *testing.T) { // AC-12
	e := kcsNew(t)
	p := e.car("Ford", "van", 1999, "2026-12-20T10:00:00Z")
	e.offered(p, "2026-12-20T09:00:00Z")
	for i := 0; i < 3; i++ {
		e.car("Chevrolet", "truck", 1970+i, fmt.Sprintf("2026-12-1%dT10:00:00Z", i))
	}
	for i := 0; i < 5; i++ {
		e.car("Pontiac", "coupe", 1980+i, "")
	}
	e.pick = func(int) int { return 2 }
	e.at("2026-12-21T18:00:00Z")
	const n = 10
	res := make([]kcToday, n)
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i], res[i] = e.call("GET", "/api/today", nil)
		}()
	}
	close(start)
	wg.Wait()
	for i := range res {
		if codes[i] != 200 || res[i].Car == nil || res[i].Car.ID != res[0].Car.ID ||
			!reflect.DeepEqual(kcIDs(res[i].Known), kcIDs(res[0].Known)) {
			t.Fatalf("call %d = %d %+v %v, call 0 = %+v %v", i, codes[i], res[i].Car, kcIDs(res[i].Known), res[0].Car, kcIDs(res[0].Known))
		}
	}
	if len(res[0].Known) != 3 {
		t.Fatalf("known %v", kcIDs(res[0].Known))
	}
	e.wantStored(res[0].Car.ID, kcIDs(res[0].Known))
}

func TestStoredEmptyStateNoRoute(t *testing.T) { // AC-13
	e := kcsNew(t)
	e.at("2026-12-21T18:00:00Z")
	e.car("Ford", "van", 1999, "2026-12-01T10:00:00Z")
	e.car("Pontiac", "coupe", 1980, "2026-12-02T10:00:00Z")
	td := e.get()
	if td.State != "empty" || td.Car != nil || string(td.Raw["known_cars"]) != "[]" {
		t.Fatalf("got %+v %s", td, td.Raw["known_cars"])
	}
	code, _ := e.call("GET", "/api/known-cars", nil)
	if code != 404 {
		t.Fatalf("GET /api/known-cars = %d", code)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/known-cars", nil))
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Error.Code != "not_found" {
		t.Fatalf("body %s", rec.Body)
	}
}
