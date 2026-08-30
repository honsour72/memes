#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "$0")" && pwd)"
repo_dir="$(cd "$script_dir/.." && pwd)"
runtime_parent="${TMPDIR:-/tmp}"
runtime_parent="${runtime_parent%/}"
runtime_dir="$(mktemp -d "$runtime_parent/memes-e2e.XXXXXX")"
postgres_data="$runtime_dir/postgres"
postgres_port=16404
backend_port=18080
frontend_port=18081
backend_pid=""
frontend_pid=""

require_command() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "E2E prerequisite is missing: $1" >&2
    exit 1
  fi
}

cleanup() {
  exit_code=$?
  if [[ -n "$frontend_pid" ]] && kill -0 "$frontend_pid" 2>/dev/null; then
    kill "$frontend_pid" 2>/dev/null || true
    wait "$frontend_pid" 2>/dev/null || true
  fi
  if [[ -n "$backend_pid" ]] && kill -0 "$backend_pid" 2>/dev/null; then
    kill "$backend_pid" 2>/dev/null || true
    wait "$backend_pid" 2>/dev/null || true
  fi
  if [[ -s "$postgres_data/PG_VERSION" ]]; then
    pg_ctl -D "$postgres_data" stop -m fast >/dev/null 2>&1 || true
  fi
  if [[ $exit_code -ne 0 ]]; then
    echo "Backend log:" >&2
    tail -n 80 "$runtime_dir/backend.log" 2>/dev/null || true
    echo "Frontend log:" >&2
    tail -n 80 "$runtime_dir/frontend.log" 2>/dev/null || true
  fi
  case "$runtime_dir" in
    "$runtime_parent"/memes-e2e.*) rm -rf -- "$runtime_dir" ;;
    *) echo "Refusing to remove unexpected runtime directory: $runtime_dir" >&2 ;;
  esac
}

wait_for_url() {
  url=$1
  process_id=$2
  for _ in $(seq 1 120); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      return 0
    fi
    if ! kill -0 "$process_id" 2>/dev/null; then
      return 1
    fi
    sleep 0.25
  done
  return 1
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

for command_name in initdb pg_ctl createdb psql go node npm curl; do
  require_command "$command_name"
done

initdb -D "$postgres_data" --auth=trust --username=memes_e2e --no-instructions >/dev/null
pg_ctl -D "$postgres_data" -l "$runtime_dir/postgres.log" -o "-h 127.0.0.1 -p $postgres_port" start >/dev/null
createdb -h 127.0.0.1 -p "$postgres_port" -U memes_e2e memes_e2e

cd "$repo_dir/backend"
go build -o "$runtime_dir/memes-server" ./cmd/server
DATABASE_URL="postgres://memes_e2e@127.0.0.1:$postgres_port/memes_e2e?sslmode=disable" \
HOST_IP=127.0.0.1 \
HTTP_PORT="$backend_port" \
ALLOWED_ORIGINS="http://127.0.0.1:$frontend_port" \
ADMIN_TOKEN="" \
ADMIN_USERNAME="" \
ADMIN_PASSWORD="" \
ADMIN_SESSION_SECRET="" \
LOG_LEVEL=warn \
"$runtime_dir/memes-server" >"$runtime_dir/backend.log" 2>&1 &
backend_pid=$!
wait_for_url "http://127.0.0.1:$backend_port/health" "$backend_pid"

psql -h 127.0.0.1 -p "$postgres_port" -U memes_e2e -d memes_e2e -v ON_ERROR_STOP=1 \
  -f "$repo_dir/backend/testdata/e2e_seed.sql" >/dev/null

cd "$repo_dir/frontend"
VITE_API_BASE="http://127.0.0.1:$backend_port" \
VITE_PUBLIC_ORIGIN="http://127.0.0.1:$frontend_port" \
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port "$frontend_port" \
  >"$runtime_dir/frontend.log" 2>&1 &
frontend_pid=$!
wait_for_url "http://127.0.0.1:$frontend_port/" "$frontend_pid"

E2E_BASE_URL="http://127.0.0.1:$frontend_port" npx playwright test "$@"
