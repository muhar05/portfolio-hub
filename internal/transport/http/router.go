package http

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/muhar05/portfolio-hub/internal/transport/http/handler"
	"github.com/muhar05/portfolio-hub/internal/transport/http/middleware"
)

// RouterDeps bundles all HTTP handlers and middleware configuration.
type RouterDeps struct {
	Logger           *slog.Logger
	AllowedOrigins   []string
	APIKey           string
	HealthHandler    *handler.HealthHandler
	LinkHandler      *handler.LinkHandler
	AnalyticsHandler *handler.AnalyticsHandler
	ContactHandler   *handler.ContactHandler
	CVHandler        *handler.CVHandler
}

// NewRouter constructs the root Chi HTTP router with global middleware and routes.
func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(middleware.RequestLogger(deps.Logger))
	r.Use(middleware.CORS(deps.AllowedOrigins))

	// Public operational & documentation endpoints
	r.Get("/healthz", deps.HealthHandler.Check)
	r.Get("/docs", handler.ServeSwaggerUI)
	r.Get("/docs/openapi.yaml", handler.ServeOpenAPISpec)

	r.Route("/api", func(api chi.Router) {
		// Public portfolio endpoints
		api.Post("/contact", deps.ContactHandler.Submit)
		api.Get("/cv", deps.CVHandler.Download)

		// Protected admin endpoints (X-API-Key)
		api.Group(func(admin chi.Router) {
			admin.Use(middleware.APIKeyAuth(deps.APIKey))

			admin.Post("/links", deps.LinkHandler.Create)
			admin.Get("/links", deps.LinkHandler.List)
			admin.Patch("/links/{slug}", deps.LinkHandler.Update)
			admin.Delete("/links/{slug}", deps.LinkHandler.Delete)
			admin.Get("/analytics", deps.AnalyticsHandler.Summary)
			admin.Get("/contacts", deps.ContactHandler.List)
		})
	})

	// Public short link redirect (registered last to avoid catching fixed paths)
	r.Get("/{slug}", deps.LinkHandler.Redirect)

	return r
}
