package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// CarDetail is a learned car's full record. Prices are as stored: the price
// rule belongs to the caller.
type CarDetail struct {
	LearnedCar
	Summary        string
	Kind           string
	Number         int
	NewerID        *int64
	OlderID        *int64
	InProduction   bool
	NewPriceUSD    *int
	PriceAsOf      *time.Time
	PriceSourceURL *string
	FactSources    []string
	PhotoSourceURL *string
	PhotoCredit    *string
	PhotoLicense   *string
}

// ErrCarNotFound means no car has the id, or the car is not learned.
var ErrCarNotFound = errors.New("catalog: no such learned car")

// Detailer is the optional read of one learned car's detail.
type Detailer interface {
	CarDetail(ctx context.Context, id int64) (CarDetail, error)
}

var _ Detailer = (*Postgres)(nil)

const carDetailSQL = `WITH o AS (
	SELECT car_id, learned_at, is_extra,
		row_number() OVER w AS number,
		lag(car_id) OVER w AS older_id,
		lead(car_id) OVER w AS newer_id
	FROM learned_cars
	WINDOW w AS (ORDER BY learned_at, car_id)
)
SELECT ` + carColumns + `, o.learned_at, o.is_extra, o.number, o.newer_id, o.older_id,
	c.summary, c.kind, c.in_production, c.new_price_usd, c.price_as_of,
	c.price_source_url, c.fact_sources, c.photo_source_url, c.photo_credit, c.photo_license
FROM o JOIN cars c ON c.id = o.car_id
WHERE o.car_id = $1`

// CarDetail returns a learned car with its number and neighbours in learning
// order (learned_at, then car id, ascending). It runs one read-only query.
func (p *Postgres) CarDetail(ctx context.Context, id int64) (CarDetail, error) {
	var d CarDetail
	var facts []byte
	err := p.pool.QueryRow(ctx, carDetailSQL, id).Scan(
		&d.ID, &d.Name, &d.Brand, &d.YearIntroduced, &d.PhotoKey,
		&d.LearnedAt, &d.IsExtra, &d.Number, &d.NewerID, &d.OlderID,
		&d.Summary, &d.Kind, &d.InProduction, &d.NewPriceUSD, &d.PriceAsOf,
		&d.PriceSourceURL, &facts, &d.PhotoSourceURL, &d.PhotoCredit, &d.PhotoLicense)
	if errors.Is(err, pgx.ErrNoRows) {
		return CarDetail{}, ErrCarNotFound
	}
	if err != nil {
		return CarDetail{}, fmt.Errorf("catalog: car detail: %w", err)
	}
	if err := json.Unmarshal(facts, &d.FactSources); err != nil {
		return CarDetail{}, fmt.Errorf("catalog: car detail: %w", err)
	}
	if d.FactSources == nil {
		d.FactSources = []string{}
	}
	return d, nil
}
