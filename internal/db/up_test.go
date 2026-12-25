package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errFake = errors.New("fake failure")

// fakeConn is a conn that records statements and fails any whose text, or
// whose label for Begin and Commit, contains fail.
type fakeConn struct {
	fail string
	done bool
	log  []string
}

func (f *fakeConn) hit(label string) error {
	f.log = append(f.log, label)
	if f.fail != "" && strings.Contains(label, f.fail) {
		return errFake
	}
	return nil
}

func (f *fakeConn) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, f.hit(sql)
}

func (f *fakeConn) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return fakeRow{done: f.done, err: f.hit("check")}
}

func (f *fakeConn) Begin(context.Context) (pgx.Tx, error) {
	if err := f.hit("begin"); err != nil {
		return nil, err
	}
	return fakeTx{f: f}, nil
}

type fakeRow struct {
	done bool
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	*dest[0].(*bool) = r.done
	return r.err
}

type fakeTx struct {
	pgx.Tx
	f *fakeConn
}

func (t fakeTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, t.f.hit(sql)
}
func (t fakeTx) Commit(context.Context) error   { return t.f.hit("commit") }
func (t fakeTx) Rollback(context.Context) error { return nil }

var testMigrations = []migration{
	{version: 1, name: "0001_a.sql", sql: "CREATE a"},
	{version: 2, name: "0002_b.sql", sql: "CREATE b"},
}

func TestUp(t *testing.T) {
	f := &fakeConn{}
	n, err := up(context.Background(), f, testMigrations)
	if err != nil || n != 2 {
		t.Fatalf("up = %d, %v; want 2, nil", n, err)
	}
	f = &fakeConn{done: true}
	n, err = up(context.Background(), f, testMigrations)
	if err != nil || n != 0 {
		t.Fatalf("up with all applied = %d, %v; want 0, nil", n, err)
	}
}

func TestUpFailures(t *testing.T) {
	for _, fail := range []string{
		"pg_advisory_lock", "CREATE TABLE", "check", "begin",
		"CREATE a", "INSERT", "commit", "pg_advisory_unlock",
	} {
		t.Run(fail, func(t *testing.T) {
			f := &fakeConn{fail: fail}
			if _, err := up(context.Background(), f, testMigrations); !errors.Is(err, errFake) {
				t.Errorf("up error = %v, want errFake", err)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	ok := fstest.MapFS{
		"m/0002_b.sql": {Data: []byte("b")},
		"m/0001_a.sql": {Data: []byte("a")},
	}
	ms, err := load(ok, "m")
	if err != nil || len(ms) != 2 || ms[0].version != 1 || ms[1].sql != "b" {
		t.Fatalf("load = %+v, %v", ms, err)
	}
	for name, fsys := range map[string]fstest.MapFS{
		"no underscore": {"m/0001.sql": {}},
		"not sql":       {"m/0001_a.txt": {}},
		"bad version":   {"m/x_a.sql": {}},
	} {
		if _, err := load(fsys, "m"); err == nil {
			t.Errorf("load with %s returned nil", name)
		}
	}
	if _, err := load(ok, "missing"); err == nil {
		t.Error("load of a missing dir returned nil")
	}
}

func TestEmbeddedMigrationsLoad(t *testing.T) {
	ms, err := load(migrationFS, "migrations")
	if err != nil || len(ms) == 0 || ms[0].version != 1 {
		t.Fatalf("embedded migrations = %+v, %v", ms, err)
	}
}
