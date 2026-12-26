package handler

import (
	"encoding/json"
	"net/http"
)

// ErrorResponse is the consistent JSON error payload returned by all endpoints.
type ErrorResponse struct {
	Error string `json:"error"`
}

// WriteJSON encodes data as JSON with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// WriteError writes a standardized JSON error response.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, ErrorResponse{Error: message})
}
