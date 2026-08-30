# MVP1 Multiplayer E2E and Production Deployment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

**Goal:** Сделать полный многопользовательский сценарий воспроизводимым локально и безопасно выпустить проверенный MVP1 через Docker Compose, host nginx и TLS.

**Architecture:** Изолированный Compose project поднимает чистую PostgreSQL, backend и production frontend, применяет единственную baseline migration и загружает deterministic seed. Playwright управляет независимыми browser contexts для host, трёх игроков и публичного table. Production использует тот же Compose stack, опубликованный только на loopback, а host nginx завершает TLS и ограничивает публичную поверхность.

**Tech Stack:** Docker Compose, PostgreSQL 16, Go backend, React/Vite build, Playwright, nginx, Bash, curl.

**Spec:** docs/superpowers/specs/2026-08-30-mvp1-product-and-ui-design.md

## Global Constraints

- E2E работает на чистой БД, развёрнутой только backend/migrations/001_init.sql.
- E2E проверяет leader_only и vote_only с host, тремя players и public table.
- Table не занимает player slot и не отправляет credentials.
- Live submissions and author names видны до завершения сбора.
- Own hand private; после submit доступна read-only.
- Production browser traffic same-origin over HTTPS/WSS.
- Backend and frontend ports in production bind to 127.0.0.1.
- TRUST_PROXY_HEADERS=true используется только за nginx, который перезаписывает X-Real-IP.
- ALLOWED_ORIGINS содержит точный public HTTPS origin.
- Metrics не публикуются в интернет.
- Перед external deploy нужны точные SSH host, domain, deploy directory и TLS details.
- Перед production mutation создаётся backup и фиксируется rollback commit.
- Не создавать вторую SQL migration.

---

### Task 1: Создать изолированный deterministic E2E stack

**Files:**
- Create: backend/testdata/e2e_seed.sql
- Create: docker-compose.e2e.yml
- Create: scripts/run-e2e.sh
- Modify: frontend/package.json
- Modify: frontend/playwright.config.ts

**Interfaces:**
- Produces: scripts/run-e2e.sh without arguments.
- Produces: E2E_BASE_URL=http://127.0.0.1:18081.
- Produces: seeded active memes/situations without tags.
- Consumes: root docker-compose.yml and embedded 001_init.sql.

- [ ] **Step 1: Написать seed SQL**

~~~sql
INSERT INTO memes (title, image_url)
SELECT
  'E2E meme ' || n,
  '/static/placeholder/d9ff43/E2E-' || n
FROM generate_series(1, 48) AS n;

INSERT INTO situations (text)
SELECT 'E2E situation ' || n
FROM generate_series(1, 6) AS n;
~~~

Не добавлять schema DDL или migration bookkeeping.

- [ ] **Step 2: Создать Compose override**

docker-compose.e2e.yml меняет только:
- db port 16404;
- backend port 18080;
- frontend port 18081 and bind 127.0.0.1;
- DB name memes_e2e;
- admin disabled;
- TRUST_PROXY_HEADERS=true;
- ALLOWED_ORIGINS=http://127.0.0.1:18081;
- healthchecks backend /health and frontend /.

Volumes изолирует постоянное project name memes_e2e.

~~~yaml
services:
  db:
    environment:
      POSTGRES_USER: memes-e2e
      POSTGRES_PASSWORD: memes-e2e
      POSTGRES_DB: memes_e2e
    ports: !override
      - "127.0.0.1:16404:5432"
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U memes-e2e -d memes_e2e"]
  backend:
    environment:
      DATABASE_URL: postgres://memes-e2e:memes-e2e@db:5432/memes_e2e?sslmode=disable
      ADMIN_TOKEN: ""
      ADMIN_USERNAME: ""
      ADMIN_PASSWORD: ""
      ADMIN_SESSION_SECRET: ""
      TRUST_PROXY_HEADERS: "true"
      ALLOWED_ORIGINS: http://127.0.0.1:18081
    ports: !override
      - "127.0.0.1:18080:8080"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/health"]
  frontend:
    build:
      args:
        VITE_API_BASE: ""
        VITE_HOST_IP: ""
        VITE_API_PORT: ""
        VITE_PUBLIC_ORIGIN: http://127.0.0.1:18081
    ports: !override
      - "127.0.0.1:18081:80"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1/"]
