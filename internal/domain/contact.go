package domain

import (
	"errors"
	"time"
)

var (
	ErrRateLimited = errors.New("too many requests")
)

// ContactMessage represents a message submitted through the portfolio contact form.
type ContactMessage struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Subject   string    `json:"subject"`
	Message   string    `json:"message"`
	IPHash    string    `json:"-"`
	UserAgent string    `json:"user_agent,omitempty"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateContactInput is the request payload for POST /api/contact.
// Website is an optional hidden honeypot field; legitimate browsers leave it empty.
type CreateContactInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
	Website string `json:"website,omitempty"`
}
