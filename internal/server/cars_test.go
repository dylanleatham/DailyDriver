package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

type detailStore struct {
	fakeStore
	d   catalog.CarDetail
	err error
}

func (f *detailStore) CarDetail(_ context.Context, id int64) (catalog.CarDetail, error) {
	if f.err != nil {
		return catalog.CarDetail{}, f.err
	}
	if id != f.d.ID {
		return catalog.CarDetail{}, catalog.ErrCarNotFound
	}
	return f.d, nil
}

func TestToCarDetailPriceRule(t *testing.T) {
	price := 30000
	asof := time.Date(2025, 3, 4, 0, 0, 0, 0, time.UTC)
	src := "https://x"
	tests := []struct {
		name  string
		prod  bool
		price *int
		wantP bool
	}{
		{"in production", true, &price, true},
		{"discontinued", false, &price, false},
		{"in production no price", true, nil, false},
	}
	for _, tc := range tests {
		d := catalog.CarDetail{InProduction: tc.prod, NewPriceUSD: tc.price, PriceAsOf: &asof, PriceSourceURL: &src}
		got := toCarDetail(d)
		if (got.NewPriceUSD != nil) != tc.wantP || (got.PriceAsOf != nil) != tc.wantP {
			t.Errorf("%s: price=%v asof=%v", tc.name, got.NewPriceUSD, got.PriceAsOf)
		}
		if tc.wantP && *got.PriceAsOf != "2025-03-04" {
			t.Errorf("%s: as of %s", tc.name, *got.PriceAsOf)
		}
		if got.PriceSourceURL == nil || *got.PriceSourceURL != src {
			t.Errorf("%s: source not kept", tc.name)
		}
		if got.FactSources == nil {
			t.Errorf("%s: fact_sources nil", tc.name)
		}
	}
}

func TestCarDetailRoute(t *testing.T) {
	d := catalog.CarDetail{LearnedCar: catalog.LearnedCar{Car: catalog.Car{ID: 7, Name: "A", PhotoKey: "a.png"}}, Number: 1}
	h := New(Config{Store: &detailStore{d: d}})
	resp, body := do(t, h, "GET", "/api/cars/7", "")
	if resp.StatusCode != 200 || !strings.Contains(body, `"number":1`) || !strings.Contains(body, `"newer_id":null`) {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	want := `{"error":{"code":"not_found","message":"no such car"}}` + "\n"
	for _, p := range []string{"/api/cars/8", "/api/cars/0", "/api/cars/-1", "/api/cars/abc", "/api/cars/99999999999999999999"} {
		resp, body := do(t, h, "GET", p, "")
		if resp.StatusCode != 404 || body != want {
			t.Errorf("%s: %d %q", p, resp.StatusCode, body)
		}
	}
	h2 := New(Config{Store: &fakeStore{}})
	if resp, body := do(t, h2, "GET", "/api/cars/7", ""); resp.StatusCode != 404 || body != want {
		t.Errorf("no detailer: %d %q", resp.StatusCode, body)
	}
	h3 := New(Config{Store: &detailStore{err: errors.New("db")}})
	if resp, _ := do(t, h3, "GET", "/api/cars/7", ""); resp.StatusCode != 500 {
		t.Errorf("error: %d", resp.StatusCode)
	}
	if resp, body := do(t, h, "GET", "/api/cars/7/extra", ""); resp.StatusCode != 404 || !strings.Contains(body, "no such API route") {
		t.Errorf("extra: %d %q", resp.StatusCode, body)
	}
}
