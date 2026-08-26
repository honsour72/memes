import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import { getStoredPlayerSession, setStoredPlayerSession } from "../../auth/playerSession";
import { JoinMatchPage } from "./JoinMatchPage";

vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return { ...actual, joinMatch: vi.fn(), getMatchState: vi.fn() };
});
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));

function LocationProbe() {
  return <span data-testid="location">{useLocation().pathname}</span>;
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABC"]}>
      <Routes>
        <Route path="/match/:code" element={<JoinMatchPage />} />
        <Route path="*" element={<LocationProbe />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("JoinMatchPage", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    vi.mocked(api.joinMatch).mockResolvedValue({
      match: {
        id: "match-1",
        code: "ABC",
        status: "waiting_for_players",
        maxPlayers: 4,
        cardHandSize: 6,
        winnerMode: "leader_only",
        allowedTagIds: [],
        memeTagIds: [],
        situationTagIds: [],
        situationTagMode: "any",
      },
      player: { id: "player-2", matchId: "match-1", displayName: "Bob", joinOrder: 2, score: 0, isActive: true },
      playerToken: "join-token",
    });
  });

  it("stores the joined player token", async () => {
    renderPage();
    fireEvent.change(await screen.findByLabelText("Имя в игре"), { target: { value: "Bob" } });
    fireEvent.click(screen.getByRole("button", { name: "Войти" }));

    await waitFor(() => expect(getStoredPlayerSession("ABC")).toEqual({ playerId: "player-2", token: "join-token" }));
	expect((await screen.findByTestId("location")).textContent).toBe("/match/ABC/lobby");
  });

  it("restores an existing session with its token", async () => {
    setStoredPlayerSession("ABC", { playerId: "player-2", token: "stored-token" });
    vi.mocked(api.getMatchState).mockResolvedValue({
      match: {
        id: "match-1",
        code: "ABC",
        status: "in_progress",
        maxPlayers: 4,
        cardHandSize: 6,
        winnerMode: "leader_only",
        allowedTagIds: [],
        memeTagIds: [],
        situationTagIds: [],
        situationTagMode: "any",
      },
      players: [{ id: "player-2", displayName: "Bob", joinOrder: 2, score: 0, isActive: true }],
    });

    renderPage();

    await waitFor(() => expect(api.getMatchState).toHaveBeenCalledWith("ABC", "stored-token"));
	expect((await screen.findByTestId("location")).textContent).toBe("/match/ABC/play");
  });
});
