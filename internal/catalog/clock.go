package catalog

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo
)

// Zone is the time zone whose calendar days drive the daily car.
const Zone = "America/Los_Angeles"

// Clock tells the time.
type Clock interface{ Now() time.Time }

// ClockFunc adapts a function to Clock.
type ClockFunc func() time.Time

// Now returns f().
func (f ClockFunc) Now() time.Time { return f() }

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns time.Now().
func (SystemClock) Now() time.Time { return time.Now() }

// Rand picks a number in [0, n).
type Rand interface{ IntN(n int) int }

// RandFunc adapts a function to Rand.
type RandFunc func(n int) int

// IntN returns f(n).
func (f RandFunc) IntN(n int) int { return f(n) }

type cryptoRand struct{}

func (cryptoRand) IntN(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(fmt.Sprintf("catalog: read random source: %v", err))
	}
	return int(v.Int64())
}

// NewRand returns a concurrency-safe source backed by crypto/rand.
func NewRand() Rand { return cryptoRand{} }

// LoadZone loads the named time zone. It never falls back to UTC.
func LoadZone(name string) (*time.Location, error) {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("catalog: load time zone %q: %w", name, err)
	}
	return loc, nil
}
