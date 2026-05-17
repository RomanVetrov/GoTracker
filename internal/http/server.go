package http

import (
	"context"
	"encoding/json"
	"errors"
	"gotracker/internal/health"
	"gotracker/internal/order"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	rootPath              = "/"
	healthPath            = "/health"
	ordersPath            = "/orders"
	ordersPathPrefix      = "/orders/"
	ordersPathSegment     = "orders"
	contentTypeJSON       = "application/json"
	welcomeMessage        = "Добро пожаловать в GoTracker API"
	errTextLoadOrders     = "Failed to load orders"
	errTextInvalidID      = "Invalid ID"
	errTextOrderNotFound  = "Order not found"
	errTextInvalidJSON    = "invalid JSON"
	errTextInvalidFields  = "missing or invalid fields"
	errTextInvalidPath    = "invalid path"
	errTextInvalidIDValue = "invalid id"
)

// OrderService описывает минимальный контракт сервиса для HTTP-слоя.
type OrderService interface {
	GetAll(ctx context.Context) ([]order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	AddOrder(ctx context.Context, ord order.Order) (order.Order, error)
	UpdateOrder(ctx context.Context, ord order.Order) (order.Order, error)
}

// HealthChecker описывает минимальный контракт health-check для HTTP-слоя.
type HealthChecker interface {
	Check(context.Context) health.Result
}

// Handler маршрутизирует HTTP-запросы к сервису заказов.
type Handler struct {
	service OrderService
	health  HealthChecker
}

// orderRequest описывает тело запроса на создание и обновление заказа.
type orderRequest struct {
	Customer    string `json:"name"`
	Address     string `json:"address"`
	IsDelivered bool   `json:"is_delivered"`
}

// NewHandler создает HTTP-обработчик заказов.
func NewHandler(service OrderService, checker HealthChecker) *Handler {
	return &Handler{
		service: service,
		health:  checker,
	}
}

// ServeHTTP распределяет входящие запросы по эндпоинтам заказов.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == rootPath && r.Method == http.MethodGet {
		_, _ = w.Write([]byte(welcomeMessage))
		return
	}

	path := r.URL.Path
	method := r.Method

	switch {
	case path == healthPath && method == http.MethodGet:
		h.handleHealth(w, r)
	case path == ordersPath && method == http.MethodGet:
		h.handleGetAll(w, r)
	case path == ordersPath && method == http.MethodPost:
		h.handleCreate(w, r)
	case strings.HasPrefix(path, ordersPathPrefix) && method == http.MethodGet:
		h.handleGetByID(w, r)
	case strings.HasPrefix(path, ordersPathPrefix) && method == http.MethodPut:
		h.handleUpdate(w, r)
	default:
		http.NotFound(w, r)
	}
}

// handleHealth проверяет доступность приложения, PostgreSQL и Redis.
func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if h.health == nil {
		writeJSON(w, http.StatusServiceUnavailable, health.Result{
			Status: health.StatusUnhealthy,
			Checks: map[string]string{
				"db":    "health checker is not configured",
				"redis": "health checker is not configured",
			},
			Error: "health checker is not configured",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	result := h.health.Check(ctx)
	statusCode := http.StatusOK
	if result.Status != health.StatusOK {
		statusCode = http.StatusServiceUnavailable
	}

	writeJSON(w, statusCode, result)
}

// handleGetAll возвращает список всех заказов.
func (h *Handler) handleGetAll(w http.ResponseWriter, r *http.Request) {
	orders, err := h.service.GetAll(r.Context())
	if err != nil {
		http.Error(w, errTextLoadOrders, http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, orders)
}

// handleGetByID возвращает один заказ по ID.
func (h *Handler) handleGetByID(w http.ResponseWriter, r *http.Request) {
	id, err := orderIDFromPath(r.URL.Path)
	if err != nil {
		http.Error(w, errTextInvalidID, http.StatusBadRequest)
		return
	}

	ord, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, order.ErrOrderNotFound) {
			http.Error(w, errTextOrderNotFound, http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, ord)
}

// handleCreate создает новый заказ из JSON-тела запроса.
func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	req, err := decodeOrderRequest(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	created, err := h.service.AddOrder(r.Context(), order.Order{
		Customer:    req.Customer,
		Address:     req.Address,
		IsDelivered: req.IsDelivered,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// handleUpdate обновляет существующий заказ по ID из URL.
func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := orderIDFromPath(r.URL.Path)
	if err != nil {
		http.Error(w, errTextInvalidID, http.StatusBadRequest)
		return
	}

	req, err := decodeOrderRequest(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	updated, err := h.service.UpdateOrder(r.Context(), order.Order{
		ID:          id,
		Customer:    req.Customer,
		Address:     req.Address,
		IsDelivered: req.IsDelivered,
	})
	if err != nil {
		if errors.Is(err, order.ErrOrderNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// decodeOrderRequest валидирует и декодирует тело запроса заказа.
func decodeOrderRequest(r *http.Request) (orderRequest, error) {
	var req orderRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return orderRequest{}, errors.New(errTextInvalidJSON)
	}
	if decoder.More() {
		return orderRequest{}, errors.New(errTextInvalidJSON)
	}
	if req.Customer == "" || req.Address == "" {
		return orderRequest{}, errors.New(errTextInvalidFields)
	}
	return req, nil
}

// orderIDFromPath извлекает ID заказа из URL вида /orders/{id}.
func orderIDFromPath(path string) (int64, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 || parts[0] != ordersPathSegment {
		return 0, errors.New(errTextInvalidPath)
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New(errTextInvalidIDValue)
	}
	return id, nil
}

// writeJSON записывает JSON-ответ с указанным статусом.
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
