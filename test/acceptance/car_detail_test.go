package acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

var detailSlugN int

type detailOpt struct {
	brand, name, kind string
	year              int
	inProd            bool
	price             any // int or nil
	priceAsOf         any // string or nil
	priceSrc          any
	photoSrc          any
	photoCredit       any
	photoLicense      any
	facts             string
	learnedAt         *time.Time
	isExtra           bool
}

func detailAdd(e *env, o detailOpt) int64 {
	detailSlugN++
	slug := fmt.Sprintf("detail-%d", detailSlugN)
	if o.brand == "" {
		o.brand = "DetailBrand"
	}
	if o.name == "" {
		o.name = fmt.Sprintf("Detail Car %d", detailSlugN)
	}
	if o.kind == "" {
		o.kind = "coupe"
	}
	if o.year == 0 {
		o.year = 1999
	}
	if o.facts == "" {
		o.facts = "[]"
	}
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, in_production,
		new_price_usd, price_as_of, price_source_url, photo_key, photo_source_url, photo_credit, photo_license, fact_sources)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::date,$10,$11,$12,$13,$14,$15::jsonb)`,
		slug, o.brand, o.name, "Summary of "+o.name, o.year, o.kind, o.inProd,
		o.price, o.priceAsOf, o.priceSrc, slug+"-abcdef123456.png", o.photoSrc, o.photoCredit, o.photoLicense, o.facts)
	id := int64(e.count(`SELECT id FROM cars WHERE slug=$1`, slug))
	if o.learnedAt != nil {
		e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1,$2,$3)`, id, *o.learnedAt, o.isExtra)
	}
	return id
}

func detailTime(day, hour int) *time.Time {
	t := time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC)
	return &t
}

func detailGet(t *testing.T, e *env, id any) (map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	rec := e.do("GET", fmt.Sprintf("/api/cars/%v", id), nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/cars/%v = %d: %s", id, rec.Code, rec.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return m, rec
}

func detailNum(t *testing.T, m map[string]any, key string) int64 {
	t.Helper()
	f, ok := m[key].(float64)
	if !ok {
		t.Fatalf("%s = %#v, want number", key, m[key])
	}
	return int64(f)
}

func TestDetailIsExtra(t *testing.T) {
	e := newEnv(t)
	a := detailAdd(e, detailOpt{learnedAt: detailTime(1, 10), isExtra: true})
	b := detailAdd(e, detailOpt{learnedAt: detailTime(2, 10), isExtra: false})
	rec := e.do("GET", "/api/garage", nil)
	var g garageBody
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, c := range g.Cars {
		got[c.ID] = c.IsExtra
	}
	if v, ok := got[a]; !ok || !v {
		t.Fatalf("garage A is_extra = %v (present %v)", v, ok)
	}
	if v, ok := got[b]; !ok || v {
		t.Fatalf("garage B is_extra = %v (present %v)", v, ok)
	}
	ma, _ := detailGet(t, e, a)
	mb, _ := detailGet(t, e, b)
	if ma["is_extra"] != true {
		t.Fatalf("detail A is_extra = %#v", ma["is_extra"])
	}
	if mb["is_extra"] != false {
		t.Fatalf("detail B is_extra = %#v", mb["is_extra"])
	}
}

func TestDetailFullRecord(t *testing.T) {
	e := newEnv(t)
	id := detailAdd(e, detailOpt{
		brand: "Chevrolet", name: "Corvette", kind: "sports car", year: 1953, inProd: true,
		price: 69900, priceAsOf: "2026-12-01", priceSrc: "https://p.example/x",
		photoSrc: "https://ph.example/y", photoCredit: "Someone", photoLicense: "CC BY 4.0",
		facts: `["https://a.example/1"]`, learnedAt: detailTime(20, 18),
	})
	m, rec := detailGet(t, e, id)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type %q", ct)
	}
	want := []string{"id", "name", "brand", "year_introduced", "photo_url", "summary", "kind", "learned_at",
		"is_extra", "number", "newer_id", "older_id", "in_production", "new_price_usd", "price_as_of",
		"price_source_url", "fact_sources", "photo_source_url", "photo_credit", "photo_license"}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sort.Strings(want)
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	if detailNum(t, m, "id") != id {
		t.Fatalf("id %v", m["id"])
	}
	checks := map[string]any{
		"name": "Corvette", "brand": "Chevrolet", "kind": "sports car",
		"summary":    "Summary of Corvette",
		"photo_url":  fmt.Sprintf("/photos/detail-%d-abcdef123456.png", detailSlugN),
		"learned_at": "2026-12-20T18:00:00Z",
	}
	for k, v := range checks {
		if m[k] != v {
			t.Fatalf("%s = %#v, want %#v", k, m[k], v)
		}
	}
	if detailNum(t, m, "year_introduced") != 1953 {
		t.Fatalf("year %v", m["year_introduced"])
	}
}

