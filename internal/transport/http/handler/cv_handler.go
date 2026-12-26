package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// CVService defines operations required by CVHandler.
type CVService interface {
	PrepareDownload(clientIP, userAgent, referer string) (filePath string, fileName string, err error)
}

// CVHandler serves GET /api/cv and tracks download counts.
type CVHandler struct {
	svc CVService
}

func NewCVHandler(svc CVService) *CVHandler {
	return &CVHandler{svc: svc}
}

// Download handles GET /api/cv.
func (h *CVHandler) Download(w http.ResponseWriter, r *http.Request) {
	filePath, fileName, err := h.svc.PrepareDownload(r.RemoteAddr, r.UserAgent(), r.Referer())
	if err != nil {
		if errors.Is(err, domain.ErrCVNotFound) {
			WriteError(w, http.StatusNotFound, "CV file is not available right now")
			return
		}
		WriteError(w, http.StatusInternalServerError, "failed to prepare CV download")
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, fileName))
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	http.ServeFile(w, r, filePath)
}
