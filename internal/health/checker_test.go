package health

import (
	"context"
	"errors"
	"testing"
)

type databasePingerStub struct {
	pingErr error
}

func (s *databasePingerStub) PingContext(context.Context) error {
	return s.pingErr
}

type cachePingerStub struct {
	pingErr error
}

func (s *cachePingerStub) Ping(context.Context) error {
	return s.pingErr
}

func TestCheckerReturnsOKWhenDependenciesAreHealthy(t *testing.T) {
	checker := NewChecker(&databasePingerStub{}, &cachePingerStub{})

	result := checker.Check(context.Background())

	if result.Status != StatusOK {
		t.Fatalf("expected status ok, got %q", result.Status)
	}
	if result.Checks["db"] != StatusOK {
		t.Fatalf("expected db status ok, got %q", result.Checks["db"])
	}
	if result.Checks["redis"] != StatusOK {
		t.Fatalf("expected redis status ok, got %q", result.Checks["redis"])
	}
	if result.Error != "" {
		t.Fatalf("expected empty error, got %q", result.Error)
	}
}

func TestCheckerReturnsUnhealthyWhenDatabaseFails(t *testing.T) {
	checker := NewChecker(
		&databasePingerStub{pingErr: errors.New("db down")},
		&cachePingerStub{},
	)

	result := checker.Check(context.Background())

	if result.Status != StatusUnhealthy {
		t.Fatalf("expected status unhealthy, got %q", result.Status)
	}
	if result.Checks["db"] != "db down" {
		t.Fatalf("expected db error, got %q", result.Checks["db"])
	}
	if result.Checks["redis"] != StatusOK {
		t.Fatalf("expected redis ok, got %q", result.Checks["redis"])
	}
	if result.Error == "" {
		t.Fatal("expected non-empty error summary")
	}
}

func TestCheckerReturnsUnhealthyWhenRedisFails(t *testing.T) {
	checker := NewChecker(
		&databasePingerStub{},
		&cachePingerStub{pingErr: errors.New("redis timeout")},
	)

	result := checker.Check(context.Background())

	if result.Status != StatusUnhealthy {
		t.Fatalf("expected status unhealthy, got %q", result.Status)
	}
	if result.Checks["db"] != StatusOK {
		t.Fatalf("expected db ok, got %q", result.Checks["db"])
	}
	if result.Checks["redis"] != "redis timeout" {
		t.Fatalf("expected redis error, got %q", result.Checks["redis"])
	}
	if result.Error == "" {
		t.Fatal("expected non-empty error summary")
	}
}

func TestCheckerReturnsUnhealthyWhenDependenciesAreMissing(t *testing.T) {
	checker := NewChecker(nil, nil)

	result := checker.Check(context.Background())

	if result.Status != StatusUnhealthy {
		t.Fatalf("expected status unhealthy, got %q", result.Status)
	}
	if result.Checks["db"] == StatusOK || result.Checks["redis"] == StatusOK {
		t.Fatalf("expected missing dependency errors, got %+v", result.Checks)
	}
}
