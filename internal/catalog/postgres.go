package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres is the Store backed by Postgres. The waiting car lives in the
// single today_state row, which every call locks with FOR UPDATE.
type Postgres struct {
	pool  *pgxpool.Pool
	clock Clock
	rand  Rand
	loc   *time.Location
}

var (
	_ Store   = (*Postgres)(nil)
	_ Browser = (*Postgres)(nil)
)

// Option configures a Postgres store.
type Option func(*Postgres)

// WithClock sets the clock. A nil clock keeps the default.
func WithClock(c Clock) Option {
	return func(p *Postgres) {
		if c != nil {
			p.clock = c
		}
	}
}

// WithRand sets the random source. A nil source keeps the default.
func WithRand(r Rand) Option {
	return func(p *Postgres) {
		if r != nil {
			p.rand = r
		}
	}
}

// WithLocation sets the zone whose calendar days count. Nil keeps the default.
func WithLocation(loc *time.Location) Option {
	return func(p *Postgres) {
		if loc != nil {
			p.loc = loc
		}
	}
}

// NewPostgres returns a Store on pool.
func NewPostgres(pool *pgxpool.Pool, opts ...Option) *Postgres {
	p := &Postgres{pool: pool, clock: SystemClock{}, rand: NewRand()}
	for _, o := range opts {
		o(p)
	}
	if p.loc == nil {
		loc, err := LoadZone(Zone)
		if err != nil {
			panic(err)
		}
		p.loc = loc
	}
	return p
}

const carColumns = "c.id, c.name, c.brand, c.year_introduced, c.photo_key, c.kind"

func scanCar(row pgx.Row) (Car, error) {
	var c Car
	err := row.Scan(&c.ID, &c.Name, &c.Brand, &c.YearIntroduced, &c.PhotoKey, &c.Kind)
	return c, err
}

func (p *Postgres) car(ctx context.Context, tx pgx.Tx, id int64) (Car, error) {
	return scanCar(tx.QueryRow(ctx, "SELECT "+carColumns+" FROM cars c WHERE c.id = $1", id))
}

func (p *Postgres) isLearned(ctx context.Context, tx pgx.Tx, id int64) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM learned_cars WHERE car_id = $1)", id).Scan(&ok)
	return ok, err
}

// knownCars returns up to three learned cars other than shown, best first:
// same brand, same kind, closest year, most recently learned, higher id.
func (p *Postgres) knownCars(ctx context.Context, tx pgx.Tx, shown Car) ([]KnownCar, error) {
	rows, err := tx.Query(ctx, "SELECT "+carColumns+`
		FROM learned_cars l JOIN cars c ON c.id = l.car_id
		WHERE c.id <> $1
		ORDER BY (c.brand = $2) DESC, (c.kind = $3) DESC,
			abs(c.year_introduced - $4) ASC, l.learned_at DESC, c.id DESC
		LIMIT 3`, shown.ID, shown.Brand, shown.Kind, shown.YearIntroduced)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnownCar{}
	for rows.Next() {
		c, err := scanCar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, KnownCar{Car: c, Reason: Reason(shown, c)})
	}
	return out, rows.Err()
}

// view returns car in state, with the known cars ranked for it.
func (p *Postgres) view(ctx context.Context, tx pgx.Tx, car Car, state State) (Today, error) {
	known, err := p.knownCars(ctx, tx, car)
	if err != nil {
		return Today{}, err
	}
	return Today{State: state, Car: &car, KnownCars: known}, nil
}

// lockState locks the today_state row and returns the waiting car id, if any.
func lockState(ctx context.Context, tx pgx.Tx) (*int64, error) {
	var id *int64
	err := tx.QueryRow(ctx, "SELECT car_id FROM today_state WHERE id = 1 FOR UPDATE").Scan(&id)
	return id, err
}

// pacificDate is t's calendar date in the store's zone, as midnight UTC so
// dates compare with Before.
func (p *Postgres) pacificDate(t time.Time) time.Time {
	y, m, d := t.In(p.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today returns today's car. A waiting car stays until learned; a new one is
// picked only once the previous car was learned on an earlier Pacific day.
func (p *Postgres) Today(ctx context.Context) (Today, error) {
	var out Today
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		id, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		now := p.clock.Now()
		if id != nil {
			car, err := p.car(ctx, tx, *id)
			if err != nil {
				return err
			}
			var learnedAt time.Time
			err = tx.QueryRow(ctx, "SELECT learned_at FROM learned_cars WHERE car_id = $1", *id).Scan(&learnedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				out, err = p.view(ctx, tx, car, StateWaiting)
				return err
			}
			if err != nil {
				return err
			}
			if !p.pacificDate(learnedAt).Before(p.pacificDate(now)) {
				out, err = p.view(ctx, tx, car, StateLearned)
				return err
			}
		}
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM cars WHERE id NOT IN (SELECT car_id FROM learned_cars)").Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			out = Today{State: StateEmpty, KnownCars: []KnownCar{}}
			return nil
		}
		idx := p.rand.IntN(n)
		if idx < 0 || idx >= n {
			return fmt.Errorf("random index %d outside [0, %d)", idx, n)
		}
		var picked int64
		if err := tx.QueryRow(ctx, `SELECT id FROM cars
			WHERE id NOT IN (SELECT car_id FROM learned_cars)
			ORDER BY id OFFSET $1 LIMIT 1`, idx).Scan(&picked); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE today_state SET car_id = $1, offered_at = $2 WHERE id = 1", picked, now); err != nil {
			return err
		}
		car, err := p.car(ctx, tx, picked)
		if err != nil {
			return err
		}
		out, err = p.view(ctx, tx, car, StateWaiting)
		return err
	})
	if err != nil {
		return Today{}, fmt.Errorf("catalog: today: %w", err)
	}
	return out, nil
}

