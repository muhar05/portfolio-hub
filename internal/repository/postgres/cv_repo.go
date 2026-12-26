package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// CVRepo records CV download events in PostgreSQL.
type CVRepo struct {
	pool *pgxpool.Pool
}

func NewCVRepo(pool *pgxpool.Pool) *CVRepo {
	return &CVRepo{pool: pool}
}

func (r *CVRepo) RecordDownload(ctx context.Context, dl domain.CVDownload) error {
	const q = `
		INSERT INTO cv_downloads (cv_version, ip_hash, user_agent, referer)
		VALUES ($1, $2, $3, $4)`

	_, err := r.pool.Exec(ctx, q, dl.CVVersion, dl.IPHash, dl.UserAgent, dl.Referer)
	if err != nil {
		return fmt.Errorf("insert cv download: %w", err)
	}
	return nil
}
