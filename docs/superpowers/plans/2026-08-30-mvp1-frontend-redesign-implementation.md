# MVP1 Frontend Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

**Goal:** Перестроить пользовательский интерфейс Meme Party в утверждённую редакционную двухтемную систему и реализовать единый общий стол для телефона, компьютера и TV.

**Architecture:** Маршруты /play и /table сохраняются раздельными по правам, но используют одни presentational components для ситуации, заявок, счёта и результатов. PlayPage остаётся оркестратором персональной сессии и действий, TableViewPage — публичным read-only контейнером, а ThemeProvider управляет только light/dark. Состояние приходит из существующего REST + WebSocket hook и всегда перепроверяется после неопределённого результата мутации.

**Tech Stack:** React 18, TypeScript 5.5, React Router, Vite, Vitest, Testing Library, plain CSS, qrcode.react.

**Spec:** docs/superpowers/specs/2026-08-30-mvp1-product-and-ui-design.md

## Global Constraints

- Русский интерфейс; название «Мемы». Инертный RU control удаляется.
- Светлая тема по умолчанию и одна кнопка light/dark; system mode отсутствует.
- Токены: light bg #f3efe5, fg #181812, muted #746f63, surface #fffdf7, line #c9c2b4; dark bg #12130f, fg #f2eee2, muted #aaa597, surface #1b1d17, line #494a42; accent #d9ff43.
- Главная показывает только два основных действия; правила, предложение мема и контакт находятся в quiet footer.
- /profile и ссылки на него удаляются, но backend data model не меняется.
- Создатель сразу попадает в lobby; промежуточного «Игра создана» нет.
- Ситуация и номер раунда видимы во время игры.
- После submit автоматически открывается «Общий стол»; «Моя рука» остаётся доступной read-only.
- Отправленный мем нельзя заменить.
- Общий стол показывает мем и имя автора сразу.
- Decision controls появляются только после всех заявок.
- «Новая игра» видна всем и ведёт на /create без переноса комнаты.
- Минимальная зона нажатия 44 px, видимый keyboard focus, корректный 200% zoom.
- Admin получает те же tokens и typography, но не меняет workflow.
- Не добавлять state library или CSS framework.

---

### Task 1: Зафиксировать API types и двухтемную основу

**Files:**
- Modify: frontend/src/api/types.ts
- Modify: frontend/src/ui/theme/ThemeProvider.tsx
- Create: frontend/src/ui/theme/ThemeProvider.test.tsx
- Modify: frontend/src/ui/components/UtilityButtons.tsx
- Create: frontend/src/ui/styles/tokens.css
- Create: frontend/src/ui/styles/base.css
- Create: frontend/src/ui/styles/public.css
- Create: frontend/src/ui/styles/game.css
- Create: frontend/src/ui/styles/admin.css
- Create: frontend/src/ui/styles/index.css
- Modify: frontend/src/main.tsx
- Delete after migration: frontend/src/ui/global.css

**Interfaces:**
- Produces: Theme = light | dark.
- Produces: ThemeToggleButton toggling exactly light to dark and dark to light.
- Produces: RoundHistoryItem.isSkipped and MatchStateLastRound.isSkipped.
- Produces CSS layers: tokens, base, public, game, admin.

- [ ] **Step 1: Написать падающие ThemeProvider tests**

~~~tsx
it("uses light by default and persists one-click dark mode", () => {
  render(
    <ThemeProvider>
      <ThemeToggleButton />
    </ThemeProvider>,
  );

  expect(document.documentElement.dataset.theme).toBe("light");
  fireEvent.click(screen.getByRole("button", { name: "Включить тёмную тему" }));
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(localStorage.getItem("meme-game-theme")).toBe("dark");
});

it("ignores the removed system value", () => {
  localStorage.setItem("meme-game-theme", "system");
  render(<ThemeProvider><span>ready</span></ThemeProvider>);
  expect(document.documentElement.dataset.theme).toBe("light");
});
~~~

- [ ] **Step 2: Запустить test и увидеть старый system behavior**

~~~bash
cd frontend
npm test -- --run src/ui/theme/ThemeProvider.test.tsx
~~~

Expected: FAIL.

- [ ] **Step 3: Упростить theme API**

~~~ts
export type Theme = "light" | "dark";

const readInitialTheme = (): Theme =>
  window.localStorage.getItem(THEME_STORAGE_KEY) === "dark" ? "dark" : "light";
~~~

ThemeProvider инициализируется readInitialTheme, сразу выставляет data-theme, не подписывается на matchMedia. ThemeToggleButton имеет динамический aria-label и текстовый/графический символ без emoji, который меняет размер layout. Удалить LanguageButton export.

- [ ] **Step 4: Расширить API types**

~~~ts
export interface RoundHistoryItem {
  roundIndex: number;
  situationId: string;
  situationText: string;
  isSkipped: boolean;
  submissions: RoundHistorySubmission[];
}

export interface MatchStateLastRound {
  roundIndex: number;
  situationText: string;
  winnerNames: string[];
  isSkipped: boolean;
}
~~~

Удалить комментарии о скрытых авторах и decision-only submissions; playerId и playerName сделать обязательными в MatchStateSubmission.

- [ ] **Step 5: Разделить CSS по ответственности**

