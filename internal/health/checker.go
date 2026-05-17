package health

import (
	"context"
	"strings"
)

const (
	// StatusOK означает, что все проверки здоровья прошли успешно.
	StatusOK = "ok"
	// StatusUnhealthy означает, что хотя бы одна проверка завершилась ошибкой.
	StatusUnhealthy = "unhealthy"
)

// DatabasePinger описывает минимальный контракт проверки PostgreSQL.
type DatabasePinger interface {
	PingContext(context.Context) error
}

// CachePinger описывает минимальный контракт проверки Redis.
type CachePinger interface {
	Ping(context.Context) error
}

// Result описывает итог health-check ответа.
type Result struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
	Error  string            `json:"error,omitempty"`
}

// Checker проверяет доступность базы данных и Redis.
type Checker struct {
	db    DatabasePinger
	cache CachePinger
}

// NewChecker создает health-checker для PostgreSQL и Redis.
func NewChecker(db DatabasePinger, cache CachePinger) *Checker {
	return &Checker{
		db:    db,
		cache: cache,
	}
}

// Check выполняет проверки зависимостей и возвращает структурированный результат.
func (c *Checker) Check(ctx context.Context) Result {
	result := Result{
		Status: StatusOK,
		Checks: map[string]string{
			"db":    StatusOK,
			"redis": StatusOK,
		},
	}

	var errorsList []string

	if c.db == nil {
		result.Checks["db"] = "database is not configured"
		errorsList = append(errorsList, "db: database is not configured")
	} else if err := c.db.PingContext(ctx); err != nil {
		result.Checks["db"] = err.Error()
		errorsList = append(errorsList, "db: "+err.Error())
	}

	if c.cache == nil {
		result.Checks["redis"] = "redis is not configured"
		errorsList = append(errorsList, "redis: redis is not configured")
	} else if err := c.cache.Ping(ctx); err != nil {
		result.Checks["redis"] = err.Error()
		errorsList = append(errorsList, "redis: "+err.Error())
	}

	if len(errorsList) > 0 {
		result.Status = StatusUnhealthy
		result.Error = strings.Join(errorsList, "; ")
	}

	return result
}
