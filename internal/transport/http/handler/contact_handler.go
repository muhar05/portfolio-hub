package handler

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// ContactService defines operations required by ContactHandler.
type ContactService interface {
	Submit(ctx context.Context, in domain.CreateContactInput, clientIP, userAgent string) (*domain.ContactMessage, time.Duration, error)
	ListMessages(ctx context.Context, limit int) ([]domain.ContactMessage, error)
}

// ContactHandler handles portfolio contact form submissions and admin inbox listing.
type ContactHandler struct {
	svc ContactService
}

func NewContactHandler(svc ContactService) *ContactHandler {
	return &ContactHandler{svc: svc}
}

// Submit handles POST /api/contact (public, rate-limited).
func (h *ContactHandler) Submit(w http.ResponseWriter, r *http.Request) {
	var in domain.CreateContactInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	saved, retryAfter, err := h.svc.Submit(r.Context(), in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrRateLimited):
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			WriteError(w, http.StatusTooManyRequests, "too many messages sent; please try again later")
		default:
			WriteError(w, http.StatusInternalServerError, "failed to submit message")
		}
		return
	}

	// Honeypot case: saved is nil, return 202 so bots think it succeeded.
	if saved == nil {
		WriteJSON(w, http.StatusAccepted, map[string]string{"status": "received"})
		return
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"status": "sent",
		"id":     saved.ID,
	})
}

// List handles GET /api/contacts (admin, protected by X-API-Key).
func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	messages, err := h.svc.ListMessages(r.Context(), limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list messages")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": messages})
}