index.css импортирует в таком порядке:

~~~css
@import "./tokens.css";
@import "./base.css";
@import "./public.css";
@import "./game.css";
@import "./admin.css";
~~~

tokens.css содержит утверждённые значения:

~~~css
:root,
html[data-theme="light"] {
  color-scheme: light;
  --page-bg: #f3efe5;
  --ink: #181812;
  --muted: #746f63;
  --surface: #fffdf7;
  --line: #c9c2b4;
  --strong-line: #181812;
  --accent: #d9ff43;
  --accent-ink: #181812;
  --danger: #b42318;
  --control-size: 44px;
}

html[data-theme="dark"] {
  color-scheme: dark;
  --page-bg: #12130f;
  --ink: #f2eee2;
  --muted: #aaa597;
  --surface: #1b1d17;
  --line: #494a42;
  --strong-line: #f2eee2;
  --accent: #d9ff43;
  --accent-ink: #181812;
  --danger: #ff8a80;
}
~~~

Перенести существующие class rules механически в соответствующие файлы, затем удалить global.css. main.tsx импортирует styles/index.css. Не переименовывать admin classes в этой задаче.

- [ ] **Step 6: Добавить base accessibility rules**

~~~css
:focus-visible {
  outline: 3px solid var(--accent);
  outline-offset: 3px;
}

button,
a,
input,
select,
summary {
  min-height: var(--control-size);
}

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    scroll-behavior: auto !important;
    animation-duration: 0.01ms !important;
    transition-duration: 0.01ms !important;
  }
}
~~~

- [ ] **Step 7: Запустить theme tests and build**

~~~bash
cd frontend
npm test -- --run src/ui/theme/ThemeProvider.test.tsx
npm run build
~~~

Expected: PASS.

- [ ] **Step 8: Commit**

~~~bash
git add frontend/src/api/types.ts frontend/src/ui/theme/ThemeProvider.tsx frontend/src/ui/theme/ThemeProvider.test.tsx frontend/src/ui/components/UtilityButtons.tsx frontend/src/ui/styles frontend/src/main.tsx frontend/src/ui/global.css
git commit -m "refactor: establish MVP1 visual system"
~~~

---

### Task 2: Восстанавливать публичное состояние после потери player session

**Files:**
- Modify: frontend/src/hooks/useMatchState.ts
- Modify: frontend/src/hooks/useMatchState.test.ts
- Modify: frontend/src/api/client.ts
- Modify: frontend/src/api/client.test.ts
- Create: frontend/src/ui/components/SessionLostPanel.tsx
- Create: frontend/src/ui/components/SessionLostPanel.test.tsx
- Modify: frontend/src/ui/components/ConnectionIndicator.tsx

**Interfaces:**
- Produces: refresh(): Promise of MatchState or null.
- Produces hook fields unauthorized and state, where state falls back to public state after 401/403.
- Produces SessionLostPanel with matchStatus and code props.
- Preserves: tableView always ignores a stored player session.

- [ ] **Step 1: Написать падающий hook test public fallback**

~~~ts
it("clears an invalid token and reloads public in-progress state", async () => {
  setStoredPlayerSession("ABC", { playerId: "player-1", token: "expired" });
  vi.mocked(api.getMatchState)
    .mockRejectedValueOnce(new api.ApiError("invalid token", 401))
    .mockResolvedValueOnce({
      ...matchState,
      match: { ...matchState.match, status: "in_progress" },
    });

  const { result } = renderHook(() => useMatchState("ABC"));

  await waitFor(() => expect(result.current.unauthorized).toBe(true));
  expect(api.getMatchState).toHaveBeenLastCalledWith("ABC", undefined, expect.any(AbortSignal));
  expect(result.current.state?.match.status).toBe("in_progress");
  expect(result.current.session).toBeNull();
});
~~~

Добавить test, что refresh возвращает resolved state и abort старого request не очищает новое состояние.

- [ ] **Step 2: Запустить hook tests**

~~~bash
cd frontend
npm test -- --run src/hooks/useMatchState.test.ts
~~~

Expected: FAIL.

- [ ] **Step 3: Сделать refresh awaitable и добавить public fallback**

refresh создаёт AbortController, возвращает Promise. При 401/403 очищает только session текущего code, ставит unauthorized=true и выполняет второй getMatchState без token. Если публичный запрос успешен, сохраняет state; если нет — сохраняет русскую ошибку.

~~~ts
const refresh = useCallback(async (): Promise<MatchState | null> => {
  if (!normalizedCode) return null;
  requestController.current?.abort();
  const controller = new AbortController();
  requestController.current = controller;
  setLoading(true);
  try {
    const next = await api.getMatchState(normalizedCode, effectiveSession?.token, controller.signal);
    setState(next);
    return next;
  } catch (error) {
    if (!options?.tableView && effectiveSession && error instanceof api.ApiError &&
        (error.status === 401 || error.status === 403)) {
      clearStoredPlayerSession(normalizedCode);
      setInvalidatedCode(normalizedCode);
      setUnauthorized(true);
      try {
        const publicState = await api.getMatchState(normalizedCode, undefined, controller.signal);
        setState(publicState);
        return publicState;
      } catch (publicError) {
        if (!controller.signal.aborted) {
          setError(publicError instanceof Error ? publicError.message : "Не удалось открыть общий стол");
        }
        return null;
      }
    }
    if (!controller.signal.aborted) {
      setError(error instanceof Error ? error.message : "Не удалось загрузить игру");
    }
    return null;
  } finally {
    if (requestController.current === controller && !controller.signal.aborted) setLoading(false);
  }
}, [effectiveSession, normalizedCode, options?.tableView]);
~~~

