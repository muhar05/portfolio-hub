package handler

import (
	"context"
	"net/http"
	"time"
)

// Pinger abstracts dependency health checks (PostgreSQL, Redis) for easy testing.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler serves GET /healthz.
type HealthHandler struct {
	db    Pinger
	redis Pinger
}

// NewHealthHandler creates a HealthHandler with the given dependencies.
func NewHealthHandler(db, redis Pinger) *HealthHandler {
	return &HealthHandler{
		db:    db,
		redis: redis,
	}
}

type healthResponse struct {
	Status   string            `json:"status"`
	Services map[string]string `json:"services"`
}

// Check verifies PostgreSQL and Redis reachability within a tight timeout.
func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	services := map[string]string{
		"postgres": "ok",
		"redis":    "ok",
	}
	healthy := true

	if err := h.db.Ping(ctx); err != nil {
		services["postgres"] = "unhealthy"
		healthy = false
	}

	if err := h.redis.Ping(ctx); err != nil {
		services["redis"] = "unhealthy"
		healthy = false
	}

	if !healthy {
		WriteJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status:   "degraded",
			Services: services,
		})
		return
	}

	WriteJSON(w, http.StatusOK, healthResponse{
		Status:   "ok",
		Services: services,
	})
}
