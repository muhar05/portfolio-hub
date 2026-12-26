-- 1. Custom short links per job application / company
CREATE TABLE IF NOT EXISTS links (
    id          BIGSERIAL PRIMARY KEY,
    slug        VARCHAR(64) NOT NULL UNIQUE,
    target_url  TEXT NOT NULL,
    label       VARCHAR(120) NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Recruiter click tracking logs (append-only, inserted asynchronously)
CREATE TABLE IF NOT EXISTS link_clicks (
    id          BIGSERIAL PRIMARY KEY,
    link_id     BIGINT NOT NULL REFERENCES links(id) ON DELETE CASCADE,
    slug        VARCHAR(64) NOT NULL,
    ip_hash     CHAR(64) NOT NULL,
    user_agent  TEXT NOT NULL DEFAULT '',
    device_type VARCHAR(16) NOT NULL DEFAULT 'unknown',
    referer     TEXT NOT NULL DEFAULT '',
    clicked_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_link_clicks_link_time ON link_clicks (link_id, clicked_at DESC);
CREATE INDEX IF NOT EXISTS idx_link_clicks_time      ON link_clicks (clicked_at DESC);

-- 3. Portfolio contact form messages
CREATE TABLE IF NOT EXISTS contact_messages (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(120) NOT NULL,
    email       VARCHAR(255) NOT NULL,
    subject     VARCHAR(200) NOT NULL DEFAULT '',
    message     TEXT NOT NULL,
    ip_hash     CHAR(64) NOT NULL,
    user_agent  TEXT NOT NULL DEFAULT '',
    is_read     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_contact_messages_time ON contact_messages (created_at DESC);

-- 4. CV download tracking logs
CREATE TABLE IF NOT EXISTS cv_downloads (
    id            BIGSERIAL PRIMARY KEY,
    cv_version    VARCHAR(64) NOT NULL DEFAULT 'latest',
    ip_hash       CHAR(64) NOT NULL,
    user_agent    TEXT NOT NULL DEFAULT '',
    referer       TEXT NOT NULL DEFAULT '',
    downloaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_cv_downloads_time ON cv_downloads (downloaded_at DESC);
