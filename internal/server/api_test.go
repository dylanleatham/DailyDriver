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
	err    error
	gotID  int64
}

func (f *fakeStore) Today(context.Context) (catalog.Today, error) { return f.today, f.err }
func (f *fakeStore) MarkLearned(_ context.Context, id int64) (catalog.Today, error) {
	f.gotID = id
	return f.today, f.err
}
func (f *fakeStore) Garage(context.Context) ([]catalog.LearnedCar, error) { return f.garage, f.err }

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
			`{"state":"waiting","car":{"id":7,"name":"A B","brand":"Br","year_introduced":1999,"photo_url":"/photos/a%20b.png","summary":"","kind":"","in_production":false,"new_price_usd":null,"photo_credit":null,"photo_source":null,"photo_license":null}}`},
		{"today empty", &fakeStore{today: catalog.Today{State: catalog.StateEmpty}}, "GET", "/api/today", "", 200,
			`{"state":"empty","car":null}`},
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
		{"garage empty", &fakeStore{}, "GET", "/api/garage", "", 200, `{"cars":[]}`},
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

func TestPhotoSourceName(t *testing.T) {
	s := func(v string) *string { return &v }
	cases := []struct {
		in   *string
		want string
	}{
		{nil, ""},
		{s(""), ""},
		{s("::bad"), ""},
		{s("/no/host"), ""},
		{s("https://commons.wikimedia.org/wiki/File:X.jpg"), "Wikimedia Commons"},
		{s("https://upload.wikimedia.org/a.jpg"), "Wikimedia Commons"},
		{s("https://en.Wikipedia.org/a"), "Wikimedia Commons"},
		{s("https://www.example.com/a"), "example.com"},
		{s("https://media.gm.com/a"), "media.gm.com"},
	}
	for _, c := range cases {
		got := photoSourceName(c.in)
		if c.want == "" {
			if got != nil {
				t.Errorf("%v: got %q, want nil", c.in, *got)
			}
			continue
		}
		if got == nil || *got != c.want {
			t.Errorf("%v: got %v, want %q", c.in, got, c.want)
		}
	}
}
