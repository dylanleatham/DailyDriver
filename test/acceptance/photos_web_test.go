package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanleatham/DailyDriver/internal/catalog"
	"github.com/dylanleatham/DailyDriver/internal/photos"
	"github.com/dylanleatham/DailyDriver/internal/server"
)

const secret = "TOP-SECRET-OUTSIDE-PHOTO-DIR"
const indexHTML = "<!doctype html><title>Daily Driver</title><div id=\"root\"></div><script src=\"/assets/app.js\"></script>"

type fakeStore struct {
	car     catalog.Car
	learned bool
}

func (f *fakeStore) Today(ctx context.Context) (catalog.Today, error) {
	c := f.car
	if f.learned {
		return catalog.Today{State: catalog.StateLearned, Car: &c}, nil
	}
	return catalog.Today{State: catalog.StateWaiting, Car: &c}, nil
}

func (f *fakeStore) MarkLearned(ctx context.Context, id int64) (catalog.Today, error) {
	if f.learned {
		return catalog.Today{}, catalog.ErrNoWaitingCar
	}
	if id != f.car.ID {
		return catalog.Today{}, catalog.ErrNotWaitingCar
	}
	f.learned = true
	return f.Today(ctx)
}

func (f *fakeStore) Car(context.Context, int64) (catalog.CarRecord, error) {
	return catalog.CarRecord{}, catalog.ErrNotFound
}

func (f *fakeStore) Garage(ctx context.Context) ([]catalog.LearnedCar, error) {
	if !f.learned {
		return nil, nil
	}
	return []catalog.LearnedCar{{Car: f.car}}, nil
}

type webEnv struct {
	h        http.Handler
	photoDir string
	photo    []byte
	key      string
}

