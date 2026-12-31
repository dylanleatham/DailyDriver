package acceptance_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

type garageCar struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Brand     string `json:"brand"`
	Year      int    `json:"year_introduced"`
	PhotoURL  string `json:"photo_url"`
	LearnedAt string `json:"learned_at"`
	IsExtra   bool   `json:"is_extra"`
}

type garageBody struct {
	Cars           []garageCar `json:"cars"`
	Brands         []string    `json:"brands"`
	LearnedCount   int         `json:"learned_count"`
	CatalogCount   int         `json:"catalog_count"`
	FirstLearnedAt *string     `json:"first_learned_at"`
}

var garageSlugN int

// garageAddCar inserts a car; learnedAt nil leaves it unlearned.
func garageAddCar(e *env, brand, name string, year int, learnedAt *time.Time, isExtra bool) int64 {
	garageSlugN++
	slug := fmt.Sprintf("garage-%d", garageSlugN)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ($1, $2, $3, 'Test data', $4, 'coupe', $5)`,
		slug, brand, name, year, slug+"-abcdef123456.png")
	id := int64(e.count(`SELECT id FROM cars WHERE slug=$1`, slug))
	if learnedAt != nil {
		e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, $2, $3)`, id, *learnedAt, isExtra)
	}
	return id
}

func garageAt(h, m int) *time.Time {
	t := time.Date(2026, 12, 1, h, m, 0, 0, time.UTC)
	return &t
}

func garageGet(t *testing.T, e *env, query string) (garageBody, *httptest.ResponseRecorder) {
	t.Helper()
	rec := e.do("GET", "/api/garage"+query, nil)
	var g garageBody
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
			t.Fatalf("decode %q: %v", rec.Body, err)
		}
	}
	return g, rec
}

func garageIDs(g garageBody) []int64 {
	ids := []int64{}
	for _, c := range g.Cars {
		ids = append(ids, c.ID)
	}
	return ids
}

func garageNames(g garageBody) []string {
	n := []string{}
	for _, c := range g.Cars {
		n = append(n, c.Name)
	}
	return n
}

func garageSeedABCD(e *env) (a, b, c, d int64) {
	a = garageAddCar(e, "Chevrolet", "Car A", 1960, garageAt(10, 0), false)
	b = garageAddCar(e, "Chevrolet", "Car B", 1970, garageAt(11, 0), true)
	c = garageAddCar(e, "Chevrolet", "Car C", 1980, garageAt(12, 0), false)
	d = garageAddCar(e, "Chevrolet", "Car D", 1990, nil, false)
	return
}