volumes:
  memes-pgdata:
    name: memes_e2e_pgdata
  memes-uploads:
    name: memes_e2e_uploads
~~~

Зафиксировать minimum Docker Compose v2.24.4 because override port replacement uses `!override`.

- [ ] **Step 3: Написать runner with exact cleanup scope**

~~~bash
#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "$0")" && pwd)"
repo_dir="$(cd "$script_dir/.." && pwd)"
compose_project="memes_e2e"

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
compose exec -T db psql -v ON_ERROR_STOP=1 -U memes-admin -d memes_e2e \
  < "$repo_dir/backend/testdata/e2e_seed.sql"

cd "$repo_dir/frontend"
E2E_BASE_URL=http://127.0.0.1:18081 npx playwright test "$@"
~~~

Cleanup удаляет только volumes project memes_e2e.

- [ ] **Step 4: Подключить npm scripts**

~~~json
{
  "scripts": {
    "test:e2e": "../scripts/run-e2e.sh",
    "test:e2e:direct": "playwright test"
  }
}
~~~

playwright.config.ts uses workers=1 and stores trace, screenshot and video only on failure.

- [ ] **Step 5: Validate compose config**

~~~bash
chmod +x scripts/run-e2e.sh
docker compose -p memes_e2e -f docker-compose.yml -f docker-compose.e2e.yml config
~~~

Expected: valid config; E2E ports bind only 127.0.0.1.

- [ ] **Step 6: Run existing E2E through runner**

~~~bash
cd frontend
npm run test:e2e -- --grep "creates an authenticated host session"
~~~

Expected: PASS and isolated containers/volumes removed by trap.

- [ ] **Step 7: Commit**

~~~bash
git add backend/testdata/e2e_seed.sql docker-compose.e2e.yml scripts/run-e2e.sh frontend/package.json frontend/playwright.config.ts
git commit -m "test: add isolated multiplayer E2E stack"
~~~

---

### Task 2: Автоматизировать полный multiplayer flow в двух режимах

**Files:**
- Create: frontend/tests/e2e/helpers.ts
- Create: frontend/tests/e2e/multiplayer-game.spec.ts
- Verify accessible interface: frontend/src/ui/components/MemeCarousel.tsx
- Verify accessible interface: frontend/src/ui/components/SharedTable.tsx
- Verify accessible interface: frontend/src/ui/pages/CreateMatchPage.tsx

**Interfaces:**
- Produces: createRoom(page, winnerMode) returning code.
- Produces: joinRoom(browser, baseURL, code, name, device).
- Consumes accessible roles/names; data-testid only when no semantic selector exists.

- [ ] **Step 1: Написать helpers**

~~~ts
export async function joinRoom(
  browser: Browser,
  baseURL: string,
  code: string,
  name: string,
  device: BrowserContextOptions,
): Promise<{ context: BrowserContext; page: Page }> {
  const context = await browser.newContext({ ...device, baseURL });
  const page = await context.newPage();
  await page.goto("/match/" + code);
  await page.getByLabel("Имя").fill(name);
  await page.getByRole("button", { name: "Войти в игру" }).click();
  await expect(page).toHaveURL(new RegExp("/match/" + code + "/lobby$"));
  return { context, page };
}
~~~

createRoom opens settings, selects 4 players, the existing minimum of 5 situations, situation mode «Любые ситуации» and winner mode, then parses code from lobby URL. «Любые ситуации» is explicit because the isolated seed intentionally has no production taxonomy.

- [ ] **Step 2: Написать failing leader_only scenario**

Contexts:
- host Desktop Chrome;
- Alice Pixel 7;
- Bob iPad Mini;
- Cara Pixel 5;
- table Desktop Chrome without player session.

