#!/bin/sh
set -eu

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
prefix="${BACKUP_PREFIX:-memes}"
target_dir="/backups/${timestamp}"

mkdir -p "${target_dir}"

pg_dump --clean --if-exists --no-owner --no-privileges > "${target_dir}/${prefix}.sql"
tar -C /source -czf "${target_dir}/${prefix}-uploads.tar.gz" uploads

cat <<EOF
Backup completed:
  SQL: ${target_dir}/${prefix}.sql
  Uploads: ${target_dir}/${prefix}-uploads.tar.gz
EOF
