package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

// LinkRepo implements PostgreSQL persistence for short links and click analytics.
type LinkRepo struct {
	pool *pgxpool.Pool
}

// NewLinkRepo creates a LinkRepo backed by pgxpool.
func NewLinkRepo(pool *pgxpool.Pool) *LinkRepo {
	return &LinkRepo{pool: pool}
}

func (r *LinkRepo) Create(ctx context.Context, in domain.CreateLinkInput) (*domain.Link, error) {
	const q = `
		INSERT INTO links (slug, target_url, label, notes, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, slug, target_url, label, notes, is_active, expires_at, created_at, updated_at`

	var link domain.Link
	err := r.pool.QueryRow(ctx, q, in.Slug, in.TargetURL, in.Label, in.Notes, in.ExpiresAt).Scan(
		&link.ID, &link.Slug, &link.TargetURL, &link.Label, &link.Notes,
		&link.IsActive, &link.ExpiresAt, &link.CreatedAt, &link.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrSlugAlreadyExists
		}
		return nil, fmt.Errorf("insert link: %w", err)
	}
	return &link, nil
}

func (r *LinkRepo) GetActiveBySlug(ctx context.Context, slug string) (*domain.Link, error) {
	const q = `
		SELECT id, slug, target_url, label, notes, is_active, expires_at, created_at, updated_at
		FROM links
		WHERE slug = $1
		  AND is_active = TRUE
		  AND (expires_at IS NULL OR expires_at > NOW())`

	var link domain.Link
	err := r.pool.QueryRow(ctx, q, slug).Scan(
		&link.ID, &link.Slug, &link.TargetURL, &link.Label, &link.Notes,
		&link.IsActive, &link.ExpiresAt, &link.CreatedAt, &link.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get active link: %w", err)
	}
	return &link, nil
}

func (r *LinkRepo) List(ctx context.Context) ([]domain.Link, error) {
	const q = `
		SELECT id, slug, target_url, label, notes, is_active, expires_at, created_at, updated_at
		FROM links
		ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()

	links := make([]domain.Link, 0)
	for rows.Next() {
		var link domain.Link
		if err := rows.Scan(
			&link.ID, &link.Slug, &link.TargetURL, &link.Label, &link.Notes,
			&link.IsActive, &link.ExpiresAt, &link.CreatedAt, &link.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan link: %w", err)
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (r *LinkRepo) Update(ctx context.Context, slug string, in domain.UpdateLinkInput) (*domain.Link, error) {
	const q = `
		UPDATE links
		SET target_url = COALESCE($2, target_url),
		    label      = COALESCE($3, label),
		    notes      = COALESCE($4, notes),
		    is_active  = COALESCE($5, is_active),
		    expires_at = COALESCE($6, expires_at),
		    updated_at = NOW()
		WHERE slug = $1
		RETURNING id, slug, target_url, label, notes, is_active, expires_at, created_at, updated_at`

	var link domain.Link
	err := r.pool.QueryRow(ctx, q, slug, in.TargetURL, in.Label, in.Notes, in.IsActive, in.ExpiresAt).Scan(
		&link.ID, &link.Slug, &link.TargetURL, &link.Label, &link.Notes,
		&link.IsActive, &link.ExpiresAt, &link.CreatedAt, &link.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update link: %w", err)
	}
	return &link, nil
}

func (r *LinkRepo) Delete(ctx context.Context, slug string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM links WHERE slug = $1`, slug)
	if err != nil {
		return fmt.Errorf("delete link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrLinkNotFound
	}
	return nil
}

func (r *LinkRepo) RecordClick(ctx context.Context, click domain.LinkClick) error {
	const q = `
		INSERT INTO link_clicks (link_id, slug, ip_hash, user_agent, device_type, referer)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.pool.Exec(ctx, q,
		click.LinkID, click.Slug, click.IPHash, click.UserAgent, click.DeviceType, click.Referer,
	)
	if err != nil {
		return fmt.Errorf("insert link click: %w", err)
	}
	return nil
}

func (r *LinkRepo) GetAnalytics(ctx context.Context, days int) (*domain.AnalyticsSummary, error) {
	since := time.Now().UTC().AddDate(0, 0, -days)

	summary := &domain.AnalyticsSummary{
		PeriodDays:      days,
		DeviceBreakdown: make(map[string]int64),
		Links:           make([]domain.LinkStat, 0),
	}

	// 1. Overall totals within the requested period
	const totalsQ = `
		SELECT
			(SELECT COUNT(*) FROM link_clicks WHERE clicked_at >= $1),
			(SELECT COUNT(DISTINCT ip_hash) FROM link_clicks WHERE clicked_at >= $1),
			(SELECT COUNT(*) FROM cv_downloads WHERE downloaded_at >= $1),
			(SELECT COUNT(*) FROM contact_messages WHERE created_at >= $1)`

	if err := r.pool.QueryRow(ctx, totalsQ, since).Scan(
		&summary.TotalClicks,
		&summary.UniqueVisitors,
		&summary.TotalCVDownload,
		&summary.TotalContacts,
	); err != nil {
		return nil, fmt.Errorf("query analytics totals: %w", err)
	}

	// 2. Device breakdown
	const deviceQ = `
		SELECT device_type, COUNT(*)
		FROM link_clicks
		WHERE clicked_at >= $1
		GROUP BY device_type`

	dRows, err := r.pool.Query(ctx, deviceQ, since)
	if err != nil {
		return nil, fmt.Errorf("query device breakdown: %w", err)
	}
	for dRows.Next() {
		var device string
		var count int64
		if err := dRows.Scan(&device, &count); err != nil {
			dRows.Close()
			return nil, fmt.Errorf("scan device breakdown: %w", err)
		}
		summary.DeviceBreakdown[device] = count
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		return nil, err
	}

	// 3. Per-slug breakdown
	const linksQ = `
		SELECT
			l.slug,
			l.label,
			l.target_url,
			l.is_active,
			COUNT(c.id) AS total_clicks,
			COUNT(DISTINCT c.ip_hash) AS unique_visitors,
			MAX(c.clicked_at) AS last_clicked_at
		FROM links l
		LEFT JOIN link_clicks c
			ON c.link_id = l.id AND c.clicked_at >= $1
		GROUP BY l.id
		ORDER BY total_clicks DESC, l.created_at DESC`

	lRows, err := r.pool.Query(ctx, linksQ, since)
	if err != nil {
		return nil, fmt.Errorf("query per-link analytics: %w", err)
	}
	defer lRows.Close()

	for lRows.Next() {
		var stat domain.LinkStat
		if err := lRows.Scan(
			&stat.Slug, &stat.Label, &stat.TargetURL, &stat.IsActive,
			&stat.TotalClicks, &stat.UniqueVisitors, &stat.LastClickedAt,
		); err != nil {
			return nil, fmt.Errorf("scan link stat: %w", err)
		}
		summary.Links = append(summary.Links, stat)
	}
	if err := lRows.Err(); err != nil {
		return nil, err
	}

	return summary, nil
}
