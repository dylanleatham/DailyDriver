package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
)

// maxBody bounds a request body.
const maxBody = 1 << 10

type carJSON struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Brand          string `json:"brand"`
	YearIntroduced int    `json:"year_introduced"`
	PhotoURL       string `json:"photo_url"`
}

type garageCarJSON struct {
	carJSON
	LearnedAt string `json:"learned_at"`
	IsExtra   bool   `json:"is_extra"`
}

type garageJSON struct {
	Cars           []garageCarJSON `json:"cars"`
	Brands         []string        `json:"brands"`
	LearnedCount   int             `json:"learned_count"`
	CatalogCount   int             `json:"catalog_count"`
	FirstLearnedAt *string         `json:"first_learned_at"`
}

type todayJSON struct {
	State catalog.State `json:"state"`
	Car   *carJSON      `json:"car"`

	KnownCars []knownCarJSON `json:"known_cars"`
}

type knownCarJSON struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	YearIntroduced int    `json:"year_introduced"`
	PhotoURL       string `json:"photo_url"`
	Reason         string `json:"reason"`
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
	}
}

func toToday(t catalog.Today) todayJSON {
	out := todayJSON{State: t.State, KnownCars: make([]knownCarJSON, 0, len(t.KnownCars))}
	if t.Car != nil {
		c := toCar(*t.Car)
		out.Car = &c
	}
	for _, k := range t.KnownCars {
		out.KnownCars = append(out.KnownCars, knownCarJSON{
			ID:             k.ID,
			Name:           k.Name,
			YearIntroduced: k.YearIntroduced,
			PhotoURL:       "/photos/" + url.PathEscape(k.PhotoKey),
			Reason:         k.Reason,
		})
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
		q := r.URL.Query()
		sort, err := catalog.ParseSort(q.Get("sort"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "sort must be one of recent, oldest, az")
			return
		}
		cars, err := store.Garage(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		catalogCount := len(cars)
		if b, ok := store.(catalog.Browser); ok {
			if catalogCount, err = b.CatalogCount(r.Context()); err != nil {
				internalError(w, r, err)
				return
			}
		}
		view := catalog.BuildGarage(cars, catalog.GarageQuery{Brand: q.Get("brand"), Sort: sort}, catalogCount)
		out := garageJSON{
			Cars:         make([]garageCarJSON, 0, len(view.Cars)),
			Brands:       append([]string{}, view.Brands...),
			LearnedCount: view.LearnedCount,
			CatalogCount: view.CatalogCount,
		}
		for _, c := range view.Cars {
			out.Cars = append(out.Cars, garageCarJSON{
				carJSON:   toCar(c.Car),
				LearnedAt: c.LearnedAt.UTC().Format(time.RFC3339Nano),
				IsExtra:   c.IsExtra,
			})
		}
		if view.FirstLearnedAt != nil {
			f := view.FirstLearnedAt.UTC().Format(time.RFC3339Nano)
			out.FirstLearnedAt = &f
		}
		writeJSON(w, http.StatusOK, out)
	}))

	mux.HandleFunc("GET /api/cars/{id}", guard(carDetailHandler(store)))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such API route")
	})
}