После invalidation не выключать WebSocket: убрать `invalidatedCode === normalizedCode` from subscription early-return. `effectiveSession=null` переводит тот же `/play` container на public table subscription, поэтому объяснение потери сессии и общий стол продолжают получать live updates.

~~~ts
if (!normalizedCode || !options?.useWs) return;
const subscription: api.MatchSubscription = effectiveSession
  ? { mode: "player", token: effectiveSession.token }
  : { mode: "table" };
~~~

Не создавать offline mutation queue.

- [ ] **Step 4: Написать SessionLostPanel**

~~~tsx
type SessionLostPanelProps = {
  code: string;
  matchStatus: MatchStateMatch["status"];
};

export const SessionLostPanel = ({ code, matchStatus }: SessionLostPanelProps) => (
  <section className="notice-panel" role="alert">
    <h1>Игровая сессия потеряна</h1>
    <p>
      {matchStatus === "waiting_for_players"
        ? "Можно войти в комнату заново."
        : "После начала игры занять новое место нельзя, но общий стол доступен."}
    </p>
    <Link to={matchStatus === "waiting_for_players" ? "/match/" + code : "/match/" + code + "/table"}>
      {matchStatus === "waiting_for_players" ? "Войти заново" : "Открыть общий стол"}
    </Link>
  </section>
);
~~~

- [ ] **Step 5: Русифицировать ConnectionIndicator**

reconnecting показывает «Переподключаемся…», closed — «Связь потеряна». Оставить role=status и aria-live=polite; вынести inline colors в game.css.

~~~tsx
const connectionCopy: Record<Exclude<ConnectionStatus, "open">, string> = {
  connecting: "Подключаемся…",
  reconnecting: "Переподключаемся…",
  closed: "Связь потеряна",
};
~~~

- [ ] **Step 6: Проверить hook/components/client**

~~~bash
cd frontend
npm test -- --run src/hooks/useMatchState.test.ts src/api/client.test.ts src/ui/components/SessionLostPanel.test.tsx
~~~

Expected: PASS.

- [ ] **Step 7: Commit**

~~~bash
git add frontend/src/hooks/useMatchState.ts frontend/src/hooks/useMatchState.test.ts frontend/src/api/client.ts frontend/src/api/client.test.ts frontend/src/ui/components/SessionLostPanel.tsx frontend/src/ui/components/SessionLostPanel.test.tsx frontend/src/ui/components/ConnectionIndicator.tsx frontend/src/ui/styles/game.css
git commit -m "feat: recover public state after session loss"
~~~

---

### Task 3: Создать общие игровые visual components

**Files:**
- Create: frontend/src/api/media.ts
- Create: frontend/src/api/media.test.ts
- Create: frontend/src/ui/components/MemeImage.tsx
- Create: frontend/src/ui/components/MemeImage.test.tsx
- Create: frontend/src/ui/components/RoundHeader.tsx
- Create: frontend/src/ui/components/RoundHeader.test.tsx
- Create: frontend/src/ui/components/MemeCarousel.tsx
- Create: frontend/src/ui/components/MemeCarousel.test.tsx
- Create: frontend/src/ui/components/SharedTable.tsx
- Create: frontend/src/ui/components/SharedTable.test.tsx
- Create: frontend/src/ui/components/GameDrawer.tsx
- Modify: frontend/src/ui/styles/game.css

**Interfaces:**
- Produces: resolveMediaURL(url: string): string.
- Produces: MemeImage with src, alt and className props and local fallback.
- Produces: formatRoundLabel(roundIndex, situationLimit?) string.
- Produces: MemeCarousel props items, selectedId, readOnly, onSelect.
- Produces: SharedTable props round, players, selectedSubmissionId, onSelectSubmission, isSubmissionDisabled.
- Produces: GameDrawer props open, onClose, players, viewerPlayerId, host controls.

- [ ] **Step 1: Написать failing utility/component tests**

Проверить:
- relative /static URL резолвится от getApiBaseUrl;
- image error заменяет img на role=img с «Изображение не загрузилось»;
- formatRoundLabel(3, 10) возвращает «Раунд 3 из 10», без limit — «Раунд 3»;
- readOnly carousel не вызывает onSelect;
- SharedTable во время waiting_for_submissions сразу показывает Alice и её meme;
- disabled submission не выбирается.

~~~tsx
it("shows submitted memes with their authors before decision", () => {
  render(<SharedTable round={submissionRound} players={players} />);
  expect(screen.getByRole("img", { name: /мем alice/i })).toBeVisible();
  expect(screen.getByText("Alice")).toBeVisible();
});

it("does not select a card in read-only mode", async () => {
  const onSelect = vi.fn();
  render(<MemeCarousel items={hand} readOnly onSelect={onSelect} />);
  await userEvent.click(screen.getByRole("button", { name: /мем 1/i }));
  expect(onSelect).not.toHaveBeenCalled();
});
~~~