Assertions:
1. four names in lobby; table absent from roster;
2. host starts;
3. for each of 5 rounds, detect the rotating leader and submit the first card from the other three player pages;
4. after every submit, table immediately shows the author and one more meme;
5. each submitted page auto-selects «Общий стол»;
6. reopening «Моя рука» shows the reduced read-only hand before round completion and no submit action;
7. current leader controls appear only after the third eligible submit;
8. current leader picks one submission and the next round shows the next leader and «Раунд N из 5»;
9. after round 5 player pages reach results and table shows results;
10. overall winner, five named history entries and «Новая игра» are visible.

~~~ts
test("leader_only completes five live multiplayer rounds", async ({ browser, baseURL }) => {
  const host = await createRoom(browser, baseURL!, "leader_only");
  const players = await joinThreePlayers(browser, baseURL!, host.code);
  const table = await openPublicTable(browser, baseURL!, host.code);
  await host.page.getByRole("button", { name: "Начать игру" }).click();

  for (let round = 1; round <= 5; round += 1) {
    await submitForEveryNonLeader([host, ...players], table, round);
    await pickWinnerAsCurrentLeader([host, ...players], round);
  }

  await expect(table.getByRole("link", { name: "Новая игра" })).toBeVisible();
  await expect(table.getByRole("article", { name: /^Раунд / })).toHaveCount(5);
});
~~~

- [ ] **Step 3: Написать failing vote_only scenario**

In each of 5 rounds, after all eligible submissions:
- current rotating leader has neither leader-pick nor vote;
- each of the other three players, including the organizer whenever the organizer is not leader, can vote;
- own submission disabled;
- first eligible voter chooses the second eligible player's submission, while the other two choose the first eligible player's submission;
- that first eligible submission author gains exactly one point;
- no second vote action;
- leader rotates, and after round 5 final history/new game match leader scenario.

~~~ts
test("vote_only records one vote per eligible player in every round", async ({ browser, baseURL }) => {
  const game = await createFourPlayerGame(browser, baseURL!, "vote_only");
  for (let round = 1; round <= 5; round += 1) {
    const eligible = await game.submitForNonLeaderPlayers(round);
    await expect(game.currentLeader().getByRole("button", { name: "Проголосовать" })).toBeHidden();
    await game.vote(eligible[0], eligible[1]);
    await game.vote(eligible[1], eligible[0]);
    await game.vote(eligible[2], eligible[0]);
    for (const voter of eligible) {
      await expect(game.player(voter).getByRole("button", { name: "Проголосовать" })).toBeHidden();
    }
    await game.expectScoreDelta(eligible[0], 1);
  }
  await expect(game.table.getByRole("link", { name: "Новая игра" })).toBeVisible();
});
~~~

- [ ] **Step 4: Run and observe expected failures**

~~~bash
cd frontend
npm run test:e2e -- --grep "multiplayer"
~~~

Expected: FAIL until backend/frontend plans are implemented.

- [ ] **Step 5: Add only semantic selectors**

Preferred names:
- button «Выбрать мем NAME»;
- article «Мем от Alice»;
- tab «Моя рука» / «Общий стол»;
- status «Мемы: 2 из 3».

Do not couple tests to CSS classes or indexes.

~~~tsx
<article aria-label={`Мем от ${submission.playerName}`}>
  <MemeImage src={submission.meme.imageUrl} alt={`Мем ${submission.playerName}`} />
</article>
~~~

- [ ] **Step 6: Run multiplayer E2E**

~~~bash
cd frontend
npm run test:e2e -- --grep "multiplayer"
~~~

Expected: both modes PASS.

- [ ] **Step 7: Commit**

~~~bash
git add frontend/tests/e2e/helpers.ts frontend/tests/e2e/multiplayer-game.spec.ts
git commit -m "test: cover full multiplayer browser flows"
~~~

If accessibility changes were required, add only the exact changed component paths.

---

### Task 3: Проверить themes, responsive layout и reconnect

**Files:**
- Create: frontend/tests/e2e/responsive-and-reconnect.spec.ts
- Modify only for observed defects: focused frontend/src/ui/styles files
- Modify only for observed defects: frontend/src/ui/components/ConnectionIndicator.tsx
- Modify only for observed defects: frontend/src/hooks/useMatchState.ts

