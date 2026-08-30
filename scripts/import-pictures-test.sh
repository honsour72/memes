#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/memes-import-test.XXXXXX")"
cleanup() {
  rm -rf -- "$work_dir"
}
trap cleanup EXIT

assert_contains() {
  local haystack="$1"
  local needle="$2"
  if [[ "$haystack" != *"$needle"* ]]; then
    echo "Expected output to contain: $needle" >&2
    echo "$haystack" >&2
    exit 1
  fi
}

jsonl_file="$work_dir/situations.jsonl"
printf '%s\n' \
  '{"text":"First line\nSecond line","tagSlugs":["!team","general"]}' \
  '{"text":"Standalone","tagSlugs":[]}' \
  > "$jsonl_file"

if ! output="$("$script_dir/import-pictures.sh" --dry-run --situations-jsonl "$jsonl_file" 2>&1)"; then
  echo "Expected JSONL dry run to succeed" >&2
  echo "$output" >&2
  exit 1
fi

assert_contains "$output" "Situation ready [tags: !team,general]: First line"
assert_contains "$output" "Second line"
assert_contains "$output" "Situation ready: Standalone"
assert_contains "$output" "Prepared: 2; uploaded: 0; updated: 0; skipped: 0; failed: 0"

invalid_jsonl_file="$work_dir/invalid-situations.jsonl"
printf '%s\n' '{"text":"Valid"}' '{"text":"Broken","tagSlugs":["Bad_Slug"]}' > "$invalid_jsonl_file"
if invalid_output="$("$script_dir/import-pictures.sh" --dry-run --situations-jsonl "$invalid_jsonl_file" 2>&1)"; then
  echo "Expected an invalid JSONL tag slug to be rejected" >&2
  exit 1
fi
assert_contains "$invalid_output" "tagSlugs contains an invalid slug"
assert_contains "$invalid_output" "Invalid situations JSONL"

plain_file="$work_dir/situations.txt"
manifest_file="$work_dir/situation-tags.tsv"
printf '%s\n' "Plain first" "Plain second" > "$plain_file"
printf '%s\n' $'2\t!team' > "$manifest_file"
plain_output="$("$script_dir/import-pictures.sh" --dry-run \
  --situations-file "$plain_file" --situation-tags-file "$manifest_file")"
assert_contains "$plain_output" "Situation ready: Plain first"
assert_contains "$plain_output" "Situation ready [tags: !team]: Plain second"
assert_contains "$plain_output" "Prepared: 2; uploaded: 0; updated: 0; skipped: 0; failed: 0"

real_jsonl_file="$work_dir/real-situations.jsonl"
request_log="$work_dir/curl-requests.jsonl"
printf '%s\n' '{"text":"First line\nSecond line","tagSlugs":["!team"]}' > "$real_jsonl_file"
: > "$request_log"
if ! real_output="$(
  PATH="$script_dir/testdata/import-pictures:$PATH" \
  FAKE_CURL_LOG="$request_log" \
  ADMIN_API_BASE="http://admin.test" \
  ADMIN_TOKEN="test-token" \
  "$script_dir/import-pictures.sh" --situations-jsonl "$real_jsonl_file" 2>&1
)"; then
  echo "Expected tagged JSONL import to succeed" >&2
  echo "$real_output" >&2
  exit 1
fi
assert_contains "$real_output" "Prepared: 1; uploaded: 1; updated: 0; skipped: 0; failed: 0"
jq -e 'select(.method == "GET" and (.url | endswith("/api/v1/admin/tags")))' "$request_log" >/dev/null
post_data="$(jq -r 'select(.method == "POST" and (.url | endswith("/api/v1/admin/situations"))) | .data' "$request_log")"
if ! jq -e '.text == "First line\nSecond line" and .tagIds == ["tag-team"]' >/dev/null <<< "$post_data"; then
  echo "Expected multiline text and resolved tag ID in situation POST" >&2
  echo "$post_data" >&2
  exit 1
fi
if ! jq -e '
  select(.method == "PATCH" and (.url | endswith("/api/v1/admin/situations/new-situation")))
  | (.data | fromjson | .isActive == true)
' "$request_log" >/dev/null; then
  echo "Expected a newly imported situation to be activated" >&2
  cat "$request_log" >&2
  exit 1
fi

meme_dir="$work_dir/memes"
meme_manifest="$work_dir/meme-tags.tsv"
mkdir -p "$meme_dir"
printf 'R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==' | openssl base64 -d -A > "$meme_dir/tagged.gif"
printf '%s\n' $'tagged.gif\t!team' > "$meme_manifest"
: > "$request_log"
if ! meme_output="$(
  PATH="$script_dir/testdata/import-pictures:$PATH" \
  FAKE_CURL_LOG="$request_log" \
  ADMIN_API_BASE="http://admin.test" \
  ADMIN_TOKEN="test-token" \
  "$script_dir/import-pictures.sh" --memes-dir "$meme_dir" --meme-tags-file "$meme_manifest" 2>&1
)"; then
  echo "Expected tagged meme import to succeed" >&2
  echo "$meme_output" >&2
  exit 1
fi
assert_contains "$meme_output" "Prepared: 1; uploaded: 1; updated: 0; skipped: 0; failed: 0"
jq -e 'select(.method == "GET" and (.url | endswith("/api/v1/admin/tags")))' "$request_log" >/dev/null
if ! jq -e '
  select(.method == "POST" and (.url | endswith("/api/v1/admin/memes")))
  | .formTagIds == "tag-team" and (.formFile | endswith("/tagged.gif"))
' "$request_log" >/dev/null; then
  echo "Expected resolved tag ID and normalized file in meme upload" >&2
  cat "$request_log" >&2
  exit 1
fi
if ! jq -e '
  select(.method == "PATCH" and (.url | endswith("/api/v1/admin/memes/new-meme")))
  | (.data | fromjson | .isActive == true)
' "$request_log" >/dev/null; then
  echo "Expected a newly imported meme to be activated" >&2
  cat "$request_log" >&2
  exit 1
fi

echo "import-pictures tests passed"