- [ ] **Step 2: Запустить tests**

~~~bash
cd frontend
npm test -- --run src/api/media.test.ts src/ui/components/MemeImage.test.tsx src/ui/components/RoundHeader.test.tsx src/ui/components/MemeCarousel.test.tsx src/ui/components/SharedTable.test.tsx
~~~

Expected: FAIL because modules are absent.

- [ ] **Step 3: Реализовать media resolver and fallback**

~~~ts
export function resolveMediaURL(url: string): string {
  if (!url) return "";
  if (/^(https?:|data:)/.test(url)) return url;
  if (url.startsWith("/")) return new URL(url, getApiBaseUrl()).toString();
  return url;
}
~~~

MemeImage держит failed state, сбрасывает его при смене src и не пытается бесконечно перезагрузить broken image.

- [ ] **Step 4: Реализовать RoundHeader and carousel**

RoundHeader всегда рендерит label и situation. MemeCarousel использует horizontal scroll-snap, одну полноразмерную карточку и peeks соседних; keyboard arrows меняют focused card. В readOnly все cards имеют aria-disabled и не меняют selectedId.

~~~tsx
export const RoundHeader = ({ roundIndex, situationLimit, situation }: RoundHeaderProps) => (
  <header className="round-header">
    <p>{formatRoundLabel(roundIndex, situationLimit)}</p>
    <h1>{situation}</h1>
  </header>
);

const choose = (id: string) => {
  if (!readOnly) onSelect?.(id);
};
~~~

- [ ] **Step 5: Реализовать SharedTable**

~~~ts
type SharedTableProps = {
  round: MatchStateRound;
  players: MatchStatePlayer[];
  selectedSubmissionId?: string | null;
  onSelectSubmission?: (id: string) => void;
  isSubmissionDisabled?: (submission: MatchStateSubmission) => boolean;
};
~~~

Показывать submissions независимо от round.status, подпись автора обязательна. В waiting_for_submissions выводить progress submittedCount/playerCount. В decision mode выбор разрешает только container через callbacks.

- [ ] **Step 6: Реализовать GameDrawer**

Drawer содержит score, host marker, leader marker, leave/kick/skip actions. Skip требует confirm: «Пропустить раунд? Победителя и очков в этом раунде не будет». Закрытие работает кнопкой, Escape и overlay; focus не теряется.

~~~tsx
<dialog ref={dialogRef} className="game-drawer" aria-labelledby="game-menu-title">
  <h2 id="game-menu-title">Игра</h2>
  <ScoreList players={players} viewerPlayerId={viewerPlayerId} />
  {canSkip && (
    <button type="button" onClick={onSkip}>Пропустить раунд</button>
  )}
  <button type="button" onClick={onClose}>Закрыть</button>
</dialog>
~~~

- [ ] **Step 7: Запустить component tests**

~~~bash
cd frontend
npm test -- --run src/api/media.test.ts src/ui/components/MemeImage.test.tsx src/ui/components/RoundHeader.test.tsx src/ui/components/MemeCarousel.test.tsx src/ui/components/SharedTable.test.tsx
~~~

Expected: PASS.

- [ ] **Step 8: Commit**

~~~bash
git add frontend/src/api/media.ts frontend/src/api/media.test.ts frontend/src/ui/components/MemeImage.tsx frontend/src/ui/components/MemeImage.test.tsx frontend/src/ui/components/RoundHeader.tsx frontend/src/ui/components/RoundHeader.test.tsx frontend/src/ui/components/MemeCarousel.tsx frontend/src/ui/components/MemeCarousel.test.tsx frontend/src/ui/components/SharedTable.tsx frontend/src/ui/components/SharedTable.test.tsx frontend/src/ui/components/GameDrawer.tsx frontend/src/ui/styles/game.css
git commit -m "feat: add shared game presentation components"
~~~

---

### Task 4: Упростить home, navigation и create flow

**Files:**
- Create: frontend/src/auth/guestName.ts
- Create: frontend/src/auth/guestName.test.ts
- Modify: frontend/src/ui/App.tsx
- Modify: frontend/src/ui/pages/HomePage.tsx
- Create: frontend/src/ui/pages/HomePage.test.tsx
- Modify: frontend/src/ui/pages/CreateMatchPage.tsx
- Modify: frontend/src/ui/pages/CreateMatchPage.test.tsx
- Delete: frontend/src/ui/pages/ProfilePage.tsx
- Modify: frontend/src/ui/styles/public.css

**Interfaces:**
- Produces: getGuestDisplayName(): string and setGuestDisplayName(name: string): void using localStorage key meme-game-display-name.
- Preserves: createMatch request fields and direct navigation to lobby.

- [ ] **Step 1: Написать guest name and route tests**

~~~ts
it("normalizes and persists a guest display name", () => {
  setGuestDisplayName("  Alice  ");
  expect(getGuestDisplayName()).toBe("Alice");
});

it("does not expose profile or an inert language control", () => {
  render(<App />, { wrapper: MemoryRouter });
  expect(screen.queryByRole("link", { name: /профиль/i })).toBeNull();
  expect(screen.queryByRole("button", { name: /язык/i })).toBeNull();
});
~~~

