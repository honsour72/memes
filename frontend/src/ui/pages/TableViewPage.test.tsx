import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import type { MatchState, RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { TableViewPage } from "./TableViewPage";

vi.mock("../../hooks/useMatchState", () => ({ useMatchState: vi.fn() }));
vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return { ...actual, getRoundHistory: vi.fn() };
});
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));
vi.mock("../components/ConnectionIndicator", () => ({ ConnectionIndicator: () => null }));

const players = [
  { id: "alice", displayName: "Alice", joinOrder: 1, score: 2, isActive: true },
  { id: "bob", displayName: "Bob", joinOrder: 2, score: 1, isActive: true },
];

const lobbyState: MatchState = {
  match: {
    id: "match-1",
    code: "ABCD",
    status: "waiting_for_players",
    maxPlayers: 4,
    cardHandSize: 6,
    winnerMode: "leader_only",
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any",
  },
  players,
};

const activeState: MatchState = {
  ...lobbyState,
  match: { ...lobbyState.match, status: "in_progress", situationLimit: 10 },
  currentRound: {
    id: "round-1",
    roundIndex: 3,
    leaderPlayerId: "bob",
    situationText: "Когда появился общий стол",
    status: "waiting_for_submissions",
    submittedPlayerIds: ["alice"],
    submittedCount: 1,
    playerCount: 1,
    hasSubmitted: false,
    canVote: false,
    canLeaderPick: false,
    submissions: [
      {
        id: "submission-1",
        playerId: "alice",
        playerName: "Alice",
        meme: { id: "meme-1", title: "Мем Alice", imageUrl: "/static/meme-1.webp" },
      },
    ],
  },
};

const history: RoundHistoryItem[] = [{
  roundIndex: 1,
  situationId: "situation-1",
  situationText: "Финальная ситуация",
  isSkipped: false,
  submissions: [],
}];

function mockState(state: MatchState) {
  vi.mocked(useMatchState).mockReturnValue({
    state,
    loading: false,
    error: null,
    refresh: vi.fn(),
    session: null,
    playerId: null,
    unauthorized: false,
    connectionStatus: "open",
  });
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABCD/table"]}>
      <Routes>
        <Route path="/match/:code/table" element={<TableViewPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("TableViewPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockState(lobbyState);
    vi.mocked(api.getRoundHistory).mockResolvedValue(history);
  });

  it("renders a public table lobby", () => {
    renderPage();
    expect(useMatchState).toHaveBeenCalledWith("ABCD", { useWs: true, tableView: true });
    expect(screen.getByText("ABCD")).toBeTruthy();
    expect(screen.getByText("2 из 4 игроков")).toBeTruthy();
  });

  it("renders the live named table, progress and scores", () => {
    mockState(activeState);
    renderPage();

    expect(screen.getByText("Раунд 3 из 10")).toBeTruthy();
    expect(screen.getByRole("img", { name: "Мем Alice" })).toBeTruthy();
    expect(screen.getByText("Мемы на столе: 1 из 1")).toBeTruthy();
    expect(screen.getByText("Alice: 2")).toBeTruthy();
  });

  it("reuses public game results after completion", async () => {
    mockState({ ...lobbyState, match: { ...lobbyState.match, status: "completed" } });
    renderPage();

    expect(await screen.findByRole("heading", { name: "Итоги игры" })).toBeTruthy();
    await waitFor(() => expect(api.getRoundHistory).toHaveBeenCalledWith("ABCD"));
    expect(await screen.findByRole("heading", { name: "Раунд 1" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Новая игра" })).toBeTruthy();
  });
});
