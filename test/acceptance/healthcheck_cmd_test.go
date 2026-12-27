package acceptance_test

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// healthcheckBuild compiles cmd/server into a temp dir and returns its path.
func healthcheckBuild(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "server")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/server")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// healthcheckRun runs `server healthcheck` with PORT set and DATABASE_URL empty.
func healthcheckRun(t *testing.T, bin string, port int) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "healthcheck")
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(port), "DATABASE_URL=")
	out, err := cmd.CombinedOutput()
	t.Logf("healthcheck output: %s", out)
	return err
}

func TestHealthcheckSucceedsOn200(t *testing.T) {
	bin := healthcheckBuild(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	if err := healthcheckRun(t, bin, ln.Addr().(*net.TCPAddr).Port); err != nil {
		t.Errorf("healthcheck with /readyz 200 failed: %v", err)
	}
}

func TestHealthcheckFailsWhenNothingListens(t *testing.T) {
	bin := healthcheckBuild(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	if err := healthcheckRun(t, bin, port); err == nil {
		t.Error("healthcheck succeeded with no endpoint listening, want failure")
	}
}
