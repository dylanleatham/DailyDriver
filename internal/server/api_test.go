package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

type fakeStore struct {
	today  catalog.Today
	garage []catalog.LearnedCar
	record catalog.CarRecord
	err    error
	gotID  int64
}

func (f *fakeStore) Today(context.Context) (catalog.Today, error) { return f.today, f.err }
func (f *fakeStore) MarkLearned(_ context.Context, id int64) (catalog.Today, error) {
	f.gotID = id
	return f.today, f.err
}
func (f *fakeStore) Garage(context.Context) ([]catalog.LearnedCar, error) { return f.garage, f.err }

func (f *fakeStore) Car(_ context.Context, id int64) (catalog.CarRecord, error) {
	f.gotID = id
	return f.record, f.err
}

func do(t *testing.T, h http.Handler, method, path, body string) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	resp := rec.Result()
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

var testCar = &catalog.Car{ID: 7, Name: "A B", Brand: "Br", YearIntroduced: 1999, PhotoKey: "a b.png"}

func TestAPI(t *testing.T) {
	learnedAt := time.Date(2026, 12, 24, 19, 7, 20, 661e6, time.UTC)
	tests := []struct {
		name         string
		store        *fakeStore
		method, path string
		body         string
		status       int
		want         string
	}{
		{"today waiting", &fakeStore{today: catalog.Today{State: catalog.StateWaiting, Car: testCar}}, "GET", "/api/today", "", 200,
			`{"state":"waiting","car":{"id":7,"name":"A B","brand":"Br","year_introduced":1999,"photo_url":"/photos/a%20b.png"},"known_cars":[]}` + "\n"},
		{"today known cars", &fakeStore{today: catalog.Today{State: catalog.StateWaiting, Car: testCar, KnownCars: []catalog.KnownCar{
			{Car: catalog.Car{ID: 3, Name: "K", Brand: "Br", YearIntroduced: 1998, PhotoKey: "k b.png"}, Reason: "Also a Br"}}}}, "GET", "/api/today", "", 200,
			`"known_cars":[{"id":3,"name":"K","year_introduced":1998,"photo_url":"/photos/k%20b.png","reason":"Also a Br"}]}` + "\n"},
		{"today empty", &fakeStore{today: catalog.Today{State: catalog.StateEmpty}}, "GET", "/api/today", "", 200,
			`{"state":"empty","car":null,"known_cars":[]}` + "\n"},
		{"today error", &fakeStore{err: errors.New("db")}, "GET", "/api/today", "", 500,
			`{"error":{"code":"internal","message":"internal error"}}`},
		{"learned ok", &fakeStore{today: catalog.Today{State: catalog.StateLearned, Car: testCar}}, "POST", "/api/today/learned", `{"car_id":7}`, 200,
			`"state":"learned"`},
		{"learned bad json", &fakeStore{}, "POST", "/api/today/learned", `nope`, 400, `"bad_request"`},
		{"learned missing id", &fakeStore{}, "POST", "/api/today/learned", `{}`, 400, `"bad_request"`},
		{"learned zero id", &fakeStore{}, "POST", "/api/today/learned", `{"car_id":0}`, 400, `"bad_request"`},
		{"learned fractional id", &fakeStore{}, "POST", "/api/today/learned", `{"car_id":1.5}`, 400, `"bad_request"`},
		{"learned no waiting", &fakeStore{err: catalog.ErrNoWaitingCar}, "POST", "/api/today/learned", `{"car_id":7}`, 409, `"no_waiting_car"`},
		{"learned not waiting", &fakeStore{err: catalog.ErrNotWaitingCar}, "POST", "/api/today/learned", `{"car_id":7}`, 409, `"not_waiting_car"`},
		{"learned error", &fakeStore{err: errors.New("db")}, "POST", "/api/today/learned", `{"car_id":7}`, 500, `"internal"`},
		{"garage empty", &fakeStore{}, "GET", "/api/garage", "", 200, `{"cars":[],"brands":[],"learned_count":0,"catalog_count":0,"first_learned_at":null}`},
		{"garage", &fakeStore{garage: []catalog.LearnedCar{{Car: *testCar, LearnedAt: learnedAt}}}, "GET", "/api/garage", "", 200,
			`"learned_at":"2026-12-24T19:07:20.661Z"`},
		{"garage error", &fakeStore{err: errors.New("db")}, "GET", "/api/garage", "", 500, `"internal"`},
		{"unknown api", &fakeStore{}, "GET", "/api/nope", "", 404, `"not_found"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := New(Config{Service: "t", Store: tt.store})
			resp, body := do(t, h, tt.method, tt.path, tt.body)
			if resp.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d (%s)", resp.StatusCode, tt.status, body)
			}
			if !strings.Contains(body, tt.want) {
				t.Errorf("body = %s, want it to contain %s", body, tt.want)
			}
			if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q", ct)
			}
			if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q", cc)
			}
		})
	}
}

func TestLearnedPassesCarID(t *testing.T) {
	f := &fakeStore{today: catalog.Today{State: catalog.StateLearned, Car: testCar}}
	do(t, New(Config{Service: "t", Store: f}), "POST", "/api/today/learned", `{"car_id":42}`)
	if f.gotID != 42 {
		t.Errorf("car id = %d, want 42", f.gotID)
	}
}

func TestNilStore(t *testing.T) {
	resp, body := do(t, New(Config{Service: "t"}), "GET", "/api/today", "")
	if resp.StatusCode != 503 || !strings.Contains(body, `"internal"`) {
		t.Errorf("got %d %s", resp.StatusCode, body)
	}
}

type browserStore struct {
	fakeStore
	count int
	err   error
}

func (b *browserStore) CatalogCount(context.Context) (int, error) { return b.count, b.err }

func garageFixture() []catalog.LearnedCar {
	t0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	mk := func(id int64, name, brand string, year, day int, extra bool) catalog.LearnedCar {
		return catalog.LearnedCar{
			Car:       catalog.Car{ID: id, Name: name, Brand: brand, YearIntroduced: year, PhotoKey: "k.png"},
			LearnedAt: t0.AddDate(0, 0, day), IsExtra: extra,
		}
	}
	return []catalog.LearnedCar{
		mk(3, "Zeta", "Bb", 2000, 2, true),
		mk(2, "alpha", "Aa", 1990, 1, false),
		mk(1, "Mid", "Bb", 1980, 0, false),
	}
}

func garageGet(t *testing.T, st catalog.Store, query string) (int, string) {
	t.Helper()
	resp, body := do(t, New(Config{Service: "t", Store: st}), "GET", "/api/garage"+query, "")
	return resp.StatusCode, body
}

func TestGarageParams(t *testing.T) {
	st := &browserStore{fakeStore: fakeStore{garage: garageFixture()}, count: 50}
	tests := []struct{ name, query, want string }{
		{"default recent", "", `"cars":[{"id":3,`},
		{"empty sort", "?sort=", `"cars":[{"id":3,`},
		{"oldest", "?sort=oldest", `"cars":[{"id":1,`},
		{"az", "?sort=az", `"cars":[{"id":2,`},
		{"brand filter", "?brand=Aa", `"cars":[{"id":2,"name":"alpha","brand":"Aa","year_introduced":1990,"photo_url":"/photos/k.png","learned_at":"2026-12-02T08:00:00Z","is_extra":false}],"brands":["Aa","Bb"],"learned_count":3,"catalog_count":50,"first_learned_at":"2026-12-01T08:00:00Z"}`},
		{"unknown brand", "?brand=Nope", `"cars":[],"brands":["Aa","Bb"],"learned_count":3`},
		{"extra flag", "?brand=Bb", `"is_extra":true`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := garageGet(t, st, tt.query)
			if code != 200 || !strings.Contains(body, tt.want) {
				t.Errorf("got %d %s, want it to contain %s", code, body, tt.want)
			}
		})
	}
}

func TestGarageBadSort(t *testing.T) {
	for _, q := range []string{"?sort=newest", "?sort=AZ", "?sort=Recent"} {
		code, body := garageGet(t, &fakeStore{}, q)
		want := `{"error":{"code":"bad_request","message":"sort must be one of recent, oldest, az"}}` + "\n"
		if code != 400 || body != want {
			t.Errorf("%s: got %d %q", q, code, body)
		}
	}
}

func TestGarageWithoutBrowser(t *testing.T) {
	code, body := garageGet(t, &fakeStore{garage: garageFixture()}, "?brand=Aa")
	if code != 200 || !strings.Contains(body, `"learned_count":3,"catalog_count":3`) {
		t.Errorf("got %d %s", code, body)
	}
}

const notFoundCar = `{"error":{"code":"not_found","message":"no such car"}}` + "\n"

func TestCarRoute(t *testing.T) {
	newer := int64(3)
	price := 100
	asOf := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f := &fakeStore{record: catalog.CarRecord{
		Car: *testCar, Summary: "S", Kind: "K", NewPriceUSD: &price, PriceAsOf: &asOf,
		LearnedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Number: 2, NewerID: &newer,
	}}
	h := New(Config{Service: "t", Store: f})
	resp, body := do(t, h, "GET", "/api/cars/7", "")
	if resp.StatusCode != 200 || f.gotID != 7 {
		t.Fatalf("got %d id %d %s", resp.StatusCode, f.gotID, body)
	}
	for _, want := range []string{`"price_as_of":"2026-12-01"`, `"newer_id":3`, `"older_id":null`, `"fact_sources":[]`,
		`"photo_url":"/photos/a%20b.png"`, `"number":2`, `"new_price_usd":100`, `"photo_credit":null`} {
		if !strings.Contains(body, want) {
			t.Errorf("body %s lacks %s", body, want)
		}
	}
}

func TestCarRouteNotFound(t *testing.T) {
	for _, id := range []string{"0", "01", "-1", "abc", "1.5", "9223372036854775808", "99999999999999999999", "1%20"} {
		f := &fakeStore{}
		resp, body := do(t, New(Config{Service: "t", Store: f}), "GET", "/api/cars/"+id, "")
		if resp.StatusCode != 404 || body != notFoundCar || f.gotID != 0 {
			t.Errorf("%s: got %d %q id %d", id, resp.StatusCode, body, f.gotID)
		}
	}
	resp, body := do(t, New(Config{Service: "t", Store: &fakeStore{err: catalog.ErrNotFound}}), "GET", "/api/cars/5", "")
	if resp.StatusCode != 404 || body != notFoundCar {
		t.Errorf("unknown: got %d %q", resp.StatusCode, body)
	}
	resp, body = do(t, New(Config{Service: "t", Store: &fakeStore{err: errors.New("db")}}), "GET", "/api/cars/5", "")
	if resp.StatusCode != 500 || !strings.Contains(body, `"internal"`) {
		t.Errorf("error: got %d %q", resp.StatusCode, body)
	}
}

func TestGarageBrowserError(t *testing.T) {
	code, body := garageGet(t, &browserStore{err: errors.New("db")}, "")
	if code != 500 || !strings.Contains(body, `"internal"`) {
		t.Errorf("got %d %s", code, body)
	}
}
