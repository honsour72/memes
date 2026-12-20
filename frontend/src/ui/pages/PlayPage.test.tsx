import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import type { MatchState, MatchStateRound } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { PlayPage } from "./PlayPage";

vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return {
    ...actual,
    submitMeme: vi.fn(),
    vote: vi.fn(),
    leaderPick: vi.fn(),
    skipRoundWait: vi.fn(),
    leaveMatch: vi.fn(),
    kickPlayer: vi.fn(),
  };
});
vi.mock("../../hooks/useMatchState", () => ({ useMatchState: vi.fn() }));
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));
vi.mock("../components/ConnectionIndicator", () => ({ ConnectionIndicator: () => null }));
vi.mock("../components/AFKWarningModal", () => ({
  useIdleWarning: () => ({ show: false, countdown: 0, dismiss: vi.fn() }),
  AFKWarningModal: () => null,
}));

const players = [
  { id: "host-1", displayName: "Host", joinOrder: 1, score: 0, isActive: true },
  { id: "leader-1", displayName: "Leader", joinOrder: 2, score: 1, isActive: true },
  { id: "alice", displayName: "Alice", joinOrder: 3, score: 2, isActive: true },
];

const hand = [
  { id: "meme-1", title: "Мем 1", imageUrl: "/static/meme-1.webp" },
  { id: "meme-2", title: "Мем 2", imageUrl: "/static/meme-2.webp" },
];

const waitingRound: MatchStateRound = {
  id: "round-1",
  roundIndex: 3,
  leaderPlayerId: "leader-1",
  situationText: "Когда созвон закончился вовремя",
  status: "waiting_for_submissions",
  submittedPlayerIds: [],
  submittedCount: 0,
  playerCount: 2,
  hasSubmitted: false,
  canVote: false,
  canLeaderPick: false,
  submissions: [],
};

const baseState: MatchState = {
  match: {
    id: "match-1",
    code: "ABCD",
    status: "in_progress",
    hostPlayerId: "host-1",
    maxPlayers: 3,
    cardHandSize: 2,
    situationLimit: 10,
    winnerMode: "vote_only",
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any",
  },
  players,
  currentRound: waitingRound,
  myHand: hand,
};

const aliceSubmission = {
  id: "submission-alice",
  playerId: "alice",
  playerName: "Alice",
  meme: { id: "meme-1", title: "Мем Alice", imageUrl: "/static/meme-1.webp" },
};
const hostSubmission = {
  id: "submission-host",
  playerId: "host-1",
  playerName: "Host",
  meme: { id: "meme-3", title: "Мем Host", imageUrl: "/static/meme-3.webp" },
};

const submittedState: MatchState = {
  ...baseState,
  currentRound: {
    ...waitingRound,
    submittedPlayerIds: ["alice"],
    submittedCount: 1,
    hasSubmitted: true,
    submissions: [aliceSubmission],
    mySubmission: aliceSubmission,
  },
  myHand: [hand[1]],
};

let hookState: MatchState | null;
let hookPlayerId: string | null;
let hookSession: { playerId: string; token: string } | null;
let hookUnauthorized: boolean;
let hookRefresh: ReturnType<typeof vi.fn>;

function setHook(options: {
  state?: MatchState | null;
  playerId?: string | null;
  session?: { playerId: string; token: string } | null;
  unauthorized?: boolean;
  refresh?: ReturnType<typeof vi.fn>;
} = {}) {
  hookState = options.state === undefined ? baseState : options.state;
  hookPlayerId = options.playerId === undefined ? "alice" : options.playerId;
  hookSession = options.session === undefined
    ? { playerId: hookPlayerId ?? "alice", token: "player-token" }
    : options.session;
  hookUnauthorized = options.unauthorized ?? false;
  hookRefresh = options.refresh ?? vi.fn().mockResolvedValue(hookState);
}