**Interfaces:**
- Produces automated viewport and connection acceptance checks.
- Consumes E2E stack and Task 2 helpers.

- [ ] **Step 1: Add theme persistence test**

At mobile viewport: open /, assert light, toggle dark, reload and assert dark persisted, then toggle back to light. Use html data-theme and accessible button names.

~~~ts
test("theme persists per device", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await page.getByRole("button", { name: "Включить тёмную тему" }).click();
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});
~~~

- [ ] **Step 2: Add page overflow checks**

For widths 360, 768 and 1440 navigate home, create, lobby and table. On every page:

~~~ts
const overflow = await page.evaluate(
  () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
);
expect(overflow).toBeLessThanOrEqual(1);
~~~

Horizontal scroll inside carousel is allowed; document overflow is not.

- [ ] **Step 3: Add reconnect test**

In a joined context:
1. wait until connection indicator absent;
2. set context offline;
3. expect «Переподключаемся…» or «Связь потеряна»;
4. restore online;
5. expect indicator to disappear;
6. assert current round and hand return without rejoin.

Use expect.poll with 20 seconds; no fixed sleep.

~~~ts
await context.setOffline(true);
await expect(page.getByRole("status")).toContainText(/Переподключаемся|Связь потеряна/);
await context.setOffline(false);
await expect(page.getByRole("status")).toBeHidden({ timeout: 20_000 });
await expect(page.getByText(/Раунд \d/)).toBeVisible();
~~~

- [ ] **Step 4: Run focused E2E**

~~~bash
cd frontend
npm run test:e2e -- --grep "theme|responsive|reconnect"
~~~

Expected: PASS. If browser offline events cannot make reconnect deterministic, retain backoff unit tests and move server restart check to Task 6; do not keep a flaky test.

- [ ] **Step 5: Commit**

~~~bash
git add frontend/tests/e2e/responsive-and-reconnect.spec.ts
git commit -m "test: verify responsive and reconnect behavior"
~~~

Add source/style files only when changed for an observed failure.

---

### Task 4: Документировать multi-device LAN запуск

**Files:**
- Modify: README.md
- Modify: .env.example
- Modify: backend/.env.example
- Modify: frontend/.env.example
- Modify: docker-compose.yml

**Interfaces:**
- Produces: one Compose-based LAN path.
- Preserves: production-safe loopback default.

- [ ] **Step 1: Add exact config examples**

Root example defaults:

~~~dotenv
FRONTEND_BIND=127.0.0.1
VITE_PUBLIC_ORIGIN=
TRUST_PROXY_HEADERS=true
ALLOWED_ORIGINS=
~~~

LAN example:

~~~dotenv
FRONTEND_BIND=0.0.0.0
VITE_PUBLIC_ORIGIN=http://192.168.1.42:8081
ALLOWED_ORIGINS=http://192.168.1.42:8081
~~~

The address is explicitly replaced with actual machine LAN IP. Backend remains loopback; frontend nginx proxies API.

- [ ] **Step 2: Rewrite stale walkthrough**

Document current behavior:
- table optional on any device;
- named memes appear immediately;
- submit auto-switches to table;
- own hand remains viewable read-only;
- decision starts after all eligible submissions;
- results include named history and new game.

Remove anonymous-submission statements.

- [ ] **Step 3: Verify LAN stack**

~~~bash
docker compose up -d --build --wait
docker compose ps
curl --fail http://127.0.0.1:8081/health
~~~

Open http://LAN-IP:8081 from a phone on the same Wi-Fi; verify host, player and table synchronize.

- [ ] **Step 4: Restore safe local binding**

After manual test set developer-specific FRONTEND_BIND back to 127.0.0.1 or stop stack. Do not commit real IP, credentials or .env.

~~~bash
FRONTEND_BIND=127.0.0.1 docker compose up -d frontend
docker compose ps frontend
~~~

- [ ] **Step 5: Commit**

~~~bash
git add README.md .env.example backend/.env.example frontend/.env.example docker-compose.yml
git commit -m "docs: add multi-device MVP1 test flow"
~~~

---

### Task 5: Harden Compose and nginx

