// Package catalog holds the car domain types and the Store the API uses.
package catalog

import (
	"context"
	"errors"
	"time"
)

// Car is a car as the API shows it.
type Car struct {
	ID             int64
	Name           string
	Brand          string
	YearIntroduced int
	PhotoKey       string
	Kind           string
}

// State is where today's car stands.
type State string

// The states of today's car.
const (
	StateWaiting State = "waiting"
	StateLearned State = "learned"
	StateEmpty   State = "empty"
)

// Today is today's car and its state. Car is nil only when State is empty.
// KnownCars holds up to three learned cars ranked for Car.
type Today struct {
	State     State
	Car       *Car
	KnownCars []KnownCar
}

// KnownCar is a learned car shown with today's car, with the reason it was
// picked.
type KnownCar struct {
	Car
	Reason string
}

// LearnedCar is a car in the garage.
type LearnedCar struct {
	Car
	LearnedAt time.Time
	IsExtra   bool
}

// Errors MarkLearned returns.
var (
	// ErrNoWaitingCar means no car is waiting: none was offered, or it is
	// already learned.
	ErrNoWaitingCar = errors.New("catalog: no waiting car")
	// ErrNotWaitingCar means the car given is not the waiting car.
	ErrNotWaitingCar = errors.New("catalog: car is not the waiting car")
)

// CarRecord is a learned car's full record as Car detail shows it.
type CarRecord struct {
	Car
	Summary        string
	Kind           string
	InProduction   bool
	NewPriceUSD    *int
	PriceAsOf      *time.Time
	PriceSourceURL *string
	PhotoSourceURL *string
	PhotoCredit    *string
	PhotoLicense   *string
	FactSources    []string
	LearnedAt      time.Time
	// Number is the 1-based position by (learned_at, car_id) ascending.
	Number  int
	NewerID *int64
	OlderID *int64
}

// ErrNotFound means the car does not exist or is not learned.
var ErrNotFound = errors.New("catalog: car not found")

// Store is the catalog the API reads and writes.
type Store interface {
	Car(ctx context.Context, id int64) (CarRecord, error)
	Today(ctx context.Context) (Today, error)
	MarkLearned(ctx context.Context, carID int64) (Today, error)
	Garage(ctx context.Context) ([]LearnedCar, error)
}