В CreateMatchPage test проверить prefill из localStorage, обязательность имени, сохранение имени после успешного create и прямой lobby URL.

- [ ] **Step 2: Запустить tests**

~~~bash
cd frontend
npm test -- --run src/auth/guestName.test.ts src/ui/pages/HomePage.test.tsx src/ui/pages/CreateMatchPage.test.tsx
~~~

Expected: FAIL.

- [ ] **Step 3: Реализовать guestName storage**

Безопасно ловить SecurityError localStorage. Пустое/whitespace имя не сохранять. Не смешивать guest name с player token map.

~~~ts
const GUEST_NAME_KEY = "meme-game-display-name";

export function setGuestDisplayName(value: string): void {
  const normalized = value.trim();
  try {
    if (normalized) localStorage.setItem(GUEST_NAME_KEY, normalized);
    else localStorage.removeItem(GUEST_NAME_KEY);
  } catch {
    // Storage can be unavailable in private/restricted browser contexts.
  }
}
~~~

- [ ] **Step 4: Упростить routes and home**

Удалить ProfilePage import и /profile route. HomePage: brand «Мемы», primary «Создать игру», secondary «Войти по коду», один ThemeToggleButton. В footer — links «Правила», «Предложить мем», «Связаться с автором».

Не помещать footer links в полноразмерные buttons.

~~~tsx
<Routes>
  <Route path="/" element={<HomePage />} />
  <Route path="/create" element={<CreateMatchPage />} />
  <Route path="/join" element={<JoinByCodePage />} />
  <Route path="/match/:code" element={<JoinMatchPage />} />
  <Route path="/match/:code/lobby" element={<LobbyPage />} />
  <Route path="/match/:code/play" element={<PlayPage />} />
  <Route path="/match/:code/table" element={<TableViewPage />} />
  <Route path="/match/:code/results" element={<ResultsPage />} />
  <Route path="/rules" element={<RulesPage />} />
  <Route path="/suggest" element={<SuggestMemePage />} />
  <Route path="/admin" element={<AdminPage />} />
  <Route path="*" element={<Navigate to="/" replace />} />
</Routes>
~~~

- [ ] **Step 5: Удалить мёртвый created screen из CreateMatchPage**

Удалить QRCodeSVG, inviteCode, createdSettings, copyInviteUrl и весь branch «Игра создана». Видимая часть form: organizer name, max players, submit. Остальные текущие настройки перенести в details/summary «Настройки игры».

После успешного response:

~~~ts
setGuestDisplayName(organizerName);
setStoredPlayerSession(data.match.code, {
  playerId: data.player.id,
  token: data.playerToken,
});
navigate("/match/" + data.match.code + "/lobby", { replace: true });
~~~

- [ ] **Step 6: Проверить public pages**

~~~bash
cd frontend
npm test -- --run src/auth/guestName.test.ts src/ui/pages/HomePage.test.tsx src/ui/pages/CreateMatchPage.test.tsx
npm run build
~~~

Expected: PASS.

- [ ] **Step 7: Commit**

~~~bash
git add frontend/src/auth/guestName.ts frontend/src/auth/guestName.test.ts frontend/src/ui/App.tsx frontend/src/ui/pages/HomePage.tsx frontend/src/ui/pages/HomePage.test.tsx frontend/src/ui/pages/CreateMatchPage.tsx frontend/src/ui/pages/CreateMatchPage.test.tsx frontend/src/ui/pages/ProfilePage.tsx frontend/src/ui/styles/public.css
git commit -m "feat: simplify public game entry flow"
~~~

---

### Task 5: Переработать lobby

**Files:**
- Modify: frontend/src/ui/components/InviteLink.tsx
- Create: frontend/src/ui/components/InviteLink.test.tsx
- Modify: frontend/src/ui/pages/LobbyPage.tsx
- Modify: frontend/src/ui/pages/LobbyPage.test.tsx
- Modify: frontend/src/ui/styles/public.css

**Interfaces:**
- Produces: InviteLink with visible room code, copy link and toggleable 200 px QR.
- Preserves: start, leave and kick APIs with player token.

- [ ] **Step 1: Написать failing lobby tests**

Проверить:
- room code видим как отдельное значение;
- copy writes full public URL;
- QR появляется по button;
- host sees sticky start and missing count;
- non-host does not see start/kick;
- table link is secondary;
- lost session in waiting room sends user to join page only after public state loaded.

~~~tsx
it("shows the room code and gates start until the roster is ready", () => {
  mockMatchState({ players: [host], match: { maxPlayers: 4 } });
  renderLobbyAs(host);
  expect(screen.getByText("ABCD")).toBeVisible();
  expect(screen.getByRole("button", { name: "Ждём ещё 3 игроков" })).toBeDisabled();
  expect(screen.getByRole("link", { name: "Открыть общий стол" })).toHaveAttribute(
    "href",
    "/match/ABCD/table",
  );
});
~~~

- [ ] **Step 2: Запустить tests**

~~~bash
cd frontend
npm test -- --run src/ui/components/InviteLink.test.tsx src/ui/pages/LobbyPage.test.tsx
~~~

Expected: FAIL against old layout/props.

- [ ] **Step 3: Расширить InviteLink API**

