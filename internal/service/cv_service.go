package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/muhar05/portfolio-hub/internal/domain"
	"github.com/muhar05/portfolio-hub/internal/notifier"
)

// CVRepository defines the persistence contract for CV download events.
type CVRepository interface {
	RecordDownload(ctx context.Context, dl domain.CVDownload) error
}

// CVService resolves the configured CV PDF path and records downloads asynchronously.
type CVService struct {
	repo       CVRepository
	workerPool *notifier.WorkerPool
	notifier   notifier.Notifier
	filePath   string
	version    string
	ipSalt     string
	logger     *slog.Logger
}

func NewCVService(
	repo CVRepository,
	workerPool *notifier.WorkerPool,
	alertNotifier notifier.Notifier,
	filePath, version, ipSalt string,
	logger *slog.Logger,
) *CVService {
	return &CVService{
		repo:       repo,
		workerPool: workerPool,
		notifier:   alertNotifier,
		filePath:   filePath,
		version:    version,
		ipSalt:     ipSalt,
		logger:     logger,
	}
}

// PrepareDownload verifies the CV file exists, enqueues async tracking, and returns file path + download filename.
func (s *CVService) PrepareDownload(clientIP, userAgent, referer string) (string, string, error) {
	info, err := os.Stat(s.filePath)
	if err != nil || info.IsDir() {
		return "", "", domain.ErrCVNotFound
	}

	deviceType := domain.DetectDeviceType(userAgent)
	dl := domain.CVDownload{
		CVVersion: s.version,
		IPHash:    domain.HashIP(clientIP, s.ipSalt),
		UserAgent: truncate(userAgent, 512),
		Referer:   truncate(referer, 512),
	}

	s.workerPool.Submit(func(jobCtx context.Context) {
		if err := s.repo.RecordDownload(jobCtx, dl); err != nil {
			s.logger.Error("failed to record cv download", slog.String("error", err.Error()))
		}

		if deviceType == "bot" {
			return
		}

		ref := dl.Referer
		if ref == "" {
			ref = "direct"
		}
		msg := fmt.Sprintf(
			"<b>CV Downloaded!</b>\nVersion: <code>%s</code>\nDevice: %s\nReferer: %s",
			notifier.EscapeHTML(dl.CVVersion),
			notifier.EscapeHTML(deviceType),
			notifier.EscapeHTML(ref),
		)
		if err := s.notifier.Send(jobCtx, msg); err != nil {
			s.logger.Warn("failed to send telegram cv alert", slog.String("error", err.Error()))
		}
	})

	return s.filePath, filepath.Base(s.filePath), nil
}
