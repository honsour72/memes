# Deploying Meme Game to a VPS

Target setup:

- Ubuntu VPS with Docker Compose and nginx.
- `docker compose` manages Postgres, backend, frontend, and the backup job.
- Host nginx terminates TLS and proxies to the frontend/backend containers on `127.0.0.1`.

## 1. Layout

Clone the repo onto the server, for example into `/opt/memes`:

```bash
sudo mkdir -p /opt/memes
sudo chown "$USER":"$USER" /opt/memes
git clone <your-repo-url> /opt/memes
cd /opt/memes
```

Create `.env` next to `docker-compose.yml`. Do not commit it:

```dotenv
DB_USER=memes-admin
DB_PASSWORD=<openssl-rand-hex-32>
DB_NAME=memes
DB_PORT=6404
BACKEND_PORT=8080
FRONTEND_PORT=8081
FRONTEND_BIND=127.0.0.1
TRUST_PROXY_HEADERS=true
ALLOWED_ORIGINS=
ADMIN_USERNAME=<private-admin-name>
ADMIN_PASSWORD=<long-unique-password>
ADMIN_SESSION_SECRET=<openssl-rand-hex-32>
ADMIN_TOKEN=
TELEGRAM_BOT_TOKEN=
TELEGRAM_CHAT_ID=
VITE_API_BASE=
VITE_HOST_IP=
VITE_PUBLIC_ORIGIN=https://memes.example.com
```

Notes:
- Generate independent database and session secrets with `openssl rand -hex 32`.
- Keep `FRONTEND_BIND=127.0.0.1`. Public traffic must enter through the host nginx.
- `TRUST_PROXY_HEADERS=true` is safe here only because nginx overwrites the
  forwarded address and scheme headers and the backend port remains on loopback.
- Leave `VITE_API_BASE` empty for the standard single-domain setup. The frontend
  uses `window.location.origin`, and nginx proxies `/api/v1` and `/static` to
  the backend.
- Set `VITE_PUBLIC_ORIGIN` to the final HTTPS origin before building so invite
  links and QR codes never contain an internal address.
- If the API is intentionally served from a different origin, set
  `VITE_API_BASE` before `docker compose build`; it is baked into the frontend
  image.
- Browser admin login is enabled only when username, password, and session
  secret are all set. Leave `ADMIN_TOKEN` empty unless a trusted script needs it.
- Uploads and database state live in Docker volumes: `memes-uploads` and `memes-pgdata`.

## 2. Start the stack

```bash
cd /opt/memes
docker compose config -q
docker compose up -d --build --wait
```

What this does:
- starts Postgres
- builds and starts the backend container
- builds and starts the frontend container
- applies embedded migrations on backend startup

The backend is published on `127.0.0.1:8080`, the frontend on
`127.0.0.1:8081`, so only local processes can reach them. Do not open either
port in the VPS firewall.

## 3. Nginx

Install the sample config:

```bash
sudo cp deploy/nginx.conf.example /etc/nginx/sites-available/memes
sudo ln -s /etc/nginx/sites-available/memes /etc/nginx/sites-enabled/memes
sudo nginx -t && sudo systemctl reload nginx
```

Adjust:
- `server_name`
- `ssl_certificate`
- `ssl_certificate_key`

The example returns `/metrics` only to a loopback client. Prometheus may also
scrape `127.0.0.1:8080/metrics` directly; the browser-facing frontend always
returns 404 for that path.

## 4. Verify

```bash
curl --fail http://127.0.0.1:8080/health
curl --fail http://127.0.0.1:8080/metrics >/dev/null
curl --fail http://127.0.0.1:8081/ >/dev/null
curl --write-out '%{http_code}\n' --output /dev/null http://127.0.0.1:8081/metrics # expect 404
```

Then verify the public domain through nginx:

```bash
curl --fail https://memes.example.com/health
```

From a machine outside the VPS, run the read-only production smoke:

```bash
MEMES_BASE_URL=https://memes.example.com ./scripts/production-smoke.sh
```

Then open the site and run a real match from at least two independent browser
profiles or devices. The script checks reachability and headers; it does not
replace the multiplayer acceptance pass.

## 5. Content before the first game

The baseline migration creates the approved explicit tag taxonomy, but
production still needs a reviewed meme collection and situation collection.
Import real content through `/admin`; do not add placeholder rows merely to make
the first game start. Content created manually in the admin UI remains an
inactive draft. The trusted importer is for an already reviewed collection: it
validates every record through the same Admin API and then activates each newly
created record. If activation fails, the record stays inactive and the import
exits with an error.

