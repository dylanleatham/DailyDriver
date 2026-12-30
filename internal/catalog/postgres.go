package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres is the Store backed by Postgres. The waiting car lives in the
// single today_state row, which every call locks with FOR UPDATE.
type Postgres struct {
	pool *pgxpool.Pool
}

var (
	_ Store       = (*Postgres)(nil)
	_ ExtraPuller = (*Postgres)(nil)
)

// NewPostgres returns a Store on pool.
func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

const carColumns = "c.id, c.name, c.brand, c.year_introduced, c.photo_key"

func scanCar(row pgx.Row) (Car, error) {
	var c Car
	err := row.Scan(&c.ID, &c.Name, &c.Brand, &c.YearIntroduced, &c.PhotoKey)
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

// lockState locks the today_state row and returns the waiting car id, if any,
// and whether it is an extra.
func lockState(ctx context.Context, tx pgx.Tx) (*int64, bool, error) {
	var id *int64
	var extra bool
	err := tx.QueryRow(ctx, "SELECT car_id, is_extra FROM today_state WHERE id = 1 FOR UPDATE").Scan(&id, &extra)
	return id, extra, err
}

// Today returns today's car, choosing a random unlearned one on first call.
func (p *Postgres) Today(ctx context.Context) (Today, error) {
	var out Today
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		id, extra, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		if id == nil {
			var picked int64
			err := tx.QueryRow(ctx, `SELECT id FROM cars
				WHERE id NOT IN (SELECT car_id FROM learned_cars)
				ORDER BY random() LIMIT 1`).Scan(&picked)
			if errors.Is(err, pgx.ErrNoRows) {
				out = Today{State: StateEmpty}
				return nil
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE today_state SET car_id = $1, offered_at = now(), is_extra = false WHERE id = 1", picked); err != nil {
				return err
			}
			id = &picked
			extra = false
		}
		car, err := p.car(ctx, tx, *id)
		if err != nil {
			return err
		}
		learned, err := p.isLearned(ctx, tx, *id)
		if err != nil {
			return err
		}
		out = Today{State: StateWaiting, Car: &car, IsExtra: extra}
		if learned {
			out.State = StateLearned
		}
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
		id, extra, err := lockState(ctx, tx)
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
		if _, err := tx.Exec(ctx, "INSERT INTO learned_cars (car_id, learned_at, is_extra) VALUES ($1, now(), $2)", carID, extra); err != nil {
			return err
		}
		car, err := p.car(ctx, tx, carID)
		if err != nil {
			return err
		}
		out = Today{State: StateLearned, Car: &car, IsExtra: extra}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNoWaitingCar) || errors.Is(err, ErrNotWaitingCar) {
			return Today{}, err
		}
		return Today{}, fmt.Errorf("catalog: mark learned: %w", err)
	}
	return out, nil
}

// PullExtra makes a random unlearned car the waiting car, flagged extra. It
// returns ErrCarWaiting when a car is waiting or none was offered yet, and the
// empty state, changing nothing, when every car is learned.
func (p *Postgres) PullExtra(ctx context.Context) (Today, error) {
	var out Today
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		id, _, err := lockState(ctx, tx)
		if err != nil {
			return err
		}
		if id == nil {
			return ErrCarWaiting
		}
		learned, err := p.isLearned(ctx, tx, *id)
		if err != nil {
			return err
		}
		if !learned {
			return ErrCarWaiting
		}
		var picked int64
		err = tx.QueryRow(ctx, `SELECT id FROM cars
			WHERE id NOT IN (SELECT car_id FROM learned_cars)
			ORDER BY random() LIMIT 1`).Scan(&picked)
		if errors.Is(err, pgx.ErrNoRows) {
			out = Today{State: StateEmpty}
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE today_state SET car_id = $1, offered_at = now(), is_extra = true WHERE id = 1", picked); err != nil {
			return err
		}
		car, err := p.car(ctx, tx, picked)
		if err != nil {
			return err
		}
		out = Today{State: StateWaiting, Car: &car, IsExtra: true}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCarWaiting) {
			return Today{}, err
		}
		return Today{}, fmt.Errorf("catalog: pull extra: %w", err)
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
		if err := rows.Scan(&lc.ID, &lc.Name, &lc.Brand, &lc.YearIntroduced, &lc.PhotoKey, &lc.LearnedAt, &lc.IsExtra); err != nil {
			return nil, fmt.Errorf("catalog: garage: %w", err)
		}
		out = append(out, lc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: garage: %w", err)
	}
	return out, nil
}