func TestDetailNumber(t *testing.T) {
	e := newEnv(t)
	// inserted out of order to prove ordering is by learned_at, then id
	z := detailAdd(e, detailOpt{learnedAt: detailTime(3, 10)})
	x := detailAdd(e, detailOpt{learnedAt: detailTime(1, 10)})
	w1 := detailAdd(e, detailOpt{learnedAt: detailTime(4, 10)})
	w2 := detailAdd(e, detailOpt{learnedAt: detailTime(4, 10)})
	y := detailAdd(e, detailOpt{learnedAt: detailTime(2, 10)})
	detailAdd(e, detailOpt{}) // unlearned: must not count
	for id, want := range map[int64]int64{x: 1, y: 2, z: 3, w1: 4, w2: 5} {
		m, _ := detailGet(t, e, id)
		if n := detailNum(t, m, "number"); n != want {
			t.Fatalf("car %d number %d, want %d", id, n, want)
		}
	}
}

func TestDetailNeighbours(t *testing.T) {
	e := newEnv(t)
	x := detailAdd(e, detailOpt{learnedAt: detailTime(1, 10)})
	y := detailAdd(e, detailOpt{learnedAt: detailTime(2, 10)})
	z := detailAdd(e, detailOpt{learnedAt: detailTime(3, 10)})
	detailAdd(e, detailOpt{}) // unlearned, never a neighbour
	type nb struct{ older, newer any }
	want := map[int64]nb{
		x: {nil, float64(y)},
		y: {float64(x), float64(z)},
		z: {float64(y), nil},
	}
	for id, w := range want {
		m, _ := detailGet(t, e, id)
		if m["older_id"] != w.older || m["newer_id"] != w.newer {
			t.Fatalf("car %d older=%#v newer=%#v, want %#v", id, m["older_id"], m["newer_id"], w)
		}
	}
	e2 := newEnv(t)
	only := detailAdd(e2, detailOpt{learnedAt: detailTime(1, 10)})
	m, _ := detailGet(t, e2, only)
	if v, ok := m["older_id"]; !ok || v != nil {
		t.Fatalf("older_id %#v", v)
	}
	if v, ok := m["newer_id"]; !ok || v != nil {
		t.Fatalf("newer_id %#v", v)
	}
}

func TestDetailPrices(t *testing.T) {
	e := newEnv(t)
	p := detailAdd(e, detailOpt{inProd: true, price: 28995, priceAsOf: "2026-12-01", learnedAt: detailTime(1, 1)})
	q := detailAdd(e, detailOpt{inProd: false, price: 19000, priceAsOf: "2001-06-01", priceSrc: "https://q.example/p", learnedAt: detailTime(1, 2)})
	r := detailAdd(e, detailOpt{inProd: true, learnedAt: detailTime(1, 3)})
	m, _ := detailGet(t, e, p)
	if m["in_production"] != true || m["new_price_usd"] != float64(28995) || m["price_as_of"] != "2026-12-01" {
		t.Fatalf("P: %v %v %v", m["in_production"], m["new_price_usd"], m["price_as_of"])
	}
	m, _ = detailGet(t, e, q)
	if m["in_production"] != false || m["new_price_usd"] != nil || m["price_as_of"] != nil {
		t.Fatalf("Q: %v %v %v", m["in_production"], m["new_price_usd"], m["price_as_of"])
	}
	if m["price_source_url"] != "https://q.example/p" {
		t.Fatalf("Q price_source_url %#v", m["price_source_url"])
	}
	m, _ = detailGet(t, e, r)
	if m["in_production"] != true || m["new_price_usd"] != nil || m["price_as_of"] != nil {
		t.Fatalf("R: %v %v %v", m["in_production"], m["new_price_usd"], m["price_as_of"])
	}
	for _, k := range []string{"new_price_usd", "price_as_of"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("key %s missing", k)
		}
	}
}

