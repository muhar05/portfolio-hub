package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// AnalyticsService defines the analytics read contract.
type AnalyticsService interface {
	GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error)
}

// AnalyticsHandler handles GET /api/analytics.
type AnalyticsHandler struct {
	svc AnalyticsService
}

func NewAnalyticsHandler(svc AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

// Summary handles GET /api/analytics?days=30.
func (h *AnalyticsHandler) Summary(w http.ResponseWriter, r *http.Request) {
	days := 30
	if rawDays := r.URL.Query().Get("days"); rawDays != "" {
		parsed, err := strconv.Atoi(rawDays)
		if err != nil || parsed <= 0 {
			WriteError(w, http.StatusBadRequest, "days query parameter must be a positive integer")
			return
		}
		days = parsed
	}

	summary, err := h.svc.GetAnalytics(r.Context(), days)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to fetch analytics")
		return
	}

	WriteJSON(w, http.StatusOK, summary)
}
