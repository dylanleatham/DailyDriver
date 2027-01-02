package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

type carDetailJSON struct {
	carJSON
	Summary        string   `json:"summary"`
	Kind           string   `json:"kind"`
	LearnedAt      string   `json:"learned_at"`
	IsExtra        bool     `json:"is_extra"`
	Number         int      `json:"number"`
	NewerID        *int64   `json:"newer_id"`
	OlderID        *int64   `json:"older_id"`
	InProduction   bool     `json:"in_production"`
	NewPriceUSD    *int     `json:"new_price_usd"`
	PriceAsOf      *string  `json:"price_as_of"`
	PriceSourceURL *string  `json:"price_source_url"`
	FactSources    []string `json:"fact_sources"`
	PhotoSourceURL *string  `json:"photo_source_url"`
	PhotoCredit    *string  `json:"photo_credit"`
	PhotoLicense   *string  `json:"photo_license"`
}

// toCarDetail maps a stored detail to its JSON form. The price rule: the
// price and its date are null unless GM sells the model today and a price
// is stored.
func toCarDetail(d catalog.CarDetail) carDetailJSON {
	out := carDetailJSON{
		carJSON:        toCar(d.Car),
		Summary:        d.Summary,
		Kind:           d.Kind,
		LearnedAt:      d.LearnedAt.UTC().Format(time.RFC3339Nano),
		IsExtra:        d.IsExtra,
		Number:         d.Number,
		NewerID:        d.NewerID,
		OlderID:        d.OlderID,
		InProduction:   d.InProduction,
		PriceSourceURL: d.PriceSourceURL,
		FactSources:    append([]string{}, d.FactSources...),
		PhotoSourceURL: d.PhotoSourceURL,
		PhotoCredit:    d.PhotoCredit,
		PhotoLicense:   d.PhotoLicense,
	}
	if d.InProduction && d.NewPriceUSD != nil {
		p := *d.NewPriceUSD
		out.NewPriceUSD = &p
		if d.PriceAsOf != nil {
			s := d.PriceAsOf.UTC().Format("2006-01-02")
			out.PriceAsOf = &s
		}
	}
	return out
}

// carNotFound is the one answer for every id that is not a learned car.
func carNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "no such car")
}

func carDetailHandler(store catalog.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			carNotFound(w)
			return
		}
		det, ok := store.(catalog.Detailer)
		if !ok {
			carNotFound(w)
			return
		}
		d, err := det.CarDetail(r.Context(), id)
		switch {
		case errors.Is(err, catalog.ErrCarNotFound):
			carNotFound(w)
		case err != nil:
			internalError(w, r, err)
		default:
			writeJSON(w, http.StatusOK, toCarDetail(d))
		}
	}
}