func TestDetailSources(t *testing.T) {
	e := newEnv(t)
	s := detailAdd(e, detailOpt{
		facts: `["https://a.example/1","https://b.example/2"]`, priceSrc: "https://p.example",
		photoSrc: "https://ph.example", photoCredit: "Jane Doe", photoLicense: "CC BY-SA 4.0",
		learnedAt: detailTime(1, 1),
	})
	tt := detailAdd(e, detailOpt{learnedAt: detailTime(1, 2)})
	m, _ := detailGet(t, e, s)
	if !reflect.DeepEqual(m["fact_sources"], []any{"https://a.example/1", "https://b.example/2"}) {
		t.Fatalf("fact_sources %#v", m["fact_sources"])
	}
	for k, v := range map[string]string{"price_source_url": "https://p.example", "photo_source_url": "https://ph.example",
		"photo_credit": "Jane Doe", "photo_license": "CC BY-SA 4.0"} {
		if m[k] != v {
			t.Fatalf("%s = %#v, want %q", k, m[k], v)
		}
	}
	m, rec := detailGet(t, e, tt)
	if fs, ok := m["fact_sources"].([]any); !ok || len(fs) != 0 {
		t.Fatalf("T fact_sources %#v", m["fact_sources"])
	}
	if !strings.Contains(rec.Body.String(), `"fact_sources":[]`) {
		t.Fatalf("fact_sources not []: %s", rec.Body)
	}
	for _, k := range []string{"price_source_url", "photo_source_url", "photo_credit", "photo_license"} {
		if v, ok := m[k]; !ok || v != nil {
			t.Fatalf("T %s = %#v (present %v), want null", k, v, ok)
		}
	}
}

func TestDetailNotFound(t *testing.T) {
	e := newEnv(t)
	detailAdd(e, detailOpt{learnedAt: detailTime(1, 1)})
	u := detailAdd(e, detailOpt{brand: "SecretBrandXyz", name: "Secret Unlearned Name"})
	const want = `{"error":{"code":"not_found","message":"no such car"}}` + "\n"
	paths := []string{fmt.Sprint(u), "999999", "0", "-1", "abc"}
	var first *httptest.ResponseRecorder
	for _, p := range paths {
		rec := e.do("GET", "/api/cars/"+p, nil)
		if rec.Code != 404 {
			t.Fatalf("%s: status %d", p, rec.Code)
		}
		if rec.Body.String() != want {
			t.Fatalf("%s: body %q", p, rec.Body)
		}
		for _, s := range []string{"SecretBrandXyz", "Secret Unlearned Name", fmt.Sprint(u)} {
			if strings.Contains(rec.Body.String(), s) {
				t.Fatalf("%s: body reveals %q", p, s)
			}
		}
		if first == nil {
			first = rec
			continue
		}
		if !bytes.Equal(first.Body.Bytes(), rec.Body.Bytes()) {
			t.Fatalf("%s: body differs", p)
		}
		h1, h2 := first.Header().Clone(), rec.Header().Clone()
		h1.Del("Date")
		h2.Del("Date")
		if !reflect.DeepEqual(h1, h2) {
			t.Fatalf("%s: headers %v differ from %v", p, h2, h1)
		}
	}
}

func detailSnapshot(e *env) [3]int {
	var s [3]int
	for i, tbl := range []string{"cars", "learned_cars", "today_state"} {
		s[i] = e.count(fmt.Sprintf(`SELECT hashtext(coalesce(string_agg(t::text, '|' ORDER BY t::text), '')) FROM %s t`, tbl))
	}
	return s
}

func TestDetailReadOnly(t *testing.T) {
	e := newEnv(t)
	a := detailAdd(e, detailOpt{learnedAt: detailTime(1, 1)})
	u := detailAdd(e, detailOpt{})
	before := detailSnapshot(e)
	detailGet(t, e, a)
	e.do("GET", fmt.Sprintf("/api/cars/%d", u), nil)
	e.do("GET", "/api/cars/999999", nil)
	if after := detailSnapshot(e); after != before {
		t.Fatalf("tables changed: %v -> %v", before, after)
	}
}

func TestDetailLatency(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		SELECT 'bulk-'||g, 'Bulk', 'Bulk Car '||g, 'Test data', 2000, 'coupe', 'bulk-'||g||'-abcdef123456.png'
		FROM generate_series(1, 1000) g`)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at)
		SELECT id, timestamptz '2026-01-01 00:00:00+00' + (id * interval '1 minute') FROM cars`)
	mid := e.count(`SELECT car_id FROM (SELECT car_id, row_number() OVER (ORDER BY learned_at, car_id) rn FROM learned_cars) x WHERE rn = 500`)
	start := time.Now()
	m, _ := detailGet(t, e, mid)
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("took %v", d)
	}
	if detailNum(t, m, "number") != 500 {
		t.Fatalf("number %v", m["number"])
	}
}
