#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  scripts/import-pictures.sh [--dry-run] [--memes-dir DIR] [--situations-file FILE]

Imports content through the Admin API as inactive drafts. Source files are not
modified. Images are copied to a temporary directory with extensions matching
their real MIME type; AVIF files are converted to JPEG with sips or ImageMagick.

Environment for a real import:
  ADMIN_API_BASE  Backend origin, default http://127.0.0.1:8080
  ADMIN_TOKEN     Required trusted-script bearer token
EOF
}

dry_run=false
memes_dir=""
situations_file=""

while (( $# > 0 )); do
  case "$1" in
    --dry-run)
      dry_run=true
      shift
      ;;
    --memes-dir)
      [[ $# -ge 2 ]] || { echo "--memes-dir requires a path" >&2; exit 2; }
      memes_dir="$2"
      shift 2
      ;;
    --situations-file)
      [[ $# -ge 2 ]] || { echo "--situations-file requires a path" >&2; exit 2; }
      situations_file="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      if [[ -z "$memes_dir" ]]; then
        memes_dir="$1"
        shift
      else
        echo "Unknown argument: $1" >&2
        usage >&2
        exit 2
      fi
      ;;
  esac
done

if [[ -z "$memes_dir" && -z "$situations_file" ]]; then
  echo "At least one content source is required" >&2
  usage >&2
  exit 2
fi
if [[ -n "$memes_dir" && ! -d "$memes_dir" ]]; then
  echo "Memes directory not found: $memes_dir" >&2
  exit 2
fi
if [[ -n "$situations_file" && ! -f "$situations_file" ]]; then
  echo "Situations file not found: $situations_file" >&2
  exit 2
fi

for required_command in file curl jq mktemp; do
  command -v "$required_command" >/dev/null 2>&1 || {
    echo "Required command not found: $required_command" >&2
    exit 2
  }
done

admin_api_base="${ADMIN_API_BASE:-http://127.0.0.1:8080}"
admin_api_base="${admin_api_base%/}"
admin_token="${ADMIN_TOKEN:-}"
if [[ "$dry_run" != true && -z "$admin_token" ]]; then
  echo "ADMIN_TOKEN is required for import" >&2
  exit 2
fi

work_dir="$(mktemp -d "${TMPDIR:-/tmp}/memes-content-import.XXXXXX")"
cleanup() {
  if [[ -n "$work_dir" && -d "$work_dir" ]]; then
    rm -rf -- "$work_dir"
  fi
}
trap cleanup EXIT
mkdir -p "$work_dir/images"

max_upload_bytes=$((5 * 1024 * 1024))
prepared=0
uploaded=0
skipped=0
failed=0

extension_for_mime() {
  case "$1" in
    image/jpeg) echo "jpg" ;;
    image/png) echo "png" ;;
    image/gif) echo "gif" ;;
    image/webp) echo "webp" ;;
    *) return 1 ;;
  esac
}

normalize_image() {
  local source="$1"
  local source_mime stem extension destination converted_mime size suffix
  source_mime="$(file -b --mime-type "$source")"
  stem="$(basename "$source")"
  stem="${stem%.*}"

  if [[ "$source_mime" == "image/avif" ]]; then
    extension="jpg"
    destination="$work_dir/images/${stem}.${extension}"
    if command -v sips >/dev/null 2>&1; then
      sips -s format jpeg "$source" --out "$destination" >/dev/null
    elif command -v magick >/dev/null 2>&1; then
      magick "$source" "$destination"
    else
      echo "Cannot convert AVIF without sips or ImageMagick: $source" >&2
      return 1
    fi
  else
    if ! extension="$(extension_for_mime "$source_mime")"; then
      echo "Unsupported image type $source_mime: $source" >&2
      return 1
    fi
    destination="$work_dir/images/${stem}.${extension}"
    if [[ -e "$destination" ]]; then
      suffix="$(cksum < "$source" | awk '{print $1}')"
      destination="$work_dir/images/${stem}-${suffix}.${extension}"
    fi
    cp "$source" "$destination"
  fi

  converted_mime="$(file -b --mime-type "$destination")"
  if ! extension_for_mime "$converted_mime" >/dev/null; then
    echo "Normalization produced unsupported type $converted_mime: $source" >&2
    return 1
  fi
  size="$(wc -c < "$destination" | tr -d ' ')"
  if (( size > max_upload_bytes )); then
    echo "Normalized image exceeds 5 MB: $source ($size bytes)" >&2
    return 1
  fi
  printf '%s\n' "$destination"
}

