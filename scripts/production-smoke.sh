#!/usr/bin/env bash
set -euo pipefail

if [[ -z "${MEMES_BASE_URL:-}" ]]; then
  echo "Set MEMES_BASE_URL to the public HTTPS origin, for example https://memes.example.com" >&2
  exit 2
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required" >&2
  exit 2
fi

base_url="${MEMES_BASE_URL%/}"
case "$base_url" in
  https://*) ;;
  *)
    echo "MEMES_BASE_URL must use https://" >&2
    exit 2
    ;;
esac

runtime_parent="${TMPDIR:-/tmp}"
runtime_parent="${runtime_parent%/}"
runtime_dir="$(mktemp -d "$runtime_parent/memes-production-smoke.XXXXXX")"

cleanup() {
  case "$runtime_dir" in
    "$runtime_parent"/memes-production-smoke.*) rm -rf -- "$runtime_dir" ;;
    *) echo "Refusing to remove unexpected runtime directory: $runtime_dir" >&2 ;;
  esac
}
trap cleanup EXIT

curl --fail --silent --show-error --location \
  "$base_url/health" >"$runtime_dir/health.json"
if ! grep -Eq '"status"[[:space:]]*:[[:space:]]*"ok"' "$runtime_dir/health.json"; then
  echo "Health response does not report status=ok" >&2
  exit 1
fi

curl --fail --silent --show-error --location \
  --dump-header "$runtime_dir/root.headers" \
  --output "$runtime_dir/root.html" \
  "$base_url/"
if ! grep -Eqi '^Content-Security-Policy:' "$runtime_dir/root.headers"; then
  echo "Public root response is missing Content-Security-Policy" >&2
  exit 1
fi
if ! grep -Eqi '^X-Content-Type-Options:[[:space:]]*nosniff' "$runtime_dir/root.headers"; then
  echo "Public root response is missing X-Content-Type-Options: nosniff" >&2
  exit 1
fi
if ! grep -Eq '<div id="root"></div>' "$runtime_dir/root.html"; then
  echo "Public root response does not look like the Meme Game frontend" >&2
  exit 1
fi

metrics_status="$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' "$base_url/metrics")"
case "$metrics_status" in
  403|404) ;;
  *)
    echo "Public /metrics returned $metrics_status; expected 403 or 404" >&2
    exit 1
    ;;
esac

for blocked_path in "/.env" "/.git/HEAD" "/config.json"; do
  blocked_status="$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' "$base_url$blocked_path")"
  if [[ "$blocked_status" != "404" ]]; then
    echo "Public $blocked_path returned $blocked_status; expected 404" >&2
    exit 1
  fi
done

echo "Production smoke passed for $base_url"
