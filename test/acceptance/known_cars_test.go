package acceptance_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"
)

type kcItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Year   int    `json:"year_introduced"`
	Photo  string `json:"photo_url"`
	Reason string `json:"reason"`
}

type kcToday struct {
	State string
	Car   *carJSON
	Known []kcItem
	Raw   map[string]json.RawMessage
}

var kcSeq int

// kcCar inserts a car; when learnedAt is non-empty it is also learned then.
func kcCar(e *env, brand, kind string, year int, learnedAt string) int64 {
	kcSeq++
	slug := fmt.Sprintf("kc-%d", kcSeq)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ($1,$2,$3,'Test data',$4,$5,$6)`,
		slug, brand, "Name "+slug, year, kind, slug+".jpg")
	id := int64(e.count(`SELECT id FROM cars WHERE slug=$1`, slug))
	if learnedAt != "" {
		e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, $2::timestamptz)`, id, learnedAt)
	}
	return id
}

func kcWait(e *env, id int64) {
	e.exec(`UPDATE today_state SET car_id=$1, offered_at=now() WHERE id=1`, id)
}

var kcDay = 0

// kcStamp returns a distinct, increasing learned_at timestamp.
func kcStamp() string {
	kcDay++
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(kcDay) * time.Hour).Format(time.RFC3339)
}

func kcGet(t *testing.T, e *env) kcToday {
	t.Helper()
	rec := e.do("GET", "/api/today", nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/today = %d: %s", rec.Code, rec.Body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	var out kcToday
	out.Raw = raw
	var td todayJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &td); err != nil {
		t.Fatal(err)
	}
	out.State, out.Car = td.State, td.Car
	kc, ok := raw["known_cars"]
	if !ok {
		t.Fatalf("known_cars absent: %s", rec.Body)
	}
	if string(kc) == "null" {
		t.Fatalf("known_cars is null: %s", rec.Body)
	}
	if err := json.Unmarshal(kc, &out.Known); err != nil {
		t.Fatal(err)
	}
	return out
}

func kcIDs(items []kcItem) []int64 {
	r := []int64{}
	for _, i := range items {
		r = append(r, i.ID)
	}
	return r
}

func kcExpectOrder(t *testing.T, got []kcItem, want ...int64) {
	t.Helper()
	if g := kcIDs(got); !reflect.DeepEqual(g, want) {
		t.Fatalf("known ids = %v, want %v", g, want)
	}
}

func TestKnownCarsAtMostThree(t *testing.T) {
	e := newEnv(t)
	learned := map[int64]bool{}
	for i := 0; i < 5; i++ {
		learned[kcCar(e, "Chevrolet", "truck", 1960+i, kcStamp())] = true
	}
	for i := 0; i < 4; i++ {
		kcCar(e, "Buick", "sedan", 1990+i, "")
	}
	w := kcCar(e, "Pontiac", "coupe", 1980, "")
	kcWait(e, w)
	td := kcGet(t, e)
	if td.State != "waiting" || td.Car == nil || td.Car.ID != w {
		t.Fatalf("unexpected %+v", td)
	}
	if len(td.Known) != 3 {
		t.Fatalf("len = %d", len(td.Known))
	}
	seen := map[int64]bool{}
	for _, k := range td.Known {
		if !learned[k.ID] || k.ID == td.Car.ID || seen[k.ID] {
			t.Fatalf("bad known car %d", k.ID)
		}
		seen[k.ID] = true
	}
}

func TestKnownCarsFewerThanThree(t *testing.T) {
	// Case A
	e := newEnv(t)
	a := kcCar(e, "Chevrolet", "truck", 1970, kcStamp())
	b := kcCar(e, "Buick", "sedan", 1971, kcStamp())
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	td := kcGet(t, e)
	got := kcIDs(td.Known)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	if !reflect.DeepEqual(got, []int64{a, b}) {
		t.Fatalf("case A: %v", got)
	}
	// Case B
	e = newEnv(t)
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	td = kcGet(t, e)
	if string(td.Raw["known_cars"]) != "[]" {
		t.Fatalf("case B: %s", td.Raw["known_cars"])
	}
	// Case C
	e = newEnv(t)
	kcCar(e, "Pontiac", "coupe", 1980, kcStamp())
	kcCar(e, "Buick", "coupe", 1981, kcStamp())
	td = kcGet(t, e)
	if td.State != "empty" {
		t.Fatalf("state %q", td.State)
	}
	if string(td.Raw["known_cars"]) != "[]" {
		t.Fatalf("case C: %s", td.Raw["known_cars"])
	}
}

func TestKnownCarsFields(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		VALUES ('firebird','Pontiac','Firebird','Test data',1967,'coupe','firebird.jpg')`)
	id := int64(e.count(`SELECT id FROM cars WHERE slug='firebird'`))
	e.exec(`INSERT INTO learned_cars (car_id, learned_at) VALUES ($1, now())`, id)
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	rec := e.do("GET", "/api/today", nil)
	var body struct {
		Known []map[string]any `json:"known_cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Known) != 1 {
		t.Fatalf("body %s", rec.Body)
	}
	k := body.Known[0]
	keys := []string{}
	for key := range k {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"id", "name", "photo_url", "reason", "year_introduced"}) {
		t.Fatalf("keys %v", keys)
	}
	if k["id"] != float64(id) || k["name"] != "Firebird" || k["year_introduced"] != float64(1967) ||
		k["photo_url"] != "/photos/firebird.jpg" {
		t.Fatalf("item %v", k)
	}
	if r, ok := k["reason"].(string); !ok || r == "" {
		t.Fatalf("reason %v", k["reason"])
	}
}

