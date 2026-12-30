package acceptance_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type carsAPIInsert struct {
	slug, name, brand, summary, kind string
	year                             int
	photoKey                         string
}

func carsAPIAddCar(t *testing.T, e *env, c carsAPIInsert) int64 {
	t.Helper()
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, in_production,
			new_price_usd, price_as_of, price_source_url, photo_key, photo_source_url, photo_credit, photo_license, fact_sources)
		VALUES ($1, $2, $3, $4, $5, $6, true, 27995, '2026-12-01', 'https://example.com/price', $7,
			'https://example.com/photo', 'Jane Doe', 'CC BY-SA 4.0', '["https://example.com/f1","https://example.com/f2"]')`,
		c.slug, c.brand, c.name, c.summary, c.year, c.kind, c.photoKey)
	return int64(e.count(`SELECT id FROM cars WHERE slug=$1`, c.slug))
}

func TestCarsAPIFullRecord(t *testing.T) {
	e := newEnv(t)
	mk := func(s string) int64 {
		return carsAPIAddCar(t, e, carsAPIInsert{slug: s, name: "Name " + s, brand: "Brand " + s,
			summary: "Summary " + s, kind: "Sports car", year: 1953, photoKey: s + "-abcdef123456.png"})
	}
	// Insert in an order different from learning order so ids don't match positions.
	c := mk("c")
	a := mk("a")
	b := mk("b")
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, '2026-01-01T10:00:00Z')`, a)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, '2026-01-02T10:00:00Z')`, b)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, '2026-01-03T10:00:00Z')`, c)

	rec := e.do("GET", "/api/cars/"+carsAPIID(b), nil)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache-control %q", cc)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	car, ok := got["car"].(map[string]any)
	if !ok {
		t.Fatalf("no car object: %s", rec.Body)
	}
	want := map[string]any{
		"id":               float64(b),
		"name":             "Name b",
		"brand":            "Brand b",
		"year_introduced":  float64(1953),
		"photo_url":        "/photos/b-abcdef123456.png",
		"kind":             "Sports car",
		"summary":          "Summary b",
		"number":           float64(2),
		"in_production":    true,
		"new_price_usd":    float64(27995),
		"price_as_of":      "2026-12-01",
		"price_source_url": "https://example.com/price",
		"photo_source_url": "https://example.com/photo",
		"photo_credit":     "Jane Doe",
		"photo_license":    "CC BY-SA 4.0",
	}
	for k, v := range want {
		if car[k] != v {
			t.Errorf("car[%q] = %#v, want %#v", k, car[k], v)
		}
	}
	la, _ := car["learned_at"].(string)
	if !strings.HasPrefix(la, "2026-01-02T10:00:00") || !strings.HasSuffix(la, "Z") {
		t.Errorf("learned_at = %q", la)
	}
	fs, ok := car["fact_sources"].([]any)
	if !ok || len(fs) != 2 || fs[0] != "https://example.com/f1" || fs[1] != "https://example.com/f2" {
		t.Errorf("fact_sources = %#v", car["fact_sources"])
	}
	if got["newer_id"] != float64(c) {
		t.Errorf("newer_id = %#v, want %d", got["newer_id"], c)
	}
	if got["older_id"] != float64(a) {
		t.Errorf("older_id = %#v, want %d", got["older_id"], a)
	}

	// Ends of the chain: A has no older, C has no newer.
	for _, tc := range []struct {
		id           int64
		num          float64
		newer, older any
	}{
		{a, 1, float64(b), nil},
		{c, 3, nil, float64(b)},
	} {
		rec := e.do("GET", "/api/cars/"+carsAPIID(tc.id), nil)
		if rec.Code != 200 {
			t.Fatalf("status %d", rec.Code)
		}
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if _, ok := m["newer_id"]; !ok {
			t.Errorf("newer_id key missing")
		}
		if _, ok := m["older_id"]; !ok {
			t.Errorf("older_id key missing")
		}
		if m["newer_id"] != tc.newer || m["older_id"] != tc.older {
			t.Errorf("car %d: newer=%#v older=%#v want %#v %#v", tc.id, m["newer_id"], m["older_id"], tc.newer, tc.older)
		}
		if m["car"].(map[string]any)["number"] != tc.num {
			t.Errorf("car %d number = %#v", tc.id, m["car"].(map[string]any)["number"])
		}
	}
}

func TestCarsAPINullFields(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ('n', 'B', 'N', 'S', 2000, 'coupe', 'n-abcdef123456.png')`)
	id := int64(e.count(`SELECT id FROM cars WHERE slug='n'`))
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`, id)
	rec := e.do("GET", "/api/cars/"+carsAPIID(id), nil)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var top map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
		t.Fatal(err)
	}
	car := top["car"].(map[string]any)
	for _, k := range []string{"new_price_usd", "price_as_of", "price_source_url", "photo_source_url", "photo_credit", "photo_license"} {
		v, ok := car[k]
		if !ok || v != nil {
			t.Errorf("%s = %#v (present=%v), want null", k, v, ok)
		}
	}
	if fs, ok := car["fact_sources"].([]any); !ok || len(fs) != 0 {
		t.Errorf("fact_sources = %#v, want []", car["fact_sources"])
	}
	if car["number"] != float64(1) || top["newer_id"] != nil || top["older_id"] != nil {
		t.Errorf("unexpected %s", rec.Body)
	}
}

func TestCarsAPIUnknownIs404(t *testing.T) {
	e := newEnv(t)
	ids := e.seed(2)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`, ids[0])
	x := ids[1]
	e.exec(`UPDATE cars SET name='Secret Xname', brand='Secret Xbrand', summary='Secret Xsummary', photo_key='secretx-abcdef123456.png' WHERE id=$1`, x)

	const wantBody = `{"error":{"code":"not_found","message":"no such car"}}` + "\n"
	paths := []string{"/api/cars/" + carsAPIID(x), "/api/cars/999999", "/api/cars/abc", "/api/cars/0", "/api/cars/-1", "/api/cars/1.5",
		"/api/cars/99999999999999999999"}
	var first string
	for i, p := range paths {
		rec := e.do("GET", p, nil)
		if rec.Code != 404 {
			t.Fatalf("%s: status %d, body %s", p, rec.Code, rec.Body)
		}
		body := rec.Body.String()
		if body != wantBody {
			t.Errorf("%s: body %q, want %q", p, body, wantBody)
		}
		if i == 0 {
			first = body
		} else if body != first {
			t.Errorf("%s: body differs from unlearned-car body", p)
		}
		for _, s := range []string{"Secret Xname", "Secret Xbrand", "Secret Xsummary", "secretx-abcdef123456"} {
			if strings.Contains(body, s) {
				t.Errorf("%s: body leaks %q", p, s)
			}
		}
	}
}

func carsAPIID(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