func setup(t *testing.T) webEnv {
	t.Helper()
	base := t.TempDir()
	photoDir := filepath.Join(base, "photos")
	webDir := t.TempDir()
	if err := os.MkdirAll(photoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Secrets live next to, not inside, the photo directory.
	for _, n := range []string{"secret.png", "passwd"} {
		if err := os.WriteFile(filepath.Join(base, n), []byte(secret), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	photo := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0, 1, 2, 250, 255}, 50)...)
	photoName := "fixture-coupe-a-0123456789ab.png"
	if err := os.WriteFile(filepath.Join(photoDir, photoName), photo, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(webDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte(indexHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log('app');"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &fakeStore{car: catalog.Car{ID: 7, Name: "Fixture Coupe A", Brand: "Fixture", YearIntroduced: 2020, PhotoKey: photoName}}
	h := server.New(server.Config{
		Service: "dailydriver", Version: "test",
		Store: st, Photos: photos.NewDirStore(photoDir), WebDir: webDir,
	})
	return webEnv{h, photoDir, photo, photoName}
}

func do(h http.Handler, method, target string, body []byte) *httptest.ResponseRecorder {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, target, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPhotoServedAndUnknownKey404(t *testing.T) {
	e := setup(t)
	rec := do(e.h, "GET", "/photos/"+e.key, nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/") {
		t.Fatalf("content type %q", ct)
	}
	if !bytes.Equal(rec.Body.Bytes(), e.photo) {
		t.Fatal("body differs from stored file")
	}
	if rec := do(e.h, "GET", "/photos/does-not-exist", nil); rec.Code != 404 {
		t.Fatalf("unknown key status %d", rec.Code)
	}
	if rec := do(e.h, "GET", "/photos/does-not-exist.png", nil); rec.Code != 404 {
		t.Fatalf("unknown png key status %d", rec.Code)
	}
}

func TestPhotoTraversalRejected(t *testing.T) {
	e := setup(t)
	abs := "%2F" + strings.ReplaceAll(strings.TrimPrefix(filepath.Join(filepath.Dir(e.photoDir), "secret.png"), "/"), "/", "%2F")
	bad := []string{
		"..%2fsecret.png",
		"..%2Fsecret.png",
		"%2e%2e%2fsecret.png",
		"%2e%2e/secret.png",
		"%2e%2e%2f%2e%2e%2fsecret.png",
		"..%5csecret.png",
		"..%5Csecret.png",
		"a%5cb.png",
		"%2Fetc%2Fpasswd",
		abs,
		"%2e%2e",
		"..",
		"sub%2f..%2f..%2fsecret.png",
		"%00",
		e.key + "%00.png",
	}
	for _, k := range bad {
		rec := do(e.h, "GET", "/photos/"+k, nil)
		if rec.Code != 400 && rec.Code != 404 {
			t.Errorf("key %q: status %d, want 400 or 404", k, rec.Code)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("key %q leaked a file outside the photo dir", k)
		}
	}
	// A literal ../ may be cleaned or redirected by the router, but must never serve the file.
	for _, p := range []string{"/photos/../secret.png", "/photos/../../etc/passwd"} {
		rec := do(e.h, "GET", p, nil)
		if rec.Code == 200 || strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%s: status %d leaked", p, rec.Code)
		}
	}
}

func TestWebServesIndexAndAssets(t *testing.T) {
	e := setup(t)
	for _, p := range []string{"/", "/garage"} {
		rec := do(e.h, "GET", p, nil)
		if rec.Code != 200 {
			t.Fatalf("%s: status %d", p, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("%s: content type %q", p, ct)
		}
		if rec.Body.String() != indexHTML {
			t.Fatalf("%s: body is not index.html: %q", p, rec.Body.String())
		}
	}
	rec := do(e.h, "GET", "/assets/app.js", nil)
	if rec.Code != 200 || rec.Body.String() != "console.log('app');" {
		t.Fatalf("asset: %d %q", rec.Code, rec.Body.String())
	}
}

func TestAPIAndPhotosNeverAnsweredWithIndex(t *testing.T) {
	e := setup(t)
	for _, p := range []string{"/api/nope", "/api/today/extra/deep", "/photos/missing.png", "/photos/missing", "/assets/missing.js"} {
		rec := do(e.h, "GET", p, nil)
		if rec.Code != 404 {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "id=\"root\"") {
			t.Errorf("%s answered with index.html", p)
		}
	}
	rec := do(e.h, "GET", "/api/today", nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "id=\"root\"") {
		t.Fatalf("/api/today: %d", rec.Code)
	}
}

func TestHandlersTodayLearnedGaragePhotos(t *testing.T) {
	e := setup(t)
	var today struct {
		State string `json:"state"`
		Car   struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			PhotoURL string `json:"photo_url"`
		} `json:"car"`
	}
	rec := do(e.h, "GET", "/api/today", nil)
	if rec.Code != 200 {
		t.Fatalf("today %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil {
		t.Fatal(err)
	}
	if today.State != "waiting" || today.Car.ID != 7 || !strings.HasPrefix(today.Car.PhotoURL, "/photos/") {
		t.Fatalf("unexpected today %+v", today)
	}
	if rec := do(e.h, "GET", today.Car.PhotoURL, nil); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), e.photo) {
		t.Fatalf("photo via photo_url: %d", rec.Code)
	}
	rec = do(e.h, "POST", "/api/today/learned", []byte(`{"car_id":7}`))
	if rec.Code != 200 {
		t.Fatalf("learned %d %s", rec.Code, rec.Body.String())
	}
	rec = do(e.h, "POST", "/api/today/learned", []byte(`{"car_id":7}`))
	if rec.Code < 400 || rec.Code > 499 || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("second learned %d %s", rec.Code, rec.Body.String())
	}
	rec = do(e.h, "GET", "/api/garage", nil)
	var g struct {
		Cars []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"cars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || len(g.Cars) != 1 || g.Cars[0].ID != 7 || g.Cars[0].Name != "Fixture Coupe A" {
		t.Fatalf("garage %d %s", rec.Code, rec.Body.String())
	}
}
