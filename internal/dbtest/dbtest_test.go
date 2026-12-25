package dbtest

import "testing"

type stop struct{ kind string }

// fakeTB turns Skip and Fatalf into panics so New can be driven past them.
type fakeTB struct{ testing.TB }

func (fakeTB) Helper()               {}
func (fakeTB) Skip(...any)           { panic(stop{"skip"}) }
func (fakeTB) Fatalf(string, ...any) { panic(stop{"fatal"}) }
func (fakeTB) Cleanup(func())        {}

func outcome(t *testing.T) (kind string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			kind = r.(stop).kind
		}
	}()
	New(fakeTB{t})
	return "returned"
}

func TestNewSkipsWithoutURL(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "")
	if got := outcome(t); got != "skip" {
		t.Errorf("New without TEST_DATABASE_URL = %s, want skip", got)
	}
}

func TestNewFailsOnBadDatabase(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "postgres://bad host:x/")
	if got := outcome(t); got != "fatal" {
		t.Errorf("New with a malformed URL = %s, want fatal", got)
	}
	t.Setenv("TEST_DATABASE_URL", "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=1")
	if got := outcome(t); got != "fatal" {
		t.Errorf("New with an unreachable server = %s, want fatal", got)
	}
}
