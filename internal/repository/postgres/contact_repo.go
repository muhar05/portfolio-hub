package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// ContactRepo persists portfolio contact messages in PostgreSQL.
type ContactRepo struct {
	pool *pgxpool.Pool
}

func NewContactRepo(pool *pgxpool.Pool) *ContactRepo {
	return &ContactRepo{pool: pool}
}

func (r *ContactRepo) Create(ctx context.Context, msg domain.ContactMessage) (*domain.ContactMessage, error) {
	const q = `
		INSERT INTO contact_messages (name, email, subject, message, ip_hash, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, name, email, subject, message, ip_hash, user_agent, is_read, created_at`

	var saved domain.ContactMessage
	err := r.pool.QueryRow(ctx, q,
		msg.Name, msg.Email, msg.Subject, msg.Message, msg.IPHash, msg.UserAgent,
	).Scan(
		&saved.ID, &saved.Name, &saved.Email, &saved.Subject, &saved.Message,
		&saved.IPHash, &saved.UserAgent, &saved.IsRead, &saved.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert contact message: %w", err)
	}
	return &saved, nil
}

func (r *ContactRepo) List(ctx context.Context, limit int) ([]domain.ContactMessage, error) {
	const q = `
		SELECT id, name, email, subject, message, ip_hash, user_agent, is_read, created_at
		FROM contact_messages
		ORDER BY created_at DESC
		LIMIT $1`

	rows, err := r.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("list contact messages: %w", err)
	}
	defer rows.Close()

	messages := make([]domain.ContactMessage, 0)
	for rows.Next() {
		var msg domain.ContactMessage
		if err := rows.Scan(
			&msg.ID, &msg.Name, &msg.Email, &msg.Subject, &msg.Message,
			&msg.IPHash, &msg.UserAgent, &msg.IsRead, &msg.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan contact message: %w", err)
		}
		messages = append(messages, msg)
	}
	return messages, rows.Err()
}
