#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  scripts/import-pictures.sh [--dry-run] [--memes-dir DIR]
    [--meme-tags-file TSV]
    [--situations-file FILE] [--situation-tags-file TSV]
    [--situations-jsonl FILE]

Imports reviewed content through the Admin API and activates each newly created
record. Source files are not modified. Images are copied to a temporary directory
with extensions matching their real MIME type; AVIF files are converted to JPEG
with sips or ImageMagick.
Situation tag manifests contain a physical source line number and comma-separated
tag slugs. Prefix a slug with ! when it must be configured as explicit-only.
Meme tag manifests use the source filename instead of a line number.
JSONL sources contain one object per situation with a text string and optional
tagSlugs array; embedded newlines in text are preserved.

Environment for a real import:
  ADMIN_API_BASE  Backend origin, default http://127.0.0.1:8080
  ADMIN_TOKEN     Required trusted-script bearer token
EOF
}

dry_run=false
memes_dir=""
meme_tags_file=""
situations_file=""
situation_tags_file=""
situations_jsonl=""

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
    --meme-tags-file)
      [[ $# -ge 2 ]] || { echo "--meme-tags-file requires a path" >&2; exit 2; }
      meme_tags_file="$2"
      shift 2
      ;;
    --situations-file)
      [[ $# -ge 2 ]] || { echo "--situations-file requires a path" >&2; exit 2; }
      situations_file="$2"
      shift 2
      ;;
    --situation-tags-file)
      [[ $# -ge 2 ]] || { echo "--situation-tags-file requires a path" >&2; exit 2; }
      situation_tags_file="$2"
      shift 2
      ;;
    --situations-jsonl)
      [[ $# -ge 2 ]] || { echo "--situations-jsonl requires a path" >&2; exit 2; }
      situations_jsonl="$2"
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

if [[ -z "$memes_dir" && -z "$situations_file" && -z "$situations_jsonl" ]]; then
  echo "At least one content source is required" >&2
  usage >&2
  exit 2
fi
if [[ -n "$memes_dir" && ! -d "$memes_dir" ]]; then
  echo "Memes directory not found: $memes_dir" >&2
  exit 2
fi
if [[ -n "$meme_tags_file" && ! -f "$meme_tags_file" ]]; then
  echo "Meme tags file not found: $meme_tags_file" >&2
  exit 2
fi
if [[ -n "$meme_tags_file" && -z "$memes_dir" ]]; then
  echo "--meme-tags-file requires --memes-dir" >&2
  exit 2
fi
if [[ -n "$situations_file" && ! -f "$situations_file" ]]; then
  echo "Situations file not found: $situations_file" >&2
  exit 2
fi
if [[ -n "$situation_tags_file" && ! -f "$situation_tags_file" ]]; then
  echo "Situation tags file not found: $situation_tags_file" >&2
  exit 2
fi
if [[ -n "$situation_tags_file" && -z "$situations_file" ]]; then
  echo "--situation-tags-file requires --situations-file" >&2
  exit 2
fi
if [[ -n "$situations_jsonl" && ! -f "$situations_jsonl" ]]; then
  echo "Situations JSONL file not found: $situations_jsonl" >&2
  exit 2
fi
if [[ -n "$situations_file" && -n "$situations_jsonl" ]]; then
  echo "--situations-file and --situations-jsonl are mutually exclusive" >&2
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
updated=0
skipped=0
failed=0

validate_situation_tags_manifest() {
  local source_line_count
  [[ -n "$situation_tags_file" ]] || return 0
  source_line_count="$(awk 'END { print NR + 0 }' "$situations_file")"
  awk -F '\t' -v max_line="$source_line_count" '
    function trim(value) {
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      return value
    }
    /^[[:space:]]*($|#)/ { next }
    {
      line_number = trim($1)
      specs = trim($2)
      if (NF != 2) {
        printf "Invalid situation tag manifest row %d: expected two tab-separated fields\n", NR > "/dev/stderr"
        invalid = 1
        next
      }
      if (line_number !~ /^[0-9]+$/ || line_number < 1 || line_number > max_line) {
        printf "Invalid source line at manifest row %d: %s (expected 1..%d)\n", NR, line_number, max_line > "/dev/stderr"
        invalid = 1
      } else if (seen[line_number]++) {
        printf "Duplicate source line at manifest row %d: %s\n", NR, line_number > "/dev/stderr"
        invalid = 1
      }
      count = split(specs, tags, ",")
      if (specs == "" || count < 1) {
        printf "Missing tag slug at manifest row %d\n", NR > "/dev/stderr"
        invalid = 1
      }
      for (i = 1; i <= count; i++) {
        tag = trim(tags[i])
        if (tag !~ /^!?[a-z0-9][a-z0-9-]*$/) {
          printf "Invalid tag slug at manifest row %d: %s\n", NR, tag > "/dev/stderr"
          invalid = 1
        }
      }
    }
    END { exit invalid ? 1 : 0 }
  ' "$situation_tags_file"
}

validate_meme_tags_manifest() {
  local filename tag_specs extra
  [[ -n "$meme_tags_file" ]] || return 0
  awk -F '\t' '
    function trim(value) {
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      return value
    }
    /^[[:space:]]*($|#)/ { next }
    {
      filename = trim($1)
      specs = trim($2)
      if (NF != 2) {
        printf "Invalid meme tag manifest row %d: expected two tab-separated fields\n", NR > "/dev/stderr"
        invalid = 1
        next
      }
      if (filename == "" || filename == "." || filename == ".." || filename ~ /\//) {
        printf "Invalid meme filename at manifest row %d: %s\n", NR, filename > "/dev/stderr"
        invalid = 1
      } else if (seen[filename]++) {
        printf "Duplicate meme filename at manifest row %d: %s\n", NR, filename > "/dev/stderr"
        invalid = 1
      }
      count = split(specs, tags, ",")
      if (specs == "" || count < 1) {
        printf "Missing tag slug at manifest row %d\n", NR > "/dev/stderr"
        invalid = 1
      }
      for (i = 1; i <= count; i++) {
        tag = trim(tags[i])
        if (tag !~ /^!?[a-z0-9][a-z0-9-]*$/) {
          printf "Invalid tag slug at manifest row %d: %s\n", NR, tag > "/dev/stderr"
          invalid = 1
        }
      }
    }
    END { exit invalid ? 1 : 0 }
  ' "$meme_tags_file"
  while IFS=$'\t' read -r filename tag_specs extra || [[ -n "$filename" ]]; do
    filename="${filename%$'\r'}"
    [[ -n "${filename//[[:space:]]/}" && "${filename#\#}" == "$filename" ]] || continue
    if [[ ! -f "$memes_dir/$filename" ]]; then
      echo "Tagged meme source not found: $memes_dir/$filename" >&2
      return 1
    fi
  done < "$meme_tags_file"
}

tag_specs_for_line() {
  local source_line="$1"
  [[ -n "$situation_tags_file" ]] || return 0
  awk -F '\t' -v source_line="$source_line" '
    /^[[:space:]]*($|#)/ { next }
    $1 == source_line {
      value = $2
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      print value
      exit
    }
  ' "$situation_tags_file"
}

meme_tag_specs_for_filename() {
  local source_filename="$1"
  [[ -n "$meme_tags_file" ]] || return 0
  awk -F '\t' -v source_filename="$source_filename" '
    /^[[:space:]]*($|#)/ { next }
    $1 == source_filename {
      value = $2
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      print value
      exit
    }
  ' "$meme_tags_file"
}

validate_situation_tags_manifest
validate_meme_tags_manifest

situation_records="$work_dir/situation-records.jsonl"
prepare_situation_records() {
  local text line_number tag_specs
  : > "$situation_records"
  if [[ -n "$situations_jsonl" ]]; then
    if ! jq -c '
      if type != "object" then error("situation record must be an object")
      elif (.text | type) != "string" or (.text | test("\\S") | not) then error("situation text must be a non-empty string")
      elif has("tagSlugs") and (.tagSlugs | type) != "array" then error("tagSlugs must be an array")
      elif any(.tagSlugs[]?; type != "string" or (test("^!?[a-z0-9][a-z0-9-]*$") | not)) then error("tagSlugs contains an invalid slug")
      else {text: .text, tagSpecs: ((.tagSlugs // []) | join(","))}
      end
    ' "$situations_jsonl" > "$situation_records.tmp"; then
      echo "Invalid situations JSONL: $situations_jsonl" >&2
      return 1
    fi
    mv "$situation_records.tmp" "$situation_records"
    return 0
  fi
  [[ -n "$situations_file" ]] || return 0
  line_number=0
  while IFS= read -r text || [[ -n "$text" ]]; do
    line_number=$((line_number + 1))
    text="${text%$'\r'}"
    [[ -n "${text//[[:space:]]/}" ]] || continue
    tag_specs="$(tag_specs_for_line "$line_number")"
    jq -cn --arg text "$text" --arg tag_specs "$tag_specs" \
      '{text: $text, tagSpecs: $tag_specs}' >> "$situation_records"
  done < "$situations_file"
}

prepare_situation_records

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

meme_tags_response="$work_dir/meme-tags-response.json"
load_meme_admin_tags() {
  local status
  [[ "$dry_run" != true && -n "$meme_tags_file" ]] || return 0
  if ! status="$(curl --silent --show-error --output "$meme_tags_response" --write-out '%{http_code}' \
    "$admin_api_base/api/v1/admin/tags" \
    --header "Authorization: Bearer $admin_token")"; then
    echo "Failed to load admin tags for memes" >&2
    return 1
  fi
  if [[ "$status" != "200" ]]; then
    echo "Loading admin tags for memes failed with HTTP $status" >&2
    jq -r '.error // empty' "$meme_tags_response" >&2 || true
    return 1
  fi
}

resolve_meme_tag_ids() {
  local tag_specs="$1"
  local tag_ids='[]'
  local requested_tag require_explicit existing_count existing
  local -a requested_tags
  [[ -n "$tag_specs" ]] || { printf '[]\n'; return 0; }
  IFS=',' read -r -a requested_tags <<< "$tag_specs"
  for requested_tag in "${requested_tags[@]}"; do
    requested_tag="${requested_tag#${requested_tag%%[![:space:]]*}}"
    requested_tag="${requested_tag%${requested_tag##*[![:space:]]}}"
    require_explicit=false
    if [[ "$requested_tag" == !* ]]; then
      require_explicit=true
      requested_tag="${requested_tag#!}"
    fi
    existing_count="$(jq --arg slug "$requested_tag" '[.tags[]? | select(.slug == $slug)] | length' "$meme_tags_response")"
    if [[ "$existing_count" != "1" ]]; then
      echo "Tag must resolve to exactly one admin tag: $requested_tag" >&2
      return 1
    fi
    existing="$(jq -c --arg slug "$requested_tag" '.tags[] | select(.slug == $slug)' "$meme_tags_response")"
    if ! jq -e '.isActive == true and (.appliesTo == "meme" or .appliesTo == "both")' >/dev/null <<< "$existing"; then
      echo "Tag is inactive or cannot be assigned to memes: $requested_tag" >&2
      return 1
    fi
    if [[ "$require_explicit" == true ]] && ! jq -e '.requiresExplicitSelection == true' >/dev/null <<< "$existing"; then
      echo "Tag is not configured as explicit-only: $requested_tag" >&2
      return 1
    fi
    tag_ids="$(jq -c --arg id "$(jq -r '.id' <<< "$existing")" '. + [$id] | unique' <<< "$tag_ids")"
  done
  printf '%s\n' "$tag_ids"
}

load_meme_admin_tags

activate_imported_record() {
  local resource="$1"
  local record_id="$2"
  local response_file="$3"
  local status
  if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
    --request PATCH "$admin_api_base/api/v1/admin/$resource/$record_id" \
    --header "Authorization: Bearer $admin_token" \
    --header "Content-Type: application/json" \
    --data '{"isActive":true}')"; then
    echo "Activation request failed for $resource/$record_id" >&2
    return 1
  fi
  if [[ "$status" != "200" ]]; then
    echo "Activation failed with HTTP $status for $resource/$record_id" >&2
    jq -r '.error // empty' "$response_file" >&2 || true
    return 1
  fi
}

upload_meme() {
  local image_path="$1"
  local title="$2"
  local tag_ids="$3"
  local response_file="$work_dir/meme-response.json"
  local status tag_ids_csv meme_id
  tag_ids_csv="$(jq -r 'join(",")' <<< "$tag_ids")"
  if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
    --request POST "$admin_api_base/api/v1/admin/memes" \
    --header "Authorization: Bearer $admin_token" \
    --form "file=@${image_path}" \
    --form-string "title=$title" \
    --form-string "language=ru" \
    --form-string "tagIds=$tag_ids_csv")"; then
    echo "Upload request failed: $image_path" >&2
    return 1
  fi
  case "$status" in
    201)
      meme_id="$(jq -r '.meme.id // empty' "$response_file")"
      if [[ -z "$meme_id" ]] || ! activate_imported_record "memes" "$meme_id" "$response_file"; then
        echo "Meme was created as an inactive draft but could not be activated: $(basename "$image_path")" >&2
        return 1
      fi
      uploaded=$((uploaded + 1))
      echo "Active meme uploaded: $(basename "$image_path")"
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
      source_filename="$(basename "$source")"
      tag_specs="$(meme_tag_specs_for_filename "$source_filename")"
      prepared=$((prepared + 1))
      if [[ "$dry_run" == true ]]; then
        if [[ -n "$tag_specs" ]]; then
          echo "Image ready [tags: $tag_specs]: $source_filename -> $(basename "$normalized")"
        else
          echo "Image ready: $source_filename -> $(basename "$normalized")"
        fi
      else
        if ! tag_ids="$(resolve_meme_tag_ids "$tag_specs")"; then
          failed=$((failed + 1))
          continue
        fi
        title="$(basename "$normalized")"
        title="${title%.*}"
        title="${title//_/ }"
        if ! upload_meme "$normalized" "$title" "$tag_ids"; then
          failed=$((failed + 1))
        fi
      fi
    else
      failed=$((failed + 1))
    fi
  done < <(find "$memes_dir" -maxdepth 1 -type f -print0 | sort -z)
fi

import_situations() {
  local existing_situations="$work_dir/existing-situations.json"
  local tags_response="$work_dir/tags-response.json"
  local response_file="$work_dir/situation-response.json"
  local status payload record text tag_specs tag_ids existing_count existing
  local current_tag_ids merged_tag_ids situation_id returned_situation
  local requested_tag require_explicit offset batch_count
  local -a requested_tags
  printf '[]\n' > "$existing_situations"

  if [[ "$dry_run" != true ]]; then
    offset=0
    while true; do
      if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
        "$admin_api_base/api/v1/admin/situations?limit=500&offset=$offset" \
        --header "Authorization: Bearer $admin_token")"; then
        echo "Failed to load existing situations" >&2
        return 1
      fi
      if [[ "$status" != "200" ]]; then
        echo "Loading situations failed with HTTP $status" >&2
        jq -r '.error // empty' "$response_file" >&2 || true
        return 1
      fi
      batch_count="$(jq '.situations // [] | length' "$response_file")"
      jq -cs '.[0] + (.[1].situations // [])' "$existing_situations" "$response_file" \
        > "$existing_situations.tmp"
      mv "$existing_situations.tmp" "$existing_situations"
      (( batch_count == 500 )) || break
      offset=$((offset + batch_count))
    done

    if jq -e 'select(.tagSpecs != "")' "$situation_records" >/dev/null; then
      if ! status="$(curl --silent --show-error --output "$tags_response" --write-out '%{http_code}' \
        "$admin_api_base/api/v1/admin/tags" \
        --header "Authorization: Bearer $admin_token")"; then
        echo "Failed to load admin tags" >&2
        return 1
      fi
      if [[ "$status" != "200" ]]; then
        echo "Loading admin tags failed with HTTP $status" >&2
        jq -r '.error // empty' "$tags_response" >&2 || true
        return 1
      fi
    fi
  fi

  while IFS= read -r record; do
    text="$(jq -r '.text' <<< "$record")"
    tag_specs="$(jq -r '.tagSpecs' <<< "$record")"
    prepared=$((prepared + 1))
    if [[ "$dry_run" == true ]]; then
      if [[ -n "$tag_specs" ]]; then
        echo "Situation ready [tags: $tag_specs]: $text"
      else
        echo "Situation ready: $text"
      fi
      continue
    fi

    tag_ids='[]'
    if [[ -n "$tag_specs" ]]; then
      IFS=',' read -r -a requested_tags <<< "$tag_specs"
      for requested_tag in "${requested_tags[@]}"; do
        requested_tag="${requested_tag#${requested_tag%%[![:space:]]*}}"
        requested_tag="${requested_tag%${requested_tag##*[![:space:]]}}"
        require_explicit=false
        if [[ "$requested_tag" == !* ]]; then
          require_explicit=true
          requested_tag="${requested_tag#!}"
        fi
        existing_count="$(jq --arg slug "$requested_tag" '[.tags[]? | select(.slug == $slug)] | length' "$tags_response")"
        if [[ "$existing_count" != "1" ]]; then
          echo "Tag must resolve to exactly one admin tag: $requested_tag" >&2
          failed=$((failed + 1))
          tag_ids=''
          break
        fi
        existing="$(jq -c --arg slug "$requested_tag" '.tags[] | select(.slug == $slug)' "$tags_response")"
        if ! jq -e '.isActive == true and (.appliesTo == "situation" or .appliesTo == "both")' >/dev/null <<< "$existing"; then
          echo "Tag is inactive or cannot be assigned to situations: $requested_tag" >&2
          failed=$((failed + 1))
          tag_ids=''
          break
        fi
        if [[ "$require_explicit" == true ]] && ! jq -e '.requiresExplicitSelection == true' >/dev/null <<< "$existing"; then
          echo "Tag is not configured as explicit-only: $requested_tag" >&2
          failed=$((failed + 1))
          tag_ids=''
          break
        fi
        tag_ids="$(jq -c --arg id "$(jq -r '.id' <<< "$existing")" '. + [$id] | unique' <<< "$tag_ids")"
      done
      [[ -n "$tag_ids" ]] || continue
    fi

    existing_count="$(jq --arg text "$text" '[.[] | select(.text == $text)] | length' "$existing_situations")"
    if (( existing_count > 1 )); then
      echo "Multiple existing situations have identical text; refusing ambiguous update: $text" >&2
      failed=$((failed + 1))
      continue
    fi
    if [[ "$existing_count" == "1" ]]; then
      existing="$(jq -c --arg text "$text" '.[] | select(.text == $text)' "$existing_situations")"
      current_tag_ids="$(jq -c '(.tagIds // []) | unique' <<< "$existing")"
      merged_tag_ids="$(jq -c --argjson desired "$tag_ids" '(.tagIds // []) + $desired | unique' <<< "$existing")"
      if [[ "$current_tag_ids" == "$merged_tag_ids" ]]; then
        skipped=$((skipped + 1))
        echo "Existing situation already up to date: $text"
        continue
      fi
      situation_id="$(jq -r '.id' <<< "$existing")"
      payload="$(jq -n --argjson tag_ids "$merged_tag_ids" '{tagIds: $tag_ids}')"
      if ! status="$(curl --silent --show-error --output "$response_file" --write-out '%{http_code}' \
        --request PATCH "$admin_api_base/api/v1/admin/situations/$situation_id" \
        --header "Authorization: Bearer $admin_token" \
        --header "Content-Type: application/json" \
        --data "$payload")"; then
        echo "Situation tag update request failed: $text" >&2
        failed=$((failed + 1))
        continue
      fi
      if [[ "$status" != "200" ]]; then
        echo "Situation tag update failed with HTTP $status: $text" >&2
        jq -r '.error // empty' "$response_file" >&2 || true
        failed=$((failed + 1))
        continue
      fi
      returned_situation="$(jq -c '.situation' "$response_file")"
      jq -c --arg id "$situation_id" --argjson updated "$returned_situation" \
        'map(if .id == $id then $updated else . end)' "$existing_situations" \
        > "$existing_situations.tmp"
      mv "$existing_situations.tmp" "$existing_situations"
      updated=$((updated + 1))
      echo "Situation tags updated: $text"
      continue
    fi

    payload="$(jq -n --arg text "$text" --argjson tag_ids "$tag_ids" '{text: $text, language: "ru", tagIds: $tag_ids}')"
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
      returned_situation="$(jq -c '.situation' "$response_file")"
      situation_id="$(jq -r '.id // empty' <<< "$returned_situation")"
      if [[ -z "$situation_id" ]] || ! activate_imported_record "situations" "$situation_id" "$response_file"; then
        echo "Situation was created as an inactive draft but could not be activated: $text" >&2
        jq -c --argjson created "$returned_situation" '. + [$created]' "$existing_situations" \
          > "$existing_situations.tmp"
        mv "$existing_situations.tmp" "$existing_situations"
        failed=$((failed + 1))
        continue
      fi
      returned_situation="$(jq -c '.situation' "$response_file")"
      uploaded=$((uploaded + 1))
      jq -c --argjson created "$returned_situation" '. + [$created]' "$existing_situations" \
        > "$existing_situations.tmp"
      mv "$existing_situations.tmp" "$existing_situations"
      echo "Active situation uploaded: $text"
    else
      echo "Situation upload failed with HTTP $status: $text" >&2
      jq -r '.error // empty' "$response_file" >&2 || true
      failed=$((failed + 1))
    fi
  done < "$situation_records"
}

if [[ -n "$situations_file" || -n "$situations_jsonl" ]]; then
  import_situations || failed=$((failed + 1))
fi

echo "Prepared: $prepared; uploaded: $uploaded; updated: $updated; skipped: $skipped; failed: $failed"
if (( failed > 0 )); then
  exit 1
fi