~~~ts
type InviteLinkProps = {
  code: string;
  url: string;
};
~~~

Код показывать крупно, URL доступен для copy, QR toggle label меняется «Показать QR» / «Скрыть QR». При Clipboard failure оставить selectable URL и показать «Скопируйте ссылку вручную».

- [ ] **Step 4: Собрать editorial lobby**

Структура: compact game bar, invite block, players list, secondary link «Открыть общий стол», sticky host action. Primary label:
- missing > 0: «Ждём ещё N игроков» disabled;
- ready: «Начать игру»;
- starting: «Запускаем…».

Player rows отмечают host и current player текстом, не только цветом.

~~~tsx
const missing = Math.max(0, state.match.maxPlayers - state.players.length);
<button className="sticky-primary" disabled={missing > 0 || starting} onClick={start}>
  {starting ? "Запускаем…" : missing > 0 ? `Ждём ещё ${missing} игроков` : "Начать игру"}
</button>
~~~

- [ ] **Step 5: Сохранить authorization behavior**

Host kick остаётся доступен для любого другого active player. После kick/leave/start uncertain error выполнять await refresh перед показом retry. Invalid token: waiting lobby routes to /match/:code; in-progress uses SessionLostPanel/table link.

~~~ts
async function reconcileAfterMutationError(error: unknown): Promise<void> {
  const actual = await refresh();
  if (actual?.match.status === "in_progress") navigate("/match/" + code + "/play");
  else setError(toRussianMutationError(error));
}
~~~

- [ ] **Step 6: Запустить lobby tests and build**

~~~bash
cd frontend
npm test -- --run src/ui/components/InviteLink.test.tsx src/ui/pages/LobbyPage.test.tsx
npm run build
~~~

Expected: PASS.

- [ ] **Step 7: Commit**

~~~bash
git add frontend/src/ui/components/InviteLink.tsx frontend/src/ui/components/InviteLink.test.tsx frontend/src/ui/pages/LobbyPage.tsx frontend/src/ui/pages/LobbyPage.test.tsx frontend/src/ui/styles/public.css
git commit -m "feat: redesign game lobby"
~~~

---

### Task 6: Реализовать private hand ↔ shared table flow

**Files:**
- Modify: frontend/src/ui/pages/PlayPage.tsx
- Create: frontend/src/ui/pages/PlayPage.test.tsx
- Modify: frontend/src/ui/styles/game.css
- Consume: frontend/src/ui/components/RoundHeader.tsx
- Consume: frontend/src/ui/components/MemeCarousel.tsx
- Consume: frontend/src/ui/components/SharedTable.tsx
- Consume: frontend/src/ui/components/GameDrawer.tsx
- Consume: frontend/src/ui/components/SessionLostPanel.tsx

**Interfaces:**
- Produces local view mode: hand | table.
- Consumes backend fields hasSubmitted, canVote, canLeaderPick and named submissions.
- Preserves API functions submitMeme, vote, leaderPick, skipRoundWait, kickPlayer, leaveMatch.

- [ ] **Step 1: Написать failing interaction tests**

Mock useMatchState and verify:
- eligible nonleader starts on «Моя рука»;
- leader starts on «Общий стол»;
- submit success switches to table;
- submitted player can reopen hand, sees remaining cards, carousel readOnly and no submit button;
- waiting_for_submissions shows named cards already submitted;
- decision controls absent before full count;
- vote disables own submission;
- round label includes total only for situationLimit;
- new round resets eligible nonleader to hand;
- 401 in progress renders SessionLostPanel, not join redirect;
- failed/ambiguous mutation calls refresh before enabling action again.

~~~tsx
it("switches to the table after submit and lets the player reopen a read-only hand", async () => {
  const refresh = vi.fn().mockResolvedValue(submittedState);
  mockUseMatchState({ state: submissionState, refresh });
  renderPlayPage();
  await userEvent.click(screen.getByRole("button", { name: /мем 1/i }));
  await userEvent.click(screen.getByRole("button", { name: "Отправить мем" }));
  expect(await screen.findByRole("heading", { name: "Общий стол" })).toBeVisible();
  await userEvent.click(screen.getByRole("button", { name: "Моя рука" }));
  expect(screen.queryByRole("button", { name: "Отправить мем" })).toBeNull();
});
~~~

- [ ] **Step 2: Запустить PlayPage tests**

~~~bash
cd frontend
npm test -- --run src/ui/pages/PlayPage.test.tsx
~~~

Expected: FAIL.

- [ ] **Step 3: Сократить PlayPage до orchestration**

Удалить локальные копии MemeGallery, resolveUrl, SubmissionProgress. Добавить:

~~~ts
type PlayView = "hand" | "table";

const defaultView = (
  round: MatchStateRound,
  playerId: string | null,
): PlayView =>
  round.leaderPlayerId === playerId || round.hasSubmitted ||
  round.status === "waiting_for_decision"
    ? "table"
    : "hand";
~~~

При смене round.id применять defaultView. После successful submit применять setView("table") до/вместе с state refresh.

- [ ] **Step 4: Сделать hand read-only after submission**

MemeCarousel получает readOnly=round.hasSubmitted. Sticky submit рендерится только когда player eligible, round waiting_for_submissions и !hasSubmitted. Selected meme сбрасывается после success или смены round.