func TestKnownCarsBrandFirst(t *testing.T) {
	e := newEnv(t)
	kcCar(e, "Chevrolet", "coupe", 1980, kcStamp())
	kcCar(e, "Buick", "coupe", 1981, kcStamp())
	pont := kcCar(e, "Pontiac", "sedan", 1926, kcStamp())
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	td := kcGet(t, e)
	if len(td.Known) != 3 || td.Known[0].ID != pont {
		t.Fatalf("got %v", kcIDs(td.Known))
	}
}

func TestKnownCarsTypeBeforeOther(t *testing.T) {
	// Case A
	e := newEnv(t)
	chevy := kcCar(e, "Chevrolet", "truck", 1980, kcStamp())
	cad := kcCar(e, "Cadillac", "coupe", 1940, kcStamp())
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	kcExpectOrder(t, kcGet(t, e).Known, cad, chevy)
	// Case B
	e = newEnv(t)
	sedan := kcCar(e, "Pontiac", "sedan", 1980, kcStamp())
	coupe := kcCar(e, "Pontiac", "coupe", 1940, kcStamp())
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	kcExpectOrder(t, kcGet(t, e).Known, coupe, sedan)
}

func TestKnownCarsClosestYear(t *testing.T) {
	e := newEnv(t)
	y70 := kcCar(e, "Chevrolet", "truck", 1970, kcStamp())
	y78 := kcCar(e, "Chevrolet", "truck", 1978, kcStamp())
	y83 := kcCar(e, "Chevrolet", "truck", 1983, kcStamp())
	kcCar(e, "Chevrolet", "truck", 1960, kcStamp())
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	kcExpectOrder(t, kcGet(t, e).Known, y78, y83, y70)
}

func TestKnownCarsTieBreak(t *testing.T) {
	e := newEnv(t)
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	kcCar(e, "Chevrolet", "truck", 1975, "2026-12-01T10:00:00Z")
	d3 := kcCar(e, "Chevrolet", "truck", 1975, "2026-12-03T10:00:00Z")
	d2 := kcCar(e, "Chevrolet", "truck", 1975, "2026-12-02T10:00:00Z")
	d4 := kcCar(e, "Chevrolet", "truck", 1975, "2026-12-04T10:00:00Z")
	kcExpectOrder(t, kcGet(t, e).Known, d4, d3, d2)

	// equal learned_at: higher id first
	e = newEnv(t)
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	var ids []int64
	for i := 0; i < 4; i++ {
		ids = append(ids, kcCar(e, "Chevrolet", "truck", 1975, "2026-12-01T10:00:00Z"))
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
	kcExpectOrder(t, kcGet(t, e).Known, ids[0], ids[1], ids[2])
}

func TestKnownCarsBrandReason(t *testing.T) {
	e := newEnv(t)
	kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
	kcCar(e, "Pontiac", "coupe", 1980, kcStamp())
	kcCar(e, "Pontiac", "sedan", 1950, kcStamp())
	td := kcGet(t, e)
	if len(td.Known) != 2 {
		t.Fatalf("len %d", len(td.Known))
	}
	for _, k := range td.Known {
		if k.Reason != "Also a Pontiac" {
			t.Fatalf("reason %q", k.Reason)
		}
	}
}

func TestKnownCarsKindReason(t *testing.T) {
	for kind, want := range map[string]string{
		"coupe":        "Also a coupe",
		"estate wagon": "Also an estate wagon",
		"SUV":          "Also a SUV",
		"Item":         "Also an Item",
	} {
		e := newEnv(t)
		kcWait(e, kcCar(e, "Pontiac", kind, 1980, ""))
		kcCar(e, "Chevrolet", kind, 1990, kcStamp())
		td := kcGet(t, e)
		if len(td.Known) != 1 || td.Known[0].Reason != want {
			t.Fatalf("kind %q: %+v, want %q", kind, td.Known, want)
		}
	}
}

func TestKnownCarsYearReason(t *testing.T) {
	for year, want := range map[int]string{
		1979: "1 year earlier",
		1975: "5 years earlier",
		1981: "1 year later",
		1986: "6 years later",
		1980: "Same year",
	} {
		e := newEnv(t)
		kcWait(e, kcCar(e, "Pontiac", "coupe", 1980, ""))
		kcCar(e, "Chevrolet", "truck", year, kcStamp())
		td := kcGet(t, e)
		if len(td.Known) != 1 || td.Known[0].Reason != want {
			t.Fatalf("year %d: %+v, want %q", year, td.Known, want)
		}
	}
}

func TestKnownCarsNoNewRoute(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/api/known-cars", "/api/today/known"} {
		rec := e.do("GET", p, nil)
		if rec.Code != 404 {
			t.Fatalf("%s = %d", p, rec.Code)
		}
		var b struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Error.Code != "not_found" {
			t.Fatalf("%s body %s", p, rec.Body)
		}
	}
}
