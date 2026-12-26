package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// LinkService defines the operations required by LinkHandler.
type LinkService interface {
	CreateLink(ctx context.Context, in domain.CreateLinkInput) (*domain.Link, error)
	ListLinks(ctx context.Context) ([]domain.Link, error)
	UpdateLink(ctx context.Context, slug string, in domain.UpdateLinkInput) (*domain.Link, error)
	DeleteLink(ctx context.Context, slug string) error
	ResolveAndTrack(ctx context.Context, slug, clientIP, userAgent, referer string) (string, error)
}

// LinkHandler handles short link CRUD and public redirects.
type LinkHandler struct {
	svc LinkService
}

func NewLinkHandler(svc LinkService) *LinkHandler {
	return &LinkHandler{svc: svc}
}

// Create handles POST /api/links.
func (h *LinkHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in domain.CreateLinkInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	link, err := h.svc.CreateLink(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrSlugAlreadyExists):
			WriteError(w, http.StatusConflict, "slug already exists")
		default:
			WriteError(w, http.StatusInternalServerError, "failed to create link")
		}
		return
	}

	WriteJSON(w, http.StatusCreated, link)
}

// List handles GET /api/links.
func (h *LinkHandler) List(w http.ResponseWriter, r *http.Request) {
	links, err := h.svc.ListLinks(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list links")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": links})
}

// Update handles PATCH /api/links/{slug}.
func (h *LinkHandler) Update(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	var in domain.UpdateLinkInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	link, err := h.svc.UpdateLink(r.Context(), slug, in)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrLinkNotFound):
			WriteError(w, http.StatusNotFound, "link not found")
		default:
			WriteError(w, http.StatusInternalServerError, "failed to update link")
		}
		return
	}

	WriteJSON(w, http.StatusOK, link)
}

// Delete handles DELETE /api/links/{slug}.
func (h *LinkHandler) Delete(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	if err := h.svc.DeleteLink(r.Context(), slug); err != nil {
		if errors.Is(err, domain.ErrLinkNotFound) {
			WriteError(w, http.StatusNotFound, "link not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "failed to delete link")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Redirect handles GET /{slug} with fast 302 redirect and async click tracking.
func (h *LinkHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	targetURL, err := h.svc.ResolveAndTrack(
		r.Context(),
		slug,
		r.RemoteAddr,
		r.UserAgent(),
		r.Referer(),
	)
	if err != nil {
		if errors.Is(err, domain.ErrLinkNotFound) {
			WriteError(w, http.StatusNotFound, "short link not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "failed to resolve link")
		return
	}

	// Prevent browsers from caching the 302 permanently so every recruiter click is tracked.
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	http.Redirect(w, r, targetURL, http.StatusFound)
}
