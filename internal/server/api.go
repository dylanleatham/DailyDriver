package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

// maxBody bounds a request body.
const maxBody = 1 << 10

type carJSON struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Brand          string  `json:"brand"`
	YearIntroduced int     `json:"year_introduced"`
	PhotoURL       string  `json:"photo_url"`
	Summary        string  `json:"summary"`
	Kind           string  `json:"kind"`
	InProduction   bool    `json:"in_production"`
	NewPriceUSD    *int    `json:"new_price_usd"`
	PhotoCredit    *string `json:"photo_credit"`
	PhotoSource    *string `json:"photo_source"`
	PhotoLicense   *string `json:"photo_license"`
}

type garageCarJSON struct {
	carJSON
	LearnedAt string `json:"learned_at"`
}

type todayJSON struct {
	State catalog.State `json:"state"`
	Car   *carJSON      `json:"car"`
}

type errorBody struct {
	Error errorJSON `json:"error"`
}

type errorJSON struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func toCar(c catalog.Car) carJSON {
	return carJSON{
		ID:             c.ID,
		Name:           c.Name,
		Brand:          c.Brand,
		YearIntroduced: c.YearIntroduced,
		PhotoURL:       "/photos/" + url.PathEscape(c.PhotoKey),
		Summary:        c.Summary,
		Kind:           c.Kind,
		InProduction:   c.InProduction,
		NewPriceUSD:    c.NewPriceUSD,
		PhotoCredit:    c.PhotoCredit,
		PhotoSource:    photoSourceName(c.PhotoSourceURL),
		PhotoLicense:   c.PhotoLicense,
	}
}

// photoSourceName turns a photo source URL into a readable name (ADR-2).
func photoSourceName(raw *string) *string {
	if raw == nil || *raw == "" {
		return nil
	}
	u, err := url.Parse(*raw)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}
	for _, d := range []string{"wikimedia.org", "wikipedia.org"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			n := "Wikimedia Commons"
			return &n
		}
	}
	host = strings.TrimPrefix(host, "www.")
	return &host
}

func toToday(t catalog.Today) todayJSON {
	out := todayJSON{State: t.State}
	if t.Car != nil {
		c := toCar(*t.Car)
		out.Car = &c
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: errorJSON{Code: code, Message: msg}})
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "api error", "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

// mountAPI registers the /api/ routes.
func mountAPI(mux *http.ServeMux, cfg Config) {
	store := cfg.Store
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				writeError(w, http.StatusServiceUnavailable, "internal", "catalog unavailable")
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("GET /api/today", guard(func(w http.ResponseWriter, r *http.Request) {
		t, err := store.Today(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toToday(t))
	}))

	mux.HandleFunc("POST /api/today/learned", guard(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CarID *int64 `json:"car_id"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "body must be JSON like {\"car_id\": 1}")
			return
		}
		if body.CarID == nil || *body.CarID <= 0 {
			writeError(w, http.StatusBadRequest, "bad_request", "car_id must be a positive integer")
			return
		}
		t, err := store.MarkLearned(r.Context(), *body.CarID)
		switch {
		case errors.Is(err, catalog.ErrNoWaitingCar):
			writeError(w, http.StatusConflict, "no_waiting_car", "no car is waiting")
		case errors.Is(err, catalog.ErrNotWaitingCar):
			writeError(w, http.StatusConflict, "not_waiting_car", "that car is not the waiting car")
		case err != nil:
			internalError(w, r, err)
		default:
			writeJSON(w, http.StatusOK, toToday(t))
		}
	}))

	mux.HandleFunc("GET /api/garage", guard(func(w http.ResponseWriter, r *http.Request) {
		cars, err := store.Garage(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		out := make([]garageCarJSON, 0, len(cars))
		for _, c := range cars {
			out = append(out, garageCarJSON{
				carJSON:   toCar(c.Car),
				LearnedAt: c.LearnedAt.UTC().Format(time.RFC3339Nano),
			})
		}
		writeJSON(w, http.StatusOK, struct {
			Cars []garageCarJSON `json:"cars"`
		}{out})
	}))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such API route")
	})
}
