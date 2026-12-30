package acceptance_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	project = "ddacceptance"
	baseURL = "http://localhost:8080"
)

func repoRoot(t testing.TB) string {
	_, f, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(f), "..", ".."))
}

func needTool(t testing.TB, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not installed", name)
	}
}

func needDocker(t testing.TB) {
	t.Helper()
	needTool(t, "docker")
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skipf("docker daemon unavailable: %v", err)
	}
}

func run(t testing.TB, dir string, timeout time.Duration, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

func compose(t testing.TB, timeout time.Duration, args ...string) (string, error) {
	t.Helper()
	a := append([]string{"compose", "-p", project}, args...)
	return run(t, repoRoot(t), timeout, "docker", a...)
}

func getBody(url string) (int, http.Header, []byte, error) {
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b, err
}

func waitStatus(url string, want int, d time.Duration) error {
	deadline := time.Now().Add(d)
	var last string
	for time.Now().Before(deadline) {
		code, _, _, err := getBody(url)
		if err == nil && code == want {
			return nil
		}
		if err != nil {
			last = err.Error()
		} else {
			last = fmt.Sprintf("status %d", code)
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("%s never returned %d (last: %s)", url, want, last)
}

// ---- shared compose stack, brought up once from clean volumes ----

var (
	stackOnce sync.Once
	stackErr  error
	upTime    time.Duration

	popOnce sync.Once
	popErr  error
)

func ensureStack(t testing.TB) {
	t.Helper()
	needDocker(t)
	stackOnce.Do(func() {
		_, _ = compose(t, 5*time.Minute, "--profile", "tools", "down", "-v", "--remove-orphans")
		if out, err := compose(t, 15*time.Minute, "build"); err != nil {
			stackErr = fmt.Errorf("compose build: %v\n%s", err, out)
			return
		}
		start := time.Now()
		if out, err := compose(t, 5*time.Minute, "up", "-d"); err != nil {
			stackErr = fmt.Errorf("compose up: %v\n%s", err, out)
			return
		}
		if err := waitStatus(baseURL+"/healthz", 200, 120*time.Second); err != nil {
			stackErr = err
			return
		}
		upTime = time.Since(start)
	})
	if stackErr != nil {
		t.Fatal(stackErr)
	}
}

func ensurePopulated(t testing.TB) {
	t.Helper()
	ensureStack(t)
	popOnce.Do(func() {
		if err := waitStatus(baseURL+"/readyz", 200, 60*time.Second); err != nil {
			popErr = err
			return
		}
		out, err := compose(t, 5*time.Minute, "run", "--rm", "populate", "--provider", "fixture")
		if err != nil {
			popErr = fmt.Errorf("populate: %v\n%s", err, out)
		}
	})
	if popErr != nil {
		t.Fatal(popErr)
	}
}

func TestMain(m *testing.M) {
	code := m.Run()
	if _, err := exec.LookPath("docker"); err == nil {
		c := exec.Command("docker", "compose", "-p", project, "--profile", "tools", "down", "-v", "--remove-orphans")
		_, f, _, _ := runtime.Caller(0)
		c.Dir = filepath.Clean(filepath.Join(filepath.Dir(f), "..", ".."))
		_ = c.Run()
		_ = exec.Command("docker", "rmi", "-f", "dd-acceptance-image").Run()
	}
	os.Exit(code)
}

// ---- AC-15 ----

func TestDockerfileBuildsSingleImageWithGoServiceAndFrontEnd(t *testing.T) {
	needDocker(t)
	root := repoRoot(t)

	df, err := os.ReadFile(filepath.Join(root, "Dockerfile"))
	if err != nil {
		t.Fatalf("root Dockerfile: %v", err)
	}
	if n := strings.Count(strings.ToUpper("\n"+string(df)), "\nFROM "); n < 3 {
		t.Errorf("Dockerfile has %d stages, want a multi-stage build", n)
	}
	if !strings.Contains(string(df), "pnpm") {
		t.Error("Dockerfile does not use pnpm to build the front end")
	}

	if out, err := run(t, root, 15*time.Minute, "docker", "build", "-t", "dd-acceptance-image", "."); err != nil {
		t.Fatalf("docker build failed: %v\n%s", err, out)
	}

	// No nginx anywhere in the final image filesystem.
	out, err := run(t, root, time.Minute, "docker", "create", "--name", "dd-acceptance-export", "dd-acceptance-image")
	if err != nil {
		t.Fatalf("docker create: %v\n%s", err, out)
	}
	defer func() { _ = exec.Command("docker", "rm", "-f", "dd-acceptance-export").Run() }()
	cmd := exec.Command("docker", "export", "dd-acceptance-export")
	pipe, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(pipe)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		if strings.Contains(strings.ToLower(h.Name), "nginx") {
			t.Errorf("final image contains %q", h.Name)
		}
	}
	_, _ = io.Copy(io.Discard, pipe)
	_ = cmd.Wait()

	// Start the image (database unreachable) and check /healthz and /.
	cid, err := run(t, root, time.Minute, "docker", "run", "-d", "--rm", "-p", "127.0.0.1::8080",
		"-e", "DATABASE_URL=postgres://x:x@127.0.0.1:1/x?sslmode=disable", "dd-acceptance-image")
	if err != nil {
		t.Fatalf("docker run: %v\n%s", err, cid)
	}
	cid = strings.TrimSpace(cid)
	defer func() { _ = exec.Command("docker", "rm", "-f", cid).Run() }()
	portOut, err := run(t, root, time.Minute, "docker", "port", cid, "8080/tcp")
	if err != nil {
		t.Fatalf("docker port: %v\n%s", err, portOut)
	}
	line := strings.TrimSpace(strings.Split(portOut, "\n")[0])
	base := "http://" + line
	if err := waitStatus(base+"/healthz", 200, 30*time.Second); err != nil {
		logs, _ := run(t, root, time.Minute, "docker", "logs", cid)
		t.Fatalf("%v\n%s", err, logs)
	}
	code, hdr, body, err := getBody(base + "/")
	if err != nil || code != 200 {
		t.Fatalf("GET / = %d, %v", code, err)
	}
	if !strings.HasPrefix(hdr.Get("Content-Type"), "text/html") {
		t.Errorf("GET / content type %q", hdr.Get("Content-Type"))
	}
	if !bytes.Contains(bytes.ToLower(body), []byte("id=\"root\"")) {
		t.Errorf("GET / is not the built index.html: %.200s", body)
	}
}

// ---- AC-16 ----

func TestComposeUpBringsUpAppAndPostgres(t *testing.T) {
	ensureStack(t)
	if upTime > 120*time.Second {
		t.Errorf("stack took %v to become healthy, want <= 120s", upTime)
	}
	out, err := compose(t, time.Minute, "ps", "--status", "running", "--format", "json")
	if err != nil {
		t.Fatalf("compose ps: %v\n%s", err, out)
	}
	running := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		var rows []map[string]any
		if strings.HasPrefix(l, "[") {
			_ = json.Unmarshal([]byte(l), &rows)
		} else {
			var m map[string]any
			if json.Unmarshal([]byte(l), &m) == nil {
				rows = append(rows, m)
			}
		}
		for _, r := range rows {
			if s, ok := r["Service"].(string); ok {
				running[s] = true
			}
		}
	}
	if !running["db"] || !running["app"] {
		t.Errorf("running services = %v, want db and app", running)
	}
	if running["populate"] {
		t.Error("populate must not be started by docker compose up")
	}
	// Migrations applied: readiness is gated on them.
	if err := waitStatus(baseURL+"/readyz", 200, 60*time.Second); err != nil {
		t.Error(err)
	}
	if code, _, _, err := getBody(baseURL + "/healthz"); err != nil || code != 200 {
		t.Errorf("healthz = %d, %v", code, err)
	}
}

// ---- AC-17 ----

func TestPopulateRunsAgainstComposeStack(t *testing.T) {
	ensurePopulated(t)
	code, _, body, err := getBody(baseURL + "/api/today")
	if err != nil || code != 200 {
		t.Fatalf("GET /api/today = %d, %v", code, err)
	}
	var today struct {
		State string `json:"state"`
		Car   *struct {
			Name     string `json:"name"`
			PhotoURL string `json:"photo_url"`
		} `json:"car"`
	}
	if err := json.Unmarshal(body, &today); err != nil {
		t.Fatalf("decode: %v\n%s", err, body)
	}
	if today.State != "waiting" || today.Car == nil {
		t.Fatalf("today = %s, want waiting with a car", body)
	}
	if !strings.HasPrefix(today.Car.PhotoURL, "/photos/") {
		t.Fatalf("photo_url = %q", today.Car.PhotoURL)
	}
	pc, _, pb, err := getBody(baseURL + today.Car.PhotoURL)
	if err != nil || pc != 200 || len(pb) == 0 {
		t.Errorf("photo GET = %d, %d bytes, %v", pc, len(pb), err)
	}
}

// ---- AC-18 ----

func TestPlaywrightLearnTodaysCarPasses(t *testing.T) {
	needTool(t, "pnpm")
	ensurePopulated(t)
	dir := filepath.Join(repoRoot(t), "e2e")
	if out, err := run(t, dir, 10*time.Minute, "pnpm", "install", "--frozen-lockfile"); err != nil {
		t.Fatalf("pnpm install: %v\n%s", err, out)
	}
	_, _ = run(t, dir, 10*time.Minute, "pnpm", "exec", "playwright", "install", "--with-deps", "chromium")

	cmd := exec.Command("pnpm", "test", "--reporter=json")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "BASE_URL="+baseURL, "CI=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("pnpm test failed: %v\n%s\n%s", err, stdout.String(), stderr.String())
	}
	s := stdout.String()
	i := strings.Index(s, "{")
	if i < 0 {
		t.Fatalf("no JSON report: %s", s)
	}
	var rep struct {
		Stats struct {
			Expected   int `json:"expected"`
			Unexpected int `json:"unexpected"`
			Flaky      int `json:"flaky"`
			Skipped    int `json:"skipped"`
		} `json:"stats"`
	}
	if err := json.NewDecoder(strings.NewReader(s[i:])).Decode(&rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, s)
	}
	if rep.Stats.Expected != 1 || rep.Stats.Unexpected != 0 || rep.Stats.Flaky != 0 || rep.Stats.Skipped != 0 {
		t.Errorf("stats = %+v, want exactly one passing test", rep.Stats)
	}
	if !strings.Contains(s, "@learn-todays-car") {
		t.Error("the test is not tagged @learn-todays-car")
	}
}