~~~tsx
<MemeCarousel
  items={state.myHand ?? []}
  selectedId={selectedMemeId}
  readOnly={round.hasSubmitted}
  onSelect={setSelectedMemeId}
/>
{canSubmit && !round.hasSubmitted && (
  <button className="sticky-primary" disabled={!selectedMemeId || submitting} onClick={submit}>
    Отправить мем
  </button>
)}
~~~

- [ ] **Step 5: Подключить one shared table**

SharedTable всегда получает round.submissions. Selection mode:
- leader pick only when canLeaderPick;
- vote only when canVote;
- otherwise read-only.
Для vote isSubmissionDisabled возвращает true для submission.playerId === playerId. Primary button label «Выбрать победителя» или «Проголосовать».

~~~tsx
<SharedTable
  round={round}
  players={state.players}
  selectedSubmissionId={selectedSubmissionId}
  onSelectSubmission={canChoose ? setSelectedSubmissionId : undefined}
  isSubmissionDisabled={submission => canVote && submission.playerId === playerId}
/>
~~~

- [ ] **Step 6: Обрабатывать uncertain actions через reconciliation**

В каждом catch:

~~~ts
catch (error) {
  await refresh();
  setErr(error instanceof Error ? error.message : "Не удалось выполнить действие");
} finally {
  setSubmitting(false);
}
~~~

Кнопка остаётся disabled до завершения refresh. Автоповтор mutation отсутствует.

- [ ] **Step 7: Подключить drawer and skip copy**

Host skip вызывает confirm с явной потерей winner/points. Drawer показывает score, progress and organizer actions. Situation and RoundHeader остаются вне drawer и видимы всегда.

~~~ts
const requestSkip = async () => {
  if (!window.confirm("Пропустить раунд? Победителя и очков в этом раунде не будет")) return;
  await runAndReconcile(() => api.skipRound(code, session.token));
};
~~~

- [ ] **Step 8: Запустить PlayPage and related tests**

~~~bash
cd frontend
npm test -- --run src/ui/pages/PlayPage.test.tsx src/ui/components/MemeCarousel.test.tsx src/ui/components/SharedTable.test.tsx
npm run build
~~~

Expected: PASS.

- [ ] **Step 9: Commit**

~~~bash
git add frontend/src/ui/pages/PlayPage.tsx frontend/src/ui/pages/PlayPage.test.tsx frontend/src/ui/styles/game.css
git commit -m "feat: add player hand and shared table navigation"
~~~

---

### Task 7: Собрать public table and shared results

**Files:**
- Create: frontend/src/ui/components/TableLobby.tsx
- Create: frontend/src/ui/components/TableLobby.test.tsx
- Create: frontend/src/ui/components/GameResults.tsx
- Create: frontend/src/ui/components/GameResults.test.tsx
- Modify: frontend/src/ui/components/ResultsPodium.tsx
- Modify: frontend/src/ui/pages/TableViewPage.tsx
- Create: frontend/src/ui/pages/TableViewPage.test.tsx
- Modify: frontend/src/ui/pages/ResultsPage.tsx
- Create: frontend/src/ui/pages/ResultsPage.test.tsx
- Modify: frontend/src/ui/styles/game.css

**Interfaces:**
- Produces: TableLobby props code, players, maxPlayers, inviteURL.
- Produces: GameResults props players, rounds, historyError.
- TableViewPage consumes public useMatchState with tableView=true.
- ResultsPage uses player session when valid and public fallback when absent.

- [ ] **Step 1: Написать failing table/results tests**

Проверить:
- table lobby показывает code, QR and players, не показывает actions;
- active table показывает RoundHeader, live named submissions, progress and score;
- completed table and ResultsPage reuse GameResults;
- GameResults identifies overall winner, places, each round situation/all memes/authors/winner;
- skipped round labelled «Раунд пропущен» and has no winner badge;
- «Новая игра» ведёт на /create and видна без session;
- situation rating controls видны только при valid player session.

~~~tsx
it("renders skipped history without a winner and keeps the submitted memes", () => {
  render(<GameResults players={players} rounds={[skippedRound]} historyError={null} />);
  expect(screen.getByRole("heading", { name: "Раунд 2 — пропущен" })).toBeVisible();
  expect(screen.getByRole("img", { name: /мем alice/i })).toBeVisible();
  expect(screen.queryByText(/победитель/i)).toBeNull();
  expect(screen.getByRole("link", { name: "Новая игра" })).toHaveAttribute("href", "/create");
});
~~~

- [ ] **Step 2: Запустить tests**

~~~bash
cd frontend
npm test -- --run src/ui/components/TableLobby.test.tsx src/ui/components/GameResults.test.tsx src/ui/pages/TableViewPage.test.tsx src/ui/pages/ResultsPage.test.tsx
~~~

Expected: FAIL because shared components do not exist.

- [ ] **Step 3: Реализовать TableLobby**

Широкий layout: join copy слева, 200 px QR справа, players chips ниже. На узком экране одна колонка. Никаких player controls или session access.

~~~tsx
export const TableLobby = ({ code, players, maxPlayers, inviteURL }: TableLobbyProps) => (
  <main className="table-lobby">
    <InviteLink code={code} url={inviteURL} />
    <p>{players.length} из {maxPlayers} игроков</p>
    <ul>{players.map(player => <li key={player.id}>{player.displayName}</li>)}</ul>
  </main>
);
~~~