**Files:**
- Modify: docker-compose.yml
- Modify: frontend/nginx.conf
- Modify: deploy/nginx.conf.example
- Modify: deploy/README.md
- Create: scripts/production-smoke.sh

**Interfaces:**
- Produces: production-smoke.sh requiring MEMES_BASE_URL.
- Produces: service healthchecks, HTTPS/WSS, private metrics and loopback ports.

- [ ] **Step 1: Add Compose health and proxy configuration**

Backend env includes TRUST_PROXY_HEADERS=true and ALLOWED_ORIGINS from root env. Add backend /health and frontend / healthchecks. Make frontend depend on healthy backend. Default FRONTEND_BIND becomes 127.0.0.1; LAN docs show explicit override.

~~~yaml
backend:
  environment:
    TRUST_PROXY_HEADERS: ${TRUST_PROXY_HEADERS:-true}
    ALLOWED_ORIGINS: ${ALLOWED_ORIGINS:-}
  healthcheck:
    test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/health"]
frontend:
  depends_on:
    backend:
      condition: service_healthy
  ports:
    - "${FRONTEND_BIND:-127.0.0.1}:${FRONTEND_PORT:-8081}:80"
  healthcheck:
    test: ["CMD", "wget", "-qO-", "http://127.0.0.1/"]
~~~

- [ ] **Step 2: Add security headers to both nginx layers**

~~~nginx
add_header X-Content-Type-Options "nosniff" always;
add_header Referrer-Policy "strict-origin-when-cross-origin" always;
add_header Permissions-Policy "camera=(), microphone=(), geolocation=()" always;
add_header X-Frame-Options "DENY" always;
add_header Content-Security-Policy "default-src 'self'; img-src 'self' data:; connect-src 'self' ws://$host wss://$host; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'" always;
~~~

unsafe-inline remains only for styles; scripts and arbitrary image hosts are disallowed.

- [ ] **Step 3: Correct client IP forwarding**

For /api/, /api/v1/ws/ and backend paths overwrite X-Real-IP with remote_addr. Production backend port is 127.0.0.1 only. ALLOWED_ORIGINS on server equals exact https public domain.

~~~nginx
location /api/v1/ws/ {
    proxy_pass http://memes_backend;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
}
~~~

Повторить overwrite headers in /api/ and /static/. Во внутреннем frontend nginx также не использовать incoming X-Real-IP/X-Forwarded-For: выставлять оба из `$remote_addr`, а Host передавать как `$http_host`, чтобы same-origin policy сохраняла LAN port `:8081`. Во внешнем TLS nginx Host остаётся `$host`, а scheme приходит только из перезаписанного `$scheme`.

- [ ] **Step 4: Make metrics private**

Host nginx exact /metrics permits localhost or the explicitly selected monitoring subnet and denies all other clients. /health remains public.

~~~nginx
# frontend/nginx.conf: browser-facing Compose endpoint never exposes metrics.
location = /metrics { return 404; }

# deploy/nginx.conf.example: host monitoring bypasses frontend and stays restricted.
location = /metrics {
    allow 127.0.0.1;
    allow ::1;
    deny all;
    proxy_pass http://memes_backend;
}
~~~

- [ ] **Step 5: Write read-only smoke script**

~~~bash
#!/usr/bin/env bash
set -euo pipefail

if [ -z "$MEMES_BASE_URL" ]; then
  echo "set MEMES_BASE_URL" >&2
  exit 2
fi
base="$(printf '%s' "$MEMES_BASE_URL" | sed 's:/*$::')"

curl --fail --silent --show-error "$base/health" | grep -q '"status":"ok"'
curl --fail --silent --show-error "$base/" | grep -qi '<div id="root"'
curl --fail --silent --show-error -I "$base/" | grep -qi 'content-security-policy:'
if curl --fail --silent "$base/metrics" >/dev/null; then
  echo "metrics unexpectedly public" >&2
  exit 1
fi
~~~

It does not mutate games.

- [ ] **Step 6: Validate configs and images**

~~~bash
docker compose config -q
docker compose build --no-cache backend frontend
~~~

Run nginx -t on target with real certificate paths before reload. Do not weaken TLS merely to make local syntax check pass.