func TestGarageDefaultRecent(t *testing.T) {
	e := newEnv(t)
	a, b, c, d := garageSeedABCD(e)
	g, rec := garageGet(t, e, "")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []int64{c, b, a}; !reflect.DeepEqual(garageIDs(g), want) {
		t.Fatalf("ids %v want %v (D=%d)", garageIDs(g), want, d)
	}
	var raw struct {
		Cars []map[string]json.RawMessage `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for i, m := range raw.Cars {
		for _, k := range []string{"id", "name", "brand", "year_introduced", "photo_url", "learned_at", "is_extra"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("car %d lacks %q: %s", i, k, rec.Body)
			}
		}
	}
	wantAt := map[int64]time.Time{a: *garageAt(10, 0), b: *garageAt(11, 0), c: *garageAt(12, 0)}
	for _, car := range g.Cars {
		if car.Name == "" || car.Brand != "Chevrolet" || car.Year == 0 {
			t.Fatalf("incomplete %+v", car)
		}
		if !strings.HasPrefix(car.PhotoURL, "/photos/") {
			t.Fatalf("photo_url %q", car.PhotoURL)
		}
		if !strings.HasSuffix(car.LearnedAt, "Z") {
			t.Fatalf("learned_at not UTC: %q", car.LearnedAt)
		}
		got, err := time.Parse(time.RFC3339, car.LearnedAt)
		if err != nil || !got.Equal(wantAt[car.ID]) {
			t.Fatalf("learned_at %q (%v), want %v", car.LearnedAt, err, wantAt[car.ID])
		}
		if car.IsExtra != (car.ID == b) {
			t.Fatalf("is_extra of %d = %v", car.ID, car.IsExtra)
		}
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("content-type %q", rec.Header().Get("Content-Type"))
	}
}

func TestGarageSortRecent(t *testing.T) {
	e := newEnv(t)
	a, b, c, _ := garageSeedABCD(e)
	g, rec := garageGet(t, e, "?sort=recent")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []int64{c, b, a}; !reflect.DeepEqual(garageIDs(g), want) {
		t.Fatalf("ids %v want %v", garageIDs(g), want)
	}
}

func TestGarageSortOldest(t *testing.T) {
	e := newEnv(t)
	garageAddCar(e, "Chevrolet", "Zeta", 1990, garageAt(10, 0), false)
	garageAddCar(e, "Chevrolet", "Beta", 1955, garageAt(11, 0), false)
	garageAddCar(e, "Chevrolet", "Alpha", 1990, garageAt(12, 0), false)
	garageAddCar(e, "Chevrolet", "Omega", 2010, garageAt(13, 0), false)
	g, rec := garageGet(t, e, "?sort=oldest")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []string{"Beta", "Alpha", "Zeta", "Omega"}; !reflect.DeepEqual(garageNames(g), want) {
		t.Fatalf("names %v want %v", garageNames(g), want)
	}
	if g.Cars[0].Year != 1955 || g.Cars[3].Year != 2010 {
		t.Fatalf("years %+v", g.Cars)
	}
}

func TestGarageSortOldestTieByID(t *testing.T) {
	e := newEnv(t)
	first := garageAddCar(e, "Chevrolet", "Same", 1990, garageAt(12, 0), false)
	second := garageAddCar(e, "Chevrolet", "Same", 1990, garageAt(10, 0), false)
	g, _ := garageGet(t, e, "?sort=oldest")
	if want := []int64{first, second}; !reflect.DeepEqual(garageIDs(g), want) {
		t.Fatalf("ids %v want %v", garageIDs(g), want)
	}
}

func TestGarageSortAZ(t *testing.T) {
	e := newEnv(t)
	garageAddCar(e, "Chevrolet", "impala", 1960, garageAt(10, 0), false)
	garageAddCar(e, "Chevrolet", "Camaro", 1967, garageAt(11, 0), false)
	garageAddCar(e, "Chevrolet", "Bel Air", 1950, garageAt(12, 0), false)
	g, rec := garageGet(t, e, "?sort=az")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []string{"Bel Air", "Camaro", "impala"}; !reflect.DeepEqual(garageNames(g), want) {
		t.Fatalf("names %v want %v", garageNames(g), want)
	}
}

func TestGarageBadSort(t *testing.T) {
	e := newEnv(t)
	garageSeedABCD(e)
	rec := e.do("GET", "/api/garage?sort=price", nil)
	if rec.Code != 400 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var eb struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &eb); err != nil {
		t.Fatal(err)
	}
	if eb.Error.Code != "bad_request" || eb.Error.Message == "" {
		t.Fatalf("body %s", rec.Body)
	}
}

func TestGarageBrandFilter(t *testing.T) {
	e := newEnv(t)
	garageAddCar(e, "Chevrolet", "Camaro", 1967, garageAt(10, 0), false)
	garageAddCar(e, "Cadillac", "Eldorado", 1953, garageAt(11, 0), false)
	garageAddCar(e, "Chevrolet", "Bel Air", 1950, garageAt(12, 0), false)
	g, rec := garageGet(t, e, "?brand=Chevrolet&sort=az")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if want := []string{"Bel Air", "Camaro"}; !reflect.DeepEqual(garageNames(g), want) {
		t.Fatalf("names %v want %v", garageNames(g), want)
	}
	g, _ = garageGet(t, e, "?brand=Chevrolet")
	if want := []string{"Bel Air", "Camaro"}; !reflect.DeepEqual(garageNames(g), want) {
		t.Fatalf("recent names %v want %v", garageNames(g), want)
	}
	g, _ = garageGet(t, e, "?brand=chevrolet")
	if len(g.Cars) != 0 {
		t.Fatalf("brand match must be exact, got %v", garageNames(g))
	}
}

func TestGarageUnknownBrandEmpty(t *testing.T) {
	e := newEnv(t)
	garageAddCar(e, "Chevrolet", "Camaro", 1967, garageAt(10, 0), false)
	garageAddCar(e, "Saturn", "Sky", 2006, nil, false)
	rec := e.do("GET", "/api/garage?brand=Saturn", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw["cars"])) != "[]" {
		t.Fatalf("cars = %s", raw["cars"])
	}
}

func TestGarageBrandsList(t *testing.T) {
	e := newEnv(t)
	garageAddCar(e, "Pontiac", "GTO", 1964, garageAt(10, 0), false)
	garageAddCar(e, "Chevrolet", "Camaro", 1967, garageAt(11, 0), false)
	garageAddCar(e, "Chevrolet", "Bel Air", 1950, garageAt(12, 0), false)
	garageAddCar(e, "Buick", "Riviera", 1963, garageAt(13, 0), false)
	garageAddCar(e, "Saturn", "Sky", 2006, nil, false)
	want := []string{"Buick", "Chevrolet", "Pontiac"}
	for _, q := range []string{"?brand=Pontiac", "", "?brand=Nothing"} {
		g, rec := garageGet(t, e, q)
		if rec.Code != 200 {
			t.Fatalf("%q status %d", q, rec.Code)
		}
		if !reflect.DeepEqual(g.Brands, want) {
			t.Fatalf("%q brands %v want %v", q, g.Brands, want)
		}
	}
}

func TestGarageCounts(t *testing.T) {
	e := newEnv(t)
	first := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	garageAddCar(e, "Chevrolet", "Camaro", 1967, &first, false)
	garageAddCar(e, "Chevrolet", "Bel Air", 1950, garageAt(12, 0), false)
	garageAddCar(e, "Pontiac", "GTO", 1964, garageAt(9, 0), false)
	for i := 0; i < 7; i++ {
		garageAddCar(e, "Buick", fmt.Sprintf("Unlearned %d", i), 1960+i, nil, false)
	}
	g, rec := garageGet(t, e, "?brand=Chevrolet")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if g.LearnedCount != 3 || g.CatalogCount != 10 {
		t.Fatalf("counts %d of %d: %s", g.LearnedCount, g.CatalogCount, rec.Body)
	}
	if g.FirstLearnedAt == nil || *g.FirstLearnedAt != "2026-12-01T08:00:00Z" {
		t.Fatalf("first_learned_at %v", g.FirstLearnedAt)
	}
	if len(g.Cars) != 2 {
		t.Fatalf("cars %v", garageNames(g))
	}
}

func TestGarageEmpty(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 5; i++ {
		garageAddCar(e, "Chevrolet", fmt.Sprintf("Car %d", i), 1960+i, nil, false)
	}
	rec := e.do("GET", "/api/garage", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"cars": "[]", "brands": "[]", "learned_count": "0", "catalog_count": "5", "first_learned_at": "null"}
	for k, v := range want {
		if got := strings.TrimSpace(string(raw[k])); got != v {
			t.Fatalf("%s = %q want %q (body %s)", k, got, v, rec.Body)
		}
	}
}