- [ ] **Step 4: Реализовать GameResults**

Сортировать score descending и joinOrder для стабильного tie order. Overall winner section допускает несколько победителей при равном максимальном score. История не дублирует state logic; получает RoundHistoryItem[].

Для skipped item:
- heading «Раунд N — пропущен»;
- situation and submitted memes remain visible;
- winner marker отсутствует.

~~~ts
const standings = [...players].sort(
  (left, right) => right.score - left.score || left.joinOrder - right.joinOrder,
);
const winningScore = standings[0]?.score;
const overallWinners = standings.filter(player => player.score === winningScore);
~~~

- [ ] **Step 5: Упростить TableViewPage**

Удалить локальные resolveUrl, duplicated result history and submission markup. Branches:
- waiting_for_players → TableLobby;
- in_progress → RoundHeader + SharedTable + score aside;
- completed → GameResults + new game link.
ConnectionIndicator stays.

~~~tsx
if (state.match.status === "waiting_for_players") return <TableLobby {...lobbyProps} />;
if (state.match.status === "completed") return <GameResults {...resultsProps} />;
return <><RoundHeader {...roundHeaderProps} /><SharedTable {...sharedTableProps} /></>;
~~~

- [ ] **Step 6: Сделать ResultsPage publicly readable**

Не redirect при отсутствии session. Hook получает public fallback. Ratings panel and API call доступны только valid session; final score/history/new game доступны всем. Reuse GameResults.

~~~tsx
<GameResults players={state.players} rounds={history} historyError={historyError} />
{session && <SituationRating matchCode={code} playerToken={session.token} />}
~~~

- [ ] **Step 7: Запустить tests and build**

~~~bash
cd frontend
npm test -- --run src/ui/components/TableLobby.test.tsx src/ui/components/GameResults.test.tsx src/ui/pages/TableViewPage.test.tsx src/ui/pages/ResultsPage.test.tsx
npm run build
~~~

Expected: PASS.

- [ ] **Step 8: Commit**

~~~bash
git add frontend/src/ui/components/TableLobby.tsx frontend/src/ui/components/TableLobby.test.tsx frontend/src/ui/components/GameResults.tsx frontend/src/ui/components/GameResults.test.tsx frontend/src/ui/components/ResultsPodium.tsx frontend/src/ui/pages/TableViewPage.tsx frontend/src/ui/pages/TableViewPage.test.tsx frontend/src/ui/pages/ResultsPage.tsx frontend/src/ui/pages/ResultsPage.test.tsx frontend/src/ui/styles/game.css
git commit -m "feat: unify shared table and game results"
~~~

---

### Task 8: Выровнять admin и провести frontend regression

**Files:**
- Modify: frontend/src/ui/pages/AdminPage.tsx only where inline colors conflict with tokens
- Modify: frontend/src/ui/styles/admin.css
- Verify and correct token usage: frontend/src/ui/styles/base.css
- Verify and correct token usage: frontend/src/ui/styles/public.css
- Verify and correct token usage: frontend/src/ui/styles/game.css
- Verify: all frontend/src tests

**Interfaces:**
- Produces: admin visual alignment without changing CRUD flow.
- Produces: successful full frontend test/build and responsive acceptance.

- [ ] **Step 1: Добавить token compliance test**

Рендер AdminPage с mocked admin API и проверить, что tabs/forms остаются доступны по прежним roles. Проверить отсутствие hard-coded old accent values #22c55e and old radial gradient в styles directory:

~~~bash
cd frontend
if rg -n '#22c55e|#0f172a|radial-gradient' src/ui/styles; then
  exit 1
fi
~~~

Expected before cleanup: command finds old tokens or test highlights inaccessible markup.

- [ ] **Step 2: Перенести admin colors to tokens**

Не менять tabs, forms, auth or CRUD handlers. Удалить конфликтующие inline background/color from AdminPage only when equivalent class is added to admin.css.

~~~css
.admin-shell {
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
}

.admin-primary-action {
  color: var(--accent-ink);
  background: var(--accent);
}
~~~

- [ ] **Step 3: Проверить responsive sizes manually in browser**

At widths 360, 768 and 1440:
- no horizontal page overflow;
- carousel itself scrolls horizontally;
- sticky action does not cover last card;
- drawer can close by keyboard;
- TV table fits 16:9 without hiding situation;
- light/dark keep content readable at 200% zoom.

Любой найденный layout defect исправить в соответствующем focused CSS file.

- [ ] **Step 4: Запустить full frontend unit suite**

~~~bash
cd frontend
npm test -- --run
~~~

Expected: PASS.

- [ ] **Step 5: Запустить production build**

~~~bash
cd frontend
npm run build
~~~

Expected: TypeScript and Vite PASS with no missing ProfilePage or global.css imports.

- [ ] **Step 6: Commit**

~~~bash
git add frontend/src/ui/pages/AdminPage.tsx frontend/src/ui/styles
git commit -m "style: align admin with MVP1 visual tokens"
~~~

Если manual fixes затронули другие уже перечисленные frontend files, добавить только их явными paths после проверки diff.