- [ ] **Step 7: Commit**

~~~bash
git add docker-compose.yml frontend/nginx.conf deploy/nginx.conf.example deploy/README.md scripts/production-smoke.sh
git commit -m "chore: harden production deployment"
~~~

---

### Task 6: Full local release candidate verification

**Files:**
- Verify: backend and frontend source
- Verify: Docker images/config/docs
- Modify only for observed defects: exact owning files
- Modify: progress.md for evidence only

**Interfaces:**
- Produces a concrete pass/fail report before external deployment.

- [ ] **Step 1: Run backend gates**

~~~bash
docker compose up -d db
cd backend
TEST_DATABASE_URL='postgres://memes-admin:memes-admin@127.0.0.1:6404/memes?sslmode=disable' go test ./... -count=1
go vet ./...
go test -race ./... -count=1
~~~

Expected: PASS.

- [ ] **Step 2: Run frontend gates**

~~~bash
cd frontend
npm test -- --run
npm run build
~~~

Expected: PASS.

- [ ] **Step 3: Run isolated E2E**

~~~bash
cd frontend
npm run test:e2e
~~~

Expected: leader, vote, theme, responsive and reconnect suites PASS; isolated volumes removed.

- [ ] **Step 4: Run dependency audits**

~~~bash
cd frontend
npm audit --omit=dev
cd ../backend
go list -m -json all >/dev/null
govulncheck ./...
~~~

Expected: no known high/critical production dependency vulnerability. Record govulncheck version.

- [ ] **Step 5: Build and smoke production Compose locally**

~~~bash
docker compose up -d --build --wait
MEMES_BASE_URL=http://127.0.0.1:8081 ./scripts/production-smoke.sh
docker compose logs --no-color --tail=200 backend frontend
~~~

Expected: health, SPA and headers pass; metrics denied; no tokens, secrets, panic or unexpected 5xx in logs.

- [ ] **Step 6: Perform manual device matrix**

Phone, tablet, desktop and wide table:
- both themes;
- lobby QR/link;
- hand/table switching;
- immediate named submissions;
- skipped round;
- both winner modes;
- final history and new game;
- reload mid-game;
- backend restart and WebSocket recovery.

Record actual devices/browsers/result in progress.md without credentials.

- [ ] **Step 7: Commit verification evidence**

~~~bash
git add progress.md
git commit -m "docs: record MVP1 release verification"
~~~

Add source/config files only when changed for an observed failure and list exact paths.

---

### Task 7: Deploy to the user server with backup and rollback

**Files:**
- Verify: deploy/README.md
- Never commit: .env, private keys, tokens or dumps

**Interfaces:**
- Requires: MEMES_SSH_HOST, MEMES_DOMAIN, MEMES_DEPLOY_DIR, MEMES_RELEASE_COMMIT, MEMES_RELEASE_TAG, TLS method/path and an approved production content source/import path.
- Produces: deployed release and post-deploy evidence.

- [ ] **Step 1: Stop at the external-input gate**

Before SSH or DNS mutation, request exact SSH destination, public domain, deploy directory, DNS status, TLS certificate setup, approved release tag and which memes/situations/tags may be imported. The baseline contains structure only, so deployment is not playable without this content decision. Do not infer values or restore an old dump without approval.

- [ ] **Step 2: Record rollback point and inspect server read-only**

~~~bash
ssh "$MEMES_SSH_HOST" "uname -a; docker --version; docker compose version; nginx -v"
ssh "$MEMES_SSH_HOST" "test -d '$MEMES_DEPLOY_DIR' && cd '$MEMES_DEPLOY_DIR' && git rev-parse HEAD || true"
~~~

Check disk, ports, nginx sites and Docker project names. Save current commit as rollback commit.

- [ ] **Step 3: Create recoverable backup**

For an existing stack:

~~~bash
ssh "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && docker compose run --rm backup"
~~~

Verify SQL and uploads archives are non-empty. For first deployment record that prior data did not exist.

- [ ] **Step 4: Prepare secrets without printing them**

