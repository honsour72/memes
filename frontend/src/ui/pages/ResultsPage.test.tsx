import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import type { MatchState, RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { ResultsPage } from "./ResultsPage";

vi.mock("../../hooks/useMatchState", () => ({ useMatchState: vi.fn() }));
vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return { ...actual, getRoundHistory: vi.fn(), rateSituation: vi.fn() };
});
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));

const state: MatchState = {
  match: {
    id: "match-1",
    code: "ABCD",
    status: "completed",
    maxPlayers: 2,
    cardHandSize: 6,
    winnerMode: "leader_only",
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any",
  },
  players: [
    { id: "alice", displayName: "Alice", joinOrder: 1, score: 2, isActive: true },
    { id: "bob", displayName: "Bob", joinOrder: 2, score: 1, isActive: true },
  ],
};

const history: RoundHistoryItem[] = [{
  roundIndex: 1,
  situationId: "situation-1",
  situationText: "Ситуация для оценки",
  isSkipped: false,
  submissions: [],
}];

function mockHook(session: { playerId: string; token: string } | null) {
  vi.mocked(useMatchState).mockReturnValue({
    state,
    loading: false,
    error: null,
    refresh: vi.fn(),
    session,
    playerId: session?.playerId ?? null,
    unauthorized: !session,
    connectionStatus: "open",
  });
}

function LocationProbe() {
  return <span data-testid="location">{useLocation().pathname}</span>;
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABCD/results"]}>
      <LocationProbe />
      <Routes>
        <Route path="/match/:code/results" element={<ResultsPage />} />
        <Route path="*" element={<span>redirected</span>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("ResultsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.getRoundHistory).mockResolvedValue(history);
    vi.mocked(api.rateSituation).mockResolvedValue(undefined);
    mockHook(null);
  });

  it("keeps final results and new game public without a player session", async () => {
    renderPage();

    expect(useMatchState).toHaveBeenCalledWith("ABCD", { useWs: false });
    expect(screen.getByTestId("location").textContent).toBe("/match/ABCD/results");
    expect(screen.getByRole("link", { name: "Новая игра" }).getAttribute("href")).toBe("/create");
    expect(screen.queryByRole("button", { name: "Оценить ситуации" })).toBeNull();
    expect(await screen.findByRole("heading", { name: "Раунд 1" })).toBeTruthy();
  });

  it("offers situation ratings only to a valid player session", async () => {
    mockHook({ playerId: "alice", token: "player-token" });
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Оценить ситуации" }));
    const stars = await screen.findAllByRole("button", { name: /оценить ситуацию 1 на/i });
    fireEvent.click(stars[4]);

    await waitFor(() => expect(api.rateSituation).toHaveBeenCalledWith(
      "ABCD",
      "player-token",
      "situation-1",
      5,
    ));
  });
});
