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
type Today struct {
	State State
	Car   *Car
	// IsExtra is true when the car shown was pulled as an extra.
	IsExtra bool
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
	// ErrCarWaiting means PullExtra was refused: a car is waiting or none was
	// offered yet.
	ErrCarWaiting = errors.New("catalog: a car is waiting")
)

// ExtraPuller pulls an extra car once today's car is learned.
type ExtraPuller interface {
	PullExtra(ctx context.Context) (Today, error)
}

// Store is the catalog the API reads and writes.
type Store interface {
	Today(ctx context.Context) (Today, error)
	MarkLearned(ctx context.Context, carID int64) (Today, error)
	Garage(ctx context.Context) ([]LearnedCar, error)
}
