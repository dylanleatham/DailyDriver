package catalog_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

func TestParseSort(t *testing.T) {
	for in, want := range map[string]catalog.Sort{"": catalog.SortRecent, "recent": catalog.SortRecent, "oldest": catalog.SortOldest, "az": catalog.SortAZ} {
		got, err := catalog.ParseSort(in)
		if err != nil || got != want {
			t.Errorf("%q: %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"AZ", "Recent", "name", " az"} {
		if _, err := catalog.ParseSort(in); !errors.Is(err, catalog.ErrBadSort) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func lc(id int64, name, brand string, year int, day int) catalog.LearnedCar {
	return catalog.LearnedCar{
		Car:       catalog.Car{ID: id, Name: name, Brand: brand, YearIntroduced: year},
		LearnedAt: time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC),
	}
}

func ids(v catalog.GarageView) []int64 {
	out := []int64{}
	for _, c := range v.Cars {
		out = append(out, c.ID)
	}
	return out
}

func TestBuildGarageSortAndFilter(t *testing.T) {
	all := []catalog.LearnedCar{
		lc(1, "beta", "Zed", 2000, 3),
		lc(2, "Alpha", "Ace", 1990, 1),
		lc(3, "alpha", "Zed", 1990, 1),
		lc(4, "Gamma", "Ace", 1990, 2),
		lc(5, "alpha", "Ace", 1990, 3),
	}
	tests := []struct {
		name string
		q    catalog.GarageQuery
		want []int64
	}{
		{"default is recent, ties by id desc", catalog.GarageQuery{}, []int64{5, 1, 4, 3, 2}},
		{"recent explicit", catalog.GarageQuery{Sort: catalog.SortRecent}, []int64{5, 1, 4, 3, 2}},
		{"oldest: year, lower name, id", catalog.GarageQuery{Sort: catalog.SortOldest}, []int64{2, 3, 5, 4, 1}},
		{"az: lower name, id", catalog.GarageQuery{Sort: catalog.SortAZ}, []int64{2, 3, 5, 1, 4}},
		{"brand filter", catalog.GarageQuery{Brand: "Ace", Sort: catalog.SortAZ}, []int64{2, 5, 4}},
		{"brand is case-sensitive", catalog.GarageQuery{Brand: "ace"}, []int64{}},
		{"unknown brand", catalog.GarageQuery{Brand: "Nope"}, []int64{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := append([]catalog.LearnedCar(nil), all...)
			v := catalog.BuildGarage(all, tc.q, 42)
			if got := ids(v); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ids = %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(all, orig) {
				t.Error("input modified")
			}
			if !reflect.DeepEqual(v.Brands, []string{"Ace", "Zed"}) || v.LearnedCount != 5 || v.CatalogCount != 42 {
				t.Errorf("counts ignore filter: %+v", v)
			}
			if v.FirstLearnedAt == nil || !v.FirstLearnedAt.Equal(all[1].LearnedAt) {
				t.Errorf("first = %v", v.FirstLearnedAt)
			}
		})
	}
}

func TestBuildGarageEmpty(t *testing.T) {
	v := catalog.BuildGarage(nil, catalog.GarageQuery{Brand: "x"}, 7)
	if v.Cars == nil || v.Brands == nil || len(v.Cars) != 0 || len(v.Brands) != 0 {
		t.Errorf("want non-nil empty slices: %+v", v)
	}
	if v.FirstLearnedAt != nil || v.LearnedCount != 0 || v.CatalogCount != 7 {
		t.Errorf("got %+v", v)
	}
}