function LocationProbe() {
  return <span data-testid="location">{useLocation().pathname}</span>;
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABCD/play"]}>
      <LocationProbe />
      <Routes>
        <Route path="/match/:code/play" element={<PlayPage />} />
        <Route path="*" element={<span>redirected</span>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("PlayPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setHook();
    vi.mocked(useMatchState).mockImplementation(() => ({
      state: hookState,
      loading: false,
      error: null,
      refresh: hookRefresh,
      session: hookSession,
      playerId: hookPlayerId,
      unauthorized: hookUnauthorized,
      connectionStatus: "open",
    }));
    vi.mocked(api.submitMeme).mockResolvedValue(submittedState);
    vi.mocked(api.vote).mockResolvedValue(baseState);
    vi.mocked(api.leaderPick).mockResolvedValue(baseState);
    vi.mocked(api.skipRoundWait).mockResolvedValue(baseState);
    vi.mocked(api.leaveMatch).mockResolvedValue(baseState);
    vi.mocked(api.kickPlayer).mockResolvedValue(baseState);
    vi.spyOn(window, "confirm").mockReturnValue(true);
  });

  it("starts an eligible player on their private hand with the round number", () => {
    renderPage();

    expect(screen.getByRole("heading", { name: "Моя рука" })).toBeTruthy();
    expect(screen.getByText("Раунд 3 из 10")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Отправить мем" })).toBeTruthy();
  });

  it("starts the round leader on the shared table", () => {
    setHook({ state: { ...baseState, myHand: [] }, playerId: "leader-1" });
    renderPage();

    expect(screen.getByRole("heading", { name: "Общий стол" })).toBeTruthy();
  });

  it("switches to the table after submit and lets the player reopen a read-only hand", async () => {
    const refresh = vi.fn(async () => {
      hookState = submittedState;
      return submittedState;
    });
    setHook({ refresh });
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Мем 1" }));
    fireEvent.click(screen.getByRole("button", { name: "Отправить мем" }));
    expect(await screen.findByRole("heading", { name: "Общий стол" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Моя рука" }));
    expect(screen.queryByRole("button", { name: "Отправить мем" })).toBeNull();
    const remaining = screen.getByRole("button", { name: "Мем 1" });
    expect(remaining.getAttribute("aria-disabled")).toBe("true");
    expect(remaining.querySelector("img")?.src).toContain("/static/meme-2.webp");
  });

  it("shows submissions live without author captions or premature decision controls", () => {
    setHook({
      state: {
        ...baseState,
        currentRound: {
          ...waitingRound,
          submittedPlayerIds: ["host-1"],
          submittedCount: 1,
          submissions: [hostSubmission],
        },
      },
    });
    renderPage();
    fireEvent.click(screen.getByRole("button", { name: "Общий стол" }));

    expect(screen.getByRole("img", { name: "Мем 1" })).toBeTruthy();
    expect(screen.queryByText("Host")).toBeNull();
    expect(screen.queryByRole("button", { name: "Проголосовать" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Выбрать победителя" })).toBeNull();
  });

  it("disables a voter's own submission", () => {
    setHook({
      state: {
        ...submittedState,
        currentRound: {
          ...submittedState.currentRound!,
          status: "waiting_for_decision",
          submittedPlayerIds: ["alice", "host-1"],
          submittedCount: 2,
          canVote: true,
          submissions: [aliceSubmission, hostSubmission],
        },
      },
    });
    renderPage();

    const ownCard = screen.getByRole("button", { name: "Мем 1" });
    expect(ownCard.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(ownCard);
    expect(screen.queryByRole("button", { name: "Проголосовать" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Мем 2" }));
    expect(screen.getByRole("button", { name: "Проголосовать" })).toBeTruthy();
  });

  it("resets an eligible player to the hand when a new round arrives", () => {
    setHook({ state: submittedState });
    const view = renderPage();
    expect(screen.getByRole("heading", { name: "Общий стол" })).toBeTruthy();

    hookState = {
      ...baseState,
      currentRound: { ...waitingRound, id: "round-2", roundIndex: 4 },
    };
    view.rerender(
      <MemoryRouter initialEntries={["/match/ABCD/play"]}>
        <LocationProbe />
        <Routes>
          <Route path="/match/:code/play" element={<PlayPage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByRole("heading", { name: "Моя рука" })).toBeTruthy();
    expect(screen.getByText("Раунд 4 из 10")).toBeTruthy();
  });

  it("shows session recovery instead of redirecting an in-progress viewer", () => {
    setHook({ state: baseState, playerId: null, session: null, unauthorized: true });
    renderPage();

    expect(screen.getByRole("heading", { name: "Игровая сессия потеряна" })).toBeTruthy();
    expect(screen.getByTestId("location").textContent).toBe("/match/ABCD/play");
  });

  it("keeps a failed submit disabled until reconciliation finishes", async () => {
    let resolveRefresh: ((state: MatchState) => void) | undefined;
    const refresh = vi.fn(() => new Promise<MatchState>((resolve) => {
      resolveRefresh = resolve;
    }));
    setHook({ refresh });
    vi.mocked(api.submitMeme).mockRejectedValueOnce(new Error("connection reset"));
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Мем 1" }));
    fireEvent.click(screen.getByRole("button", { name: "Отправить мем" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect((screen.getByRole("button", { name: "Отправляем…" }) as HTMLButtonElement).disabled).toBe(true);

    resolveRefresh?.(baseState);
    expect(await screen.findByText("connection reset")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Отправить мем" }) as HTMLButtonElement).disabled).toBe(false);
  });
});
