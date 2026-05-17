package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	apphealth "gotracker/internal/health"
	"gotracker/internal/order"
	"gotracker/internal/queue"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("APP_MODE", "test")
	if got := envOrDefault("APP_MODE", "dev"); got != "test" {
		t.Fatalf("expected test, got %q", got)
	}

	t.Setenv("APP_MODE", "")
	if got := envOrDefault("APP_MODE", "dev"); got != "dev" {
		t.Fatalf("expected dev fallback, got %q", got)
	}
}

func TestRedisTTLFromEnv(t *testing.T) {
	t.Setenv("REDIS_TTL", "")
	if got := redisTTLFromEnv(); got != 60*time.Second {
		t.Fatalf("expected default TTL, got %v", got)
	}

	t.Setenv("REDIS_TTL", "120")
	if got := redisTTLFromEnv(); got != 120*time.Second {
		t.Fatalf("expected 120s TTL, got %v", got)
	}

	t.Setenv("REDIS_TTL", "oops")
	if got := redisTTLFromEnv(); got != 60*time.Second {
		t.Fatalf("expected default TTL for invalid value, got %v", got)
	}

	t.Setenv("REDIS_TTL", "-5")
	if got := redisTTLFromEnv(); got != 60*time.Second {
		t.Fatalf("expected default TTL for negative value, got %v", got)
	}
}

