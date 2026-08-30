#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "$0")" && pwd)"
repo_dir="$(cd "$script_dir/.." && pwd)"
compose_project="memes_e2e"

if ! docker info >/dev/null 2>&1; then
  exec "$script_dir/run-e2e-local.sh" "$@"
fi

compose() {
  docker compose -p "$compose_project" \
    -f "$repo_dir/docker-compose.yml" \
    -f "$repo_dir/docker-compose.e2e.yml" "$@"
}

cleanup() {
  compose down -v --remove-orphans
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

compose up -d --build --wait
compose exec -T db psql -v ON_ERROR_STOP=1 -U memes-e2e -d memes_e2e \
  < "$repo_dir/backend/testdata/e2e_seed.sql"

cd "$repo_dir/frontend"
E2E_BASE_URL=http://127.0.0.1:18081 npx playwright test "$@"
