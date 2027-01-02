package catalog_test

import (
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

func TestReason(t *testing.T) {
	shown := catalog.Car{Brand: "Pontiac", Kind: "coupe", YearIntroduced: 1970}
	tests := []struct {
		name  string
		shown *catalog.Car
		known catalog.Car
		want  string
	}{
		{"brand", nil, catalog.Car{Brand: "Pontiac", Kind: "coupe", YearIntroduced: 1950}, "Also a Pontiac"},
		{"kind", nil, catalog.Car{Brand: "Ford", Kind: "coupe"}, "Also a coupe"},
		{"kind vowel", &catalog.Car{Brand: "A", Kind: "estate"}, catalog.Car{Brand: "Ford", Kind: "estate"}, "Also an estate"},
		{"kind upper vowel", &catalog.Car{Brand: "A", Kind: "Estate"}, catalog.Car{Brand: "Ford", Kind: "Estate"}, "Also an Estate"},
		{"kind upper consonant", &catalog.Car{Brand: "A", Kind: "SUV"}, catalog.Car{Brand: "Ford", Kind: "SUV"}, "Also a SUV"},
		{"same year", nil, catalog.Car{Brand: "Ford", Kind: "x", YearIntroduced: 1970}, "Same year"},
		{"1 earlier", nil, catalog.Car{Brand: "Ford", Kind: "x", YearIntroduced: 1969}, "1 year earlier"},
		{"5 earlier", nil, catalog.Car{Brand: "Ford", Kind: "x", YearIntroduced: 1965}, "5 years earlier"},
		{"1 later", nil, catalog.Car{Brand: "Ford", Kind: "x", YearIntroduced: 1971}, "1 year later"},
		{"12 later", nil, catalog.Car{Brand: "Ford", Kind: "x", YearIntroduced: 1982}, "12 years later"},
		{"case sensitive", nil, catalog.Car{Brand: "pontiac", Kind: "Coupe", YearIntroduced: 1970}, "Same year"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := shown
			if tc.shown != nil {
				s = *tc.shown
			}
			if got := catalog.Reason(s, tc.known); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