Server .env contains unique DB password, admin username/password/session secret, exact ALLOWED_ORIGINS=https public domain, TRUST_PROXY_HEADERS=true, FRONTEND_BIND=127.0.0.1 and empty VITE_API_BASE. Permissions 600. ADMIN_TOKEN omitted unless a trusted script needs it.

~~~bash
ssh -t "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && umask 077 && touch .env && chmod 600 .env && \${EDITOR:-vi} .env"
ssh "$MEMES_SSH_HOST" "test \"\$(stat -c %a '$MEMES_DEPLOY_DIR/.env')\" = 600"
~~~

Не передавать значения secrets в command arguments, shell history or progress.md.

- [ ] **Step 5: Deploy exact reviewed commit**

On server checkout MEMES_RELEASE_COMMIT, verify tracked tree clean, then:

~~~bash
docker compose config -q
docker compose up -d --build --wait
curl --fail http://127.0.0.1:8080/health
curl --fail http://127.0.0.1:8081/
~~~

Do not run ad-hoc SQL. Backend applies embedded 001_init.sql to fresh DB.

Import only the approved content through the reviewed admin API/import script, then verify counts without printing content or secrets:

~~~bash
ssh "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && docker compose exec -T db sh -c 'psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -Atc \"SELECT (SELECT count(*) FROM memes WHERE is_active), (SELECT count(*) FROM situations WHERE is_active)\"'"
~~~

For a situation-limited match, acceptance requires at least `card_hand_size × max_players + (max_players - 1) × (situation_limit - 1)` playable memes for the selected tag set and at least `situation_limit` matching situations. Add buffer above that exact minimum for randomized pools and future settings.

- [ ] **Step 6: Validate nginx before reload**

Install reviewed server block with exact domain/cert paths:

~~~bash
sudo nginx -t
sudo systemctl reload nginx
~~~

If nginx -t fails, do not reload.

- [ ] **Step 7: Run public smoke and real game**

~~~bash
MEMES_BASE_URL="https://$MEMES_DOMAIN" ./scripts/production-smoke.sh
~~~

Then explicitly run one four-player game from at least two physical devices plus table. Verify HTTPS, WSS, images, both themes, history and new game.

- [ ] **Step 8: Verify logs, metrics and backup**

Inspect last 200 backend/frontend/nginx lines for panic, 5xx, secrets and WS churn. Confirm public metrics denied and local monitoring works. Run post-deploy backup and check artifact sizes.

~~~bash
ssh "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && docker compose logs --no-color --tail=200 backend frontend | grep -Eci 'panic|status=5[0-9]{2}|websocket.*(error|closed)'"
metrics_status="$(curl --silent --output /dev/null --write-out '%{http_code}' "https://$MEMES_DOMAIN/metrics")"
case "$metrics_status" in 403|404) ;; *) exit 1 ;; esac
ssh "$MEMES_SSH_HOST" "curl --fail --silent http://127.0.0.1:8080/metrics >/dev/null"
ssh "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && docker compose run --rm backup"
~~~

Known secret values проверять через exact-match scan с выводом только pass/fail, а не совпавших строк.

- [ ] **Step 9: Roll back failed acceptance**

Checkout recorded rollback commit and rebuild previous stack. Restore data only if failure changed/corrupted it; do not overwrite healthy data reflexively. Re-run health and public smoke.

~~~bash
ssh "$MEMES_SSH_HOST" "cd '$MEMES_DEPLOY_DIR' && git switch --detach '$MEMES_ROLLBACK_COMMIT' && docker compose up -d --build --wait"
MEMES_BASE_URL="https://$MEMES_DOMAIN" ./scripts/production-smoke.sh
~~~

Если acceptance указывает на повреждение данных, остановиться перед restore и отдельно согласовать exact backup artifact.

- [ ] **Step 10: Mark release complete**

After all checks:
- create/push user-approved release tag;
- record deployed commit, domain, UTC time, backup location and evidence in progress.md;
- never record secrets or full tokens.

~~~bash
git tag -a "$MEMES_RELEASE_TAG" "$MEMES_RELEASE_COMMIT" -m "Meme Party MVP1"
git push origin "$MEMES_RELEASE_TAG"
~~~
