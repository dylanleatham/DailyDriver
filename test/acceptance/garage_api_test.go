package acceptance_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// AC-3: GET /api/garage returns the catalog size and marks each learned car as extra or not.
func TestGarageTotalAndExtra(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO cars (slug, brand, name, summary, year_introduced, kind, photo_key)
		SELECT 'garage-' || g, 'Chevrolet', 'Garage Car ' || g, 'Test data', 2000, 'coupe', 'garage-' || g || '-abcdef123456.png'
		FROM generate_series(1, 120) AS g`)
	var daily, extra int64
	daily = int64(e.count(`SELECT id FROM cars WHERE slug='garage-1'`))
	extra = int64(e.count(`SELECT id FROM cars WHERE slug='garage-2'`))
	e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, '2026-12-21T18:00:00Z', false)`, daily)
	e.exec(`INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, '2026-12-22T18:00:00Z', true)`, extra)

	rec := e.do("GET", "/api/garage", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type %q", ct)
	}
	var raw struct {
		Total *int             `json:"total_cars"`
		Cars  []map[string]any `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if raw.Total == nil || *raw.Total != 120 {
		t.Fatalf("total_cars = %v: %s", raw.Total, rec.Body)
	}
	if len(raw.Cars) != 2 {
		t.Fatalf("got %d cars: %s", len(raw.Cars), rec.Body)
	}
	seen := map[int64]bool{}
	for _, c := range raw.Cars {
		for _, k := range []string{"id", "name", "brand", "year_introduced", "photo_url", "learned_at", "extra"} {
			if _, ok := c[k]; !ok {
				t.Fatalf("car missing %q: %v", k, c)
			}
		}
		x, ok := c["extra"].(bool)
		if !ok {
			t.Fatalf("extra is not a boolean: %v", c["extra"])
		}
		id := int64(c["id"].(float64))
		seen[id] = true
		switch id {
		case extra:
			if !x {
				t.Fatalf("extra car has extra=false")
			}
		case daily:
			if x {
				t.Fatalf("daily car has extra=true")
			}
		default:
			t.Fatalf("unexpected car %d", id)
		}
	}
	if !seen[daily] || !seen[extra] {
		t.Fatalf("cars seen %v", seen)
	}
}