The repository includes a safe API importer. Run its dry mode first on the
machine holding the source files; sources are never modified:

```bash
./scripts/import-pictures.sh --dry-run \
  --memes-dir /path/to/pictures \
  --meme-tags-file /path/to/meme-tags.tsv \
  --situations-file /path/to/situations.txt \
  --situation-tags-file /path/to/situation-tags.tsv
```

For the real import, temporarily configure `ADMIN_TOKEN` on the backend and
pass the same secret to the script:

```bash
ADMIN_API_BASE=https://memes.example.com \
ADMIN_TOKEN='<temporary-trusted-script-token>' \
./scripts/import-pictures.sh \
  --memes-dir /path/to/pictures \
  --meme-tags-file /path/to/meme-tags.tsv \
  --situations-file /path/to/situations.txt \
  --situation-tags-file /path/to/situation-tags.tsv
```

The importer sends every record through the Admin API, so MIME, dimensions,
size, duplicate image hash and tag rules are enforced. AVIF sources are
converted in a temporary directory using macOS `sips` or ImageMagick `magick`;
mislabelled JPEG/PNG/GIF/WebP files get the correct temporary extension. Exact
duplicate situations and duplicate image hashes are skipped on reruns. A
situation tag manifest is a TSV file containing the physical source line number
and comma-separated tag slugs. Prefix a slug with `!` (for example,
`4<TAB>!cnb-tech`) to make the importer verify that the admin tag is active,
applies to situations and requires explicit selection. On a rerun, missing tags
are added to an existing exact-text situation without removing its other tags or
changing its active state. Remove the temporary `ADMIN_TOKEN` from the
deployment after import if scripts no longer need it.

A meme tag manifest uses the same two-column TSV format, but its first column
is the exact source filename rather than a situation line number. Every listed
file must exist directly inside `--memes-dir`; duplicate filenames, unknown
files and invalid tag slugs abort the import before uploads begin. For example:

```text
bike_fall_1.jpg<TAB>!nsfw
```

For situations containing dialogue or other embedded line breaks, use JSONL
instead of the line-based text file and separate manifest:

```bash
./scripts/import-pictures.sh --dry-run \
  --situations-jsonl /path/to/situations.jsonl
```

Each line is one JSON object. Its required `text` string may contain escaped
`\n` characters; the optional `tagSlugs` array uses the same slug syntax,
including the `!` explicit-only assertion:

```json
{"text":"Врач: выпиваете?\nЯ: только по праздникам","tagSlugs":["!private-team"]}
```

`--situations-file` and `--situations-jsonl` are mutually exclusive.

To preserve full hands for a situation-limited game, every selected meme pool
needs at least `players × hand size + (players − 1) × (rounds − 1)` unique
active memes. Every selected situation pool needs at least the round limit.

## 6. Backups

The compose stack includes an on-demand backup job:

```bash
docker compose run --rm backup
```

Artifacts are written into the `memes-backups` volume:
- `<timestamp>/memes.sql`
- `<timestamp>/memes-uploads.tar.gz`

This captures both:
- Postgres data via `pg_dump`
- uploaded meme files from the shared uploads volume

## 7. Rolling updates

Update the repo, then rebuild/restart the stack:

```bash
git fetch --tags --prune
git checkout <approved-release-tag-or-commit>
docker compose config -q
docker compose up -d --build --wait
```

If a migration fails, the backend container exits and keeps the SQL error in:

```bash
docker compose logs backend
```

Because MVP1 has one baseline migration and no production database yet, stop
and fix that baseline before the first release. After production contains data,
never rewrite an already applied migration; add a new forward migration.

## 8. Grafana dashboards

The repo ships two importable Grafana dashboards:

- `deploy/grafana/memes-runtime-dashboard.json`
- `deploy/grafana/memes-product-dashboard.json`

Use them against a Prometheus datasource scraping `http://127.0.0.1:8080/metrics`.

Suggested minimal Prometheus scrape job:

```yaml
scrape_configs:
  - job_name: memes
    static_configs:
      - targets: ["127.0.0.1:8080"]
```

What the dashboards cover:
- runtime: active matches, websocket clients, route RPS, request status mix, p95 latency
- product: join/start/gameplay route volume, audience load, p95 flow latency
