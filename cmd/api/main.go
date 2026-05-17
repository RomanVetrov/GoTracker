package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"gotracker/internal/cache"
	apphealth "gotracker/internal/health"
	apphttp "gotracker/internal/http"
	"gotracker/internal/queue"
	"gotracker/internal/repository"
	"gotracker/internal/service"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

var (
	loadDotEnv      = godotenv.Load
	connectPostgres = sqlx.Connect
	newRedisCache   = func(addr string, ttl time.Duration) redisCache {
		return cache.NewRedisCache(addr, ttl)
	}
	newProducer = func(broker string) producerCloser {
		return queue.NewProducer(broker)
	}
	newHealthChecker = func(
		db apphealth.DatabasePinger,
		cache apphealth.CachePinger,
	) healthChecker {
		return apphealth.NewChecker(db, cache)
	}
	newRelay = func(
		repo queue.OutboxRepository,
		publisher queue.RelayPublisher,
		pollInterval time.Duration,
		batchSize int,
	) relayRunner {
		return queue.NewRelay(repo, publisher, pollInterval, batchSize)
	}
	newHTTPServer = func(handler http.Handler) httpServer {
		return &http.Server{
			Addr:    ":8080",
			Handler: handler,
		}
	}
)

type redisCache interface {
	service.OrderCache
	apphealth.CachePinger
	Close() error
}

type producerCloser interface {
	queue.RelayPublisher
	Close() error
}

type healthChecker interface {
	Check(context.Context) apphealth.Result
}

type relayRunner interface {
	Run(context.Context)
}

type httpServer interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

// main собирает зависимости API и запускает HTTP-сервер с outbox relay.
func main() {
	slog.SetDefault(
		slog.New(
			slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
		),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		slog.Error("HTTP-сервер завершился с ошибкой", "error", err)
		os.Exit(1)
	}
}

// run поднимает зависимости API и запускает HTTP-сервер.
func run(ctx context.Context) error {
	loadEnv()

	db, err := openDatabase()
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("Не удалось закрыть подключение к БД", "error", err)
		}
	}()

	redisAddr := envOrDefault("REDIS_ADDR", "localhost:6379")
	redisTTL := redisTTLFromEnv()
	redisCache := newRedisCache(redisAddr, redisTTL)
	defer func() {
		if err := redisCache.Close(); err != nil {
			slog.Error("Не удалось закрыть Redis-клиент", "error", err)
		}
	}()

	kafkaBroker := envOrDefault("KAFKA_BROKER", queue.DefaultKafkaBroker)
	producer := newProducer(kafkaBroker)
	defer func() {
		if err := producer.Close(); err != nil {
			slog.Error("Не удалось закрыть Kafka producer", "error", err)
		}
	}()

	repo := repository.NewPostgresOrderRepo(db)
	svc := service.NewOrderService(repo, redisCache)
	checker := newHealthChecker(db, redisCache)
	handler := apphttp.NewHandler(svc, checker)

	relay := newRelay(repo, producer, queue.OutboxPollInterval, queue.OutboxBatchSize)
	go relay.Run(ctx)

	server := newHTTPServer(handler)
	go shutdownOnContext(ctx, server)

	slog.Info(
		"Сервер запущен",
		"addr",
		"http://localhost:8080",
		"redis",
		redisAddr,
		"kafka",
		kafkaBroker,
	)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// shutdownOnContext останавливает HTTP-сервер после отмены контекста.
func shutdownOnContext(ctx context.Context, server httpServer) {
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Ошибка остановки HTTP-сервера", "error", err)
	}
}

// loadEnv загружает переменные окружения из .env, если файл существует.
func loadEnv() {
	if err := loadDotEnv(); err != nil {
		slog.Warn("Файл .env не найден")
	}
}

// openDatabase создает подключение к PostgreSQL из переменных окружения.
func openDatabase() (*sqlx.DB, error) {
	sslMode := os.Getenv("DB_SSLMODE")
	if sslMode == "" {
		sslMode = "disable"
	}

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		sslMode,
	)

	return connectPostgres("postgres", dsn)
}

// envOrDefault возвращает значение переменной окружения или запасной вариант.
func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// redisTTLFromEnv читает TTL кэша в секундах и подставляет значение по умолчанию.
func redisTTLFromEnv() time.Duration {
	const defaultTTL = 60

	raw := os.Getenv("REDIS_TTL")
	if raw == "" {
		return defaultTTL * time.Second
	}

	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 {
		slog.Warn(
			"Некорректный REDIS_TTL, используется значение по умолчанию",
			"value",
			raw,
			"default_seconds",
			defaultTTL,
		)
		return defaultTTL * time.Second
	}

	return time.Duration(seconds) * time.Second
}
