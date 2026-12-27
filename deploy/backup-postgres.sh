#!/usr/bin/env bash
set -euo pipefail

APP_DIR="${APP_DIR:-/opt/portfolio-hub}"
BACKUP_DIR="${BACKUP_DIR:-${APP_DIR}/backups}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"

if [ -f "${APP_DIR}/.env" ]; then
  # Read only POSTGRES_USER and POSTGRES_DB safely without executing arbitrary shell code
  POSTGRES_USER="$(grep -E '^POSTGRES_USER=' "${APP_DIR}/.env" | cut -d= -f2- || true)"
  POSTGRES_DB="$(grep -E '^POSTGRES_DB=' "${APP_DIR}/.env" | cut -d= -f2- || true)"
fi

POSTGRES_USER="${POSTGRES_USER:-portfolio}"
POSTGRES_DB="${POSTGRES_DB:-portfolio_hub}"

mkdir -p "${BACKUP_DIR}"
TIMESTAMP="$(date +%Y%m%d_%H%M%S)"
OUT_FILE="${BACKUP_DIR}/${POSTGRES_DB}_${TIMESTAMP}.sql.gz"

docker exec portfolio-hub-postgres pg_dump -U "${POSTGRES_USER}" "${POSTGRES_DB}" | gzip > "${OUT_FILE}"

if [ ! -s "${OUT_FILE}" ]; then
  echo "Backup failed: ${OUT_FILE} is empty" >&2
  rm -f "${OUT_FILE}"
  exit 1
fi

# Retain only the last N days of backups to keep VPS disk usage minimal
find "${BACKUP_DIR}" -type f -name "*.sql.gz" -mtime +"${RETENTION_DAYS}" -delete

echo "Backup created: ${OUT_FILE} ($(du -h "${OUT_FILE}" | cut -f1))"