upload_meme() {
  local image_path="$1"
  local title="$2"
  local response_file="$work_dir/meme-response.json"
  local status
  if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
    --request POST "$admin_api_base/api/v1/admin/memes" \
    --header "Authorization: Bearer $admin_token" \
    --form "file=@${image_path}" \
    --form-string "title=$title" \
    --form-string "language=ru")"; then
    echo "Upload request failed: $image_path" >&2
    return 1
  fi
  case "$status" in
    201)
      uploaded=$((uploaded + 1))
      echo "Draft meme uploaded: $(basename "$image_path")"
      ;;
    409)
      skipped=$((skipped + 1))
      echo "Duplicate meme skipped: $(basename "$image_path")"
      ;;
    *)
      echo "Meme upload failed with HTTP $status: $(basename "$image_path")" >&2
      jq -r '.error // empty' "$response_file" >&2 || true
      return 1
      ;;
  esac
}

if [[ -n "$memes_dir" ]]; then
  while IFS= read -r -d '' source; do
    if normalized="$(normalize_image "$source")"; then
      prepared=$((prepared + 1))
      if [[ "$dry_run" == true ]]; then
        echo "Image ready: $(basename "$source") -> $(basename "$normalized")"
      else
        title="$(basename "$normalized")"
        title="${title%.*}"
        title="${title//_/ }"
        if ! upload_meme "$normalized" "$title"; then
          failed=$((failed + 1))
        fi
      fi
    else
      failed=$((failed + 1))
    fi
  done < <(find "$memes_dir" -maxdepth 1 -type f -print0 | sort -z)
fi

import_situations() {
  local known_texts="$work_dir/existing-situations.txt"
  local response_file="$work_dir/situation-response.json"
  local status payload text
  : > "$known_texts"

  if [[ "$dry_run" != true ]]; then
    if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
      "$admin_api_base/api/v1/admin/situations?limit=500" \
      --header "Authorization: Bearer $admin_token")"; then
      echo "Failed to load existing situations" >&2
      return 1
    fi
    if [[ "$status" != "200" ]]; then
      echo "Loading situations failed with HTTP $status" >&2
      jq -r '.error // empty' "$response_file" >&2 || true
      return 1
    fi
    jq -r '.situations[]?.text' "$response_file" > "$known_texts"
  fi

  while IFS= read -r text || [[ -n "$text" ]]; do
    text="${text%$'\r'}"
    [[ -n "${text//[[:space:]]/}" ]] || continue
    prepared=$((prepared + 1))
    if [[ "$dry_run" == true ]]; then
      echo "Situation ready: $text"
      continue
    fi
    if grep -Fqx -- "$text" "$known_texts"; then
      skipped=$((skipped + 1))
      echo "Duplicate situation skipped: $text"
      continue
    fi
    payload="$(jq -n --arg text "$text" '{text: $text, language: "ru", tagIds: []}')"
    if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
      --request POST "$admin_api_base/api/v1/admin/situations" \
      --header "Authorization: Bearer $admin_token" \
      --header "Content-Type: application/json" \
      --data "$payload")"; then
      echo "Situation upload request failed: $text" >&2
      failed=$((failed + 1))
      continue
    fi
    if [[ "$status" == "201" ]]; then
      uploaded=$((uploaded + 1))
      printf '%s\n' "$text" >> "$known_texts"
      echo "Draft situation uploaded: $text"
    else
      echo "Situation upload failed with HTTP $status: $text" >&2
      jq -r '.error // empty' "$response_file" >&2 || true
      failed=$((failed + 1))
    fi
  done < "$situations_file"
}

if [[ -n "$situations_file" ]]; then
  import_situations || failed=$((failed + 1))
fi

echo "Prepared: $prepared; uploaded: $uploaded; skipped: $skipped; failed: $failed"
if (( failed > 0 )); then
  exit 1
fi