func TestOpenDatabaseBuildsDSN(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_NAME", "gotracker")
	t.Setenv("DB_SSLMODE", "")

	oldConnect := connectPostgres
	t.Cleanup(func() {
		connectPostgres = oldConnect
	})

	var driverName string
	var gotDSN string
	connectPostgres = func(driver, dsn string) (*sqlx.DB, error) {
		driverName = driver
		gotDSN = dsn
		return nil, nil
	}

	if _, err := openDatabase(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if driverName != "postgres" {
		t.Fatalf("expected postgres driver, got %q", driverName)
	}

	wantDSN := "host=localhost port=5432 user=postgres password=secret dbname=gotracker sslmode=disable"
	if gotDSN != wantDSN {
		t.Fatalf("expected dsn %q, got %q", wantDSN, gotDSN)
	}
}

func TestOpenDatabaseReturnsConnectError(t *testing.T) {
	oldConnect := connectPostgres
	t.Cleanup(func() {
		connectPostgres = oldConnect
	})

	connectPostgres = func(string, string) (*sqlx.DB, error) {
		return nil, errors.New("connect failed")
	}

	if _, err := openDatabase(); err == nil || err.Error() != "connect failed" {
		t.Fatalf("expected connect failed error, got %v", err)
	}
}

func TestLoadEnvCallsLoader(t *testing.T) {
	oldLoad := loadDotEnv
	t.Cleanup(func() {
		loadDotEnv = oldLoad
	})

	called := 0
	loadDotEnv = func(...string) error {
		called++
		return nil
	}
	loadEnv()

	loadDotEnv = func(...string) error {
		called++
		return errors.New("missing")
	}
	loadEnv()

	if called != 2 {
		t.Fatalf("expected loader to be called twice, got %d", called)
	}
}

type redisCacheStub struct {
	closeCalls int
	closeErr   error
	pingCalls  int
	pingErr    error
}

func (s *redisCacheStub) Get(context.Context, int64) (order.Order, error) {
	return order.Order{}, nil
}

func (s *redisCacheStub) Set(context.Context, order.Order) error {
	return nil
}

func (s *redisCacheStub) Delete(context.Context, int64) error {
	return nil
}

func (s *redisCacheStub) Ping(context.Context) error {
	s.pingCalls++
	return s.pingErr
}

func (s *redisCacheStub) Close() error {
	s.closeCalls++
	return s.closeErr
}

type producerStub struct {
	closeCalls int
	closeErr   error
}

func (s *producerStub) Publish(context.Context, queue.OutboxEvent) error {
	return nil
}

func (s *producerStub) Close() error {
	s.closeCalls++
	return s.closeErr
}

type relayStub struct {
	runDone chan struct{}
}

func (s *relayStub) Run(context.Context) {
	if s.runDone != nil {
		close(s.runDone)
	}
}

type healthCheckerStub struct {
	checkCalls int
}

func (s *healthCheckerStub) Check(context.Context) apphealth.Result {
	s.checkCalls++
	return apphealth.Result{
		Status: apphealth.StatusOK,
		Checks: map[string]string{
			"db":    apphealth.StatusOK,
			"redis": apphealth.StatusOK,
		},
	}
}

type httpServerStub struct {
	listenErr     error
	shutdownErr   error
	listenCalls   int
	shutdownCalls int
}

func (s *httpServerStub) ListenAndServe() error {
	s.listenCalls++
	return s.listenErr
}

func (s *httpServerStub) Shutdown(context.Context) error {
	s.shutdownCalls++
	return s.shutdownErr
}

func TestRunStartsAPIAndClosesDependencies(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	oldLoad := loadDotEnv
	oldConnect := connectPostgres
	oldCache := newRedisCache
	oldProducer := newProducer
	oldHealthChecker := newHealthChecker
	oldRelay := newRelay
	oldServer := newHTTPServer
	t.Cleanup(func() {
		loadDotEnv = oldLoad
		connectPostgres = oldConnect
		newRedisCache = oldCache
		newProducer = oldProducer
		newHealthChecker = oldHealthChecker
		newRelay = oldRelay
		newHTTPServer = oldServer
	})

	loadCalls := 0
	loadDotEnv = func(...string) error {
		loadCalls++
		return nil
	}
	connectPostgres = func(string, string) (*sqlx.DB, error) {
		return sqlx.NewDb(db, "sqlmock"), nil
	}

	cacheStub := &redisCacheStub{}
	newRedisCache = func(string, time.Duration) redisCache {
		return cacheStub
	}

	producer := &producerStub{}
	newProducer = func(string) producerCloser {
		return producer
	}

	healthStub := &healthCheckerStub{}
	newHealthChecker = func(apphealth.DatabasePinger, apphealth.CachePinger) healthChecker {
		return healthStub
	}

	relay := &relayStub{runDone: make(chan struct{})}
	newRelay = func(queue.OutboxRepository, queue.RelayPublisher, time.Duration, int) relayRunner {
		return relay
	}

	server := &httpServerStub{listenErr: http.ErrServerClosed}
	newHTTPServer = func(http.Handler) httpServer {
		return server
	}

	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("REDIS_TTL", "90")
	t.Setenv("KAFKA_BROKER", "kafka:29092")

	if err := run(context.Background()); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	select {
	case <-relay.runDone:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected relay to be started")
	}

	if loadCalls != 1 {
		t.Fatalf("expected loadEnv once, got %d", loadCalls)
	}
	if cacheStub.closeCalls != 1 {
		t.Fatalf("expected cache close once, got %d", cacheStub.closeCalls)
	}
	if producer.closeCalls != 1 {
		t.Fatalf("expected producer close once, got %d", producer.closeCalls)
	}
	if healthStub.checkCalls != 0 {
		t.Fatalf("expected no startup health checks, got %d", healthStub.checkCalls)
	}
	if server.listenCalls != 1 {
		t.Fatalf("expected listen once, got %d", server.listenCalls)
	}
}

func TestRunReturnsDatabaseError(t *testing.T) {
	oldLoad := loadDotEnv
	oldConnect := connectPostgres
	t.Cleanup(func() {
		loadDotEnv = oldLoad
		connectPostgres = oldConnect
	})

	loadDotEnv = func(...string) error { return nil }
	connectPostgres = func(string, string) (*sqlx.DB, error) {
		return nil, errors.New("db down")
	}

	if err := run(context.Background()); err == nil || err.Error() != "db down" {
		t.Fatalf("expected db down error, got %v", err)
	}
}

func TestRunReturnsListenError(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	oldLoad := loadDotEnv
	oldConnect := connectPostgres
	oldCache := newRedisCache
	oldProducer := newProducer
	oldHealthChecker := newHealthChecker
	oldRelay := newRelay
	oldServer := newHTTPServer
	t.Cleanup(func() {
		loadDotEnv = oldLoad
		connectPostgres = oldConnect
		newRedisCache = oldCache
		newProducer = oldProducer
		newHealthChecker = oldHealthChecker
		newRelay = oldRelay
		newHTTPServer = oldServer
	})

	loadDotEnv = func(...string) error { return nil }
	connectPostgres = func(string, string) (*sqlx.DB, error) {
		return sqlx.NewDb(db, "sqlmock"), nil
	}
	newRedisCache = func(string, time.Duration) redisCache { return &redisCacheStub{} }
	newProducer = func(string) producerCloser { return &producerStub{} }
	newHealthChecker = func(apphealth.DatabasePinger, apphealth.CachePinger) healthChecker {
		return &healthCheckerStub{}
	}
	newRelay = func(queue.OutboxRepository, queue.RelayPublisher, time.Duration, int) relayRunner {
		return &relayStub{}
	}
	newHTTPServer = func(http.Handler) httpServer {
		return &httpServerStub{listenErr: errors.New("listen failed")}
	}

	if err := run(context.Background()); err == nil || err.Error() != "listen failed" {
		t.Fatalf("expected listen failed error, got %v", err)
	}
}

func TestShutdownOnContextCallsShutdown(t *testing.T) {
	server := &httpServerStub{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		shutdownOnContext(ctx, server)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected shutdown goroutine to stop")
	}
	if server.shutdownCalls != 1 {
		t.Fatalf("expected one shutdown call, got %d", server.shutdownCalls)
	}
}
