package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Sort is a garage ordering.
type Sort string

// The garage orderings.
const (
	SortRecent Sort = "recent"
	SortOldest Sort = "oldest"
	SortAZ     Sort = "az"
)

// ErrBadSort means a sort value is not one of the known orderings.
var ErrBadSort = errors.New("catalog: unknown sort")

// ParseSort maps a sort query value to a Sort. "" means SortRecent.
func ParseSort(s string) (Sort, error) {
	switch s {
	case "", "recent":
		return SortRecent, nil
	case "oldest":
		return SortOldest, nil
	case "az":
		return SortAZ, nil
	}
	return "", fmt.Errorf("%w: %q", ErrBadSort, s)
}

// GarageQuery selects and orders the garage.
type GarageQuery struct {
	Brand string
	Sort  Sort
}

// GarageView is the garage as the API shows it.
type GarageView struct {
	Cars           []LearnedCar
	Brands         []string
	LearnedCount   int
	CatalogCount   int
	FirstLearnedAt *time.Time
}

// Browser is the optional read side beyond Store.
type Browser interface {
	CatalogCount(ctx context.Context) (int, error)
}

func cmpID(a, b LearnedCar) int {
	switch {
	case a.ID < b.ID:
		return -1
	case a.ID > b.ID:
		return 1
	}
	return 0
}

func cmpName(a, b LearnedCar) int {
	return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
}

// BuildGarage filters, sorts and counts the learned cars. It is pure and does
// not modify all.
func BuildGarage(all []LearnedCar, q GarageQuery, catalogCount int) GarageView {
	v := GarageView{
		Cars:         []LearnedCar{},
		Brands:       []string{},
		LearnedCount: len(all),
		CatalogCount: catalogCount,
	}
	seen := map[string]bool{}
	for _, c := range all {
		if q.Brand == "" || c.Brand == q.Brand {
			v.Cars = append(v.Cars, c)
		}
		if !seen[c.Brand] {
			seen[c.Brand] = true
			v.Brands = append(v.Brands, c.Brand)
		}
		if v.FirstLearnedAt == nil || c.LearnedAt.Before(*v.FirstLearnedAt) {
			t := c.LearnedAt
			v.FirstLearnedAt = &t
		}
	}
	slices.Sort(v.Brands)
	switch q.Sort {
	case SortOldest:
		slices.SortFunc(v.Cars, func(a, b LearnedCar) int {
			if a.YearIntroduced != b.YearIntroduced {
				return a.YearIntroduced - b.YearIntroduced
			}
			if c := cmpName(a, b); c != 0 {
				return c
			}
			return cmpID(a, b)
		})
	case SortAZ:
		slices.SortFunc(v.Cars, func(a, b LearnedCar) int {
			if c := cmpName(a, b); c != 0 {
				return c
			}
			return cmpID(a, b)
		})
	default:
		slices.SortFunc(v.Cars, func(a, b LearnedCar) int {
			if c := b.LearnedAt.Compare(a.LearnedAt); c != 0 {
				return c
			}
			return cmpID(b, a)
		})
	}
	return v
}
