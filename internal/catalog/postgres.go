package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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

// todayRow is the locked today_state row.
type todayRow struct {
	carID    *int64
	knownFor *int64
	knownIDs []int64
}

func knownIDs(known []KnownCar) []int64 {
	ids := make([]int64, 0, len(known))
	for _, k := range known {
		ids = append(ids, k.ID)
	}
	return ids
}

// storedKnown loads the stored ids in stored order, dropping any no longer learned.
func (p *Postgres) storedKnown(ctx context.Context, tx pgx.Tx, shown Car, ids []int64) ([]KnownCar, error) {
	out := []KnownCar{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, "SELECT "+carColumns+`
		FROM unnest($1::bigint[]) WITH ORDINALITY AS k(id, ord)
		JOIN cars c ON c.id = k.id
		JOIN learned_cars l ON l.car_id = c.id
		ORDER BY k.ord`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, KnownCar{Car: c, Reason: Reason(shown, c)})
	}
	return out, rows.Err()
}

// view returns car in state. The stored known set is used when it was ranked
// for car; otherwise the set is ranked now and stored.
func (p *Postgres) view(ctx context.Context, tx pgx.Tx, car Car, state State, row todayRow) (Today, error) {
	var known []KnownCar
	var err error
	if row.knownFor != nil && *row.knownFor == car.ID {
		known, err = p.storedKnown(ctx, tx, car, row.knownIDs)
	} else if known, err = p.knownCars(ctx, tx, car); err == nil {
		_, err = tx.Exec(ctx, "UPDATE today_state SET known_car_ids = $1, known_for_car_id = $2 WHERE id = 1", knownIDs(known), car.ID)
	}
	if err != nil {
		return Today{}, err
	}
	return Today{State: state, Car: &car, KnownCars: known}, nil
}

// lockState locks the today_state row and returns it.
func lockState(ctx context.Context, tx pgx.Tx) (todayRow, error) {
	var r todayRow
	err := tx.QueryRow(ctx, "SELECT car_id, known_for_car_id, known_car_ids FROM today_state WHERE id = 1 FOR UPDATE").
		Scan(&r.carID, &r.knownFor, &r.knownIDs)
	return r, err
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
		row, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		id := row.carID
		now := p.clock.Now()
		if id != nil {
			car, err := p.car(ctx, tx, *id)
			if err != nil {
				return err
			}
			var learnedAt time.Time
			err = tx.QueryRow(ctx, "SELECT learned_at FROM learned_cars WHERE car_id = $1", *id).Scan(&learnedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				out, err = p.view(ctx, tx, car, StateWaiting, row)
				return err
			}
			if err != nil {
				return err
			}
			if !p.pacificDate(learnedAt).Before(p.pacificDate(now)) {
				out, err = p.view(ctx, tx, car, StateLearned, row)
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
		car, err := p.car(ctx, tx, picked)
		if err != nil {
			return err
		}
		known, err := p.knownCars(ctx, tx, car)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE today_state SET car_id = $1, offered_at = $2, known_car_ids = $3, known_for_car_id = $1 WHERE id = 1",
			picked, now, knownIDs(known)); err != nil {
			return err
		}
		out = Today{State: StateWaiting, Car: &car, KnownCars: known}
		return nil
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
		row, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		id := row.carID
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
		out, err = p.view(ctx, tx, car, StateLearned, row)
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

// CatalogCount returns how many cars the catalog holds, learned or not.
func (p *Postgres) CatalogCount(ctx context.Context) (int, error) {
	var n int
	if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM cars").Scan(&n); err != nil {
		return 0, fmt.Errorf("catalog: catalog count: %w", err)
	}
	return n, nil
}
