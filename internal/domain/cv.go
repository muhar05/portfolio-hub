package domain

import (
	"errors"
	"time"
)

var (
	ErrCVNotFound = errors.New("cv file not found")
)

// CVDownload represents a single CV download event.
type CVDownload struct {
	ID           int64     `json:"id"`
	CVVersion    string    `json:"cv_version"`
	IPHash       string    `json:"ip_hash"`
	UserAgent    string    `json:"user_agent"`
	Referer      string    `json:"referer"`
	DownloadedAt time.Time `json:"downloaded_at"`
}