// MarkLearned records the waiting car as learned. It returns ErrNoWaitingCar
// when no car is waiting and ErrNotWaitingCar when carID is another car.
func (p *Postgres) MarkLearned(ctx context.Context, carID int64) (Today, error) {
	var out Today
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		id, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		if id == nil {
			return ErrNoWaitingCar
		}
		learned, err := p.isLearned(ctx, tx, *id)
		if err != nil {
			return err
		}
		if learned {
			return ErrNoWaitingCar
		}
		if *id != carID {
			return ErrNotWaitingCar
		}
		if _, err := tx.Exec(ctx, "INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, $2, false)", carID, p.clock.Now()); err != nil {
			return err
		}
		car, err := p.car(ctx, tx, carID)
		if err != nil {
			return err
		}
		out, err = p.view(ctx, tx, car, StateLearned)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrNoWaitingCar) || errors.Is(err, ErrNotWaitingCar) {
			return Today{}, err
		}
		return Today{}, fmt.Errorf("catalog: mark learned: %w", err)
	}
	return out, nil
}

// Garage returns every learned car, newest first.
func (p *Postgres) Garage(ctx context.Context) ([]LearnedCar, error) {
	rows, err := p.pool.Query(ctx, "SELECT "+carColumns+`, l.learned_at, l.is_extra
		FROM learned_cars l JOIN cars c ON c.id = l.car_id
		ORDER BY l.learned_at DESC, c.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("catalog: garage: %w", err)
	}
	defer rows.Close()
	out := []LearnedCar{}
	for rows.Next() {
		var lc LearnedCar
		if err := rows.Scan(&lc.ID, &lc.Name, &lc.Brand, &lc.YearIntroduced, &lc.PhotoKey, &lc.Kind, &lc.LearnedAt, &lc.IsExtra); err != nil {
			return nil, fmt.Errorf("catalog: garage: %w", err)
		}
		out = append(out, lc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: garage: %w", err)
	}
	return out, nil
}

const carRecordSQL = `WITH l AS (
	SELECT car_id, learned_at,
		row_number() OVER w AS number,
		lag(car_id) OVER w AS older_id,
		lead(car_id) OVER w AS newer_id
	FROM learned_cars
	WINDOW w AS (ORDER BY learned_at, car_id)
)
SELECT ` + carColumns + `, c.summary, c.kind, c.in_production, c.new_price_usd, c.price_as_of,
	c.price_source_url, c.photo_source_url, c.photo_credit, c.photo_license, c.fact_sources,
	l.learned_at, l.number, l.newer_id, l.older_id
FROM l JOIN cars c ON c.id = l.car_id
WHERE l.car_id = $1`

// Car returns a learned car's full record. It returns ErrNotFound when the
// car does not exist or is not learned.
func (p *Postgres) Car(ctx context.Context, id int64) (CarRecord, error) {
	var r CarRecord
	var asOf pgtype.Date
	var sources []byte
	err := p.pool.QueryRow(ctx, carRecordSQL, id).Scan(
		&r.ID, &r.Name, &r.Brand, &r.YearIntroduced, &r.PhotoKey,
		&r.Summary, &r.Kind, &r.InProduction, &r.NewPriceUSD, &asOf,
		&r.PriceSourceURL, &r.PhotoSourceURL, &r.PhotoCredit, &r.PhotoLicense, &sources,
		&r.LearnedAt, &r.Number, &r.NewerID, &r.OlderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CarRecord{}, ErrNotFound
	}
	if err != nil {
		return CarRecord{}, fmt.Errorf("catalog: car: %w", err)
	}
	if asOf.Valid {
		t := asOf.Time.UTC()
		r.PriceAsOf = &t
	}
	r.FactSources = []string{}
	if err := json.Unmarshal(sources, &r.FactSources); err != nil {
		return CarRecord{}, fmt.Errorf("catalog: car: fact_sources: %w", err)
	}
	if r.FactSources == nil {
		r.FactSources = []string{}
	}
	return r, nil
}

// CatalogCount returns how many cars the catalog holds, learned or not.
func (p *Postgres) CatalogCount(ctx context.Context) (int, error) {
	var n int
	if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM cars").Scan(&n); err != nil {
		return 0, fmt.Errorf("catalog: catalog count: %w", err)
	}
	return n, nil
}
