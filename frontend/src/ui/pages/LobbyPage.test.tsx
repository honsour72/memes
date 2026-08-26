import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import { setStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { LobbyPage } from "./LobbyPage";

vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return {
    ...actual,
    startMatch: vi.fn(),
    leaveMatch: vi.fn(),
    kickPlayer: vi.fn(),
  };
});
vi.mock("../../hooks/useMatchState", () => ({ useMatchState: vi.fn() }));
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));
vi.mock("../components/InviteLink", () => ({ InviteLink: () => null }));
vi.mock("../components/ConnectionIndicator", () => ({ ConnectionIndicator: () => null }));

const state = {
  match: {
    id: "match-1",
    code: "ABC",
    status: "waiting_for_players" as const,
    hostPlayerId: "host-1",
    maxPlayers: 2,
    cardHandSize: 6,
    winnerMode: "leader_only" as const,
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any" as const,
  },
  players: [
    { id: "host-1", displayName: "Host", joinOrder: 1, score: 0, isActive: true },
    { id: "guest-2", displayName: "Guest", joinOrder: 2, score: 0, isActive: true },
  ],
};

function mockHook(playerId: string, token: string) {
  vi.mocked(useMatchState).mockReturnValue({
    state,
    loading: false,
    error: null,
    refresh: vi.fn(),
    session: { playerId, token },
    playerId,
    unauthorized: false,
    connectionStatus: "open",
  });
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABC/lobby"]}>
      <Routes>
        <Route path="/match/:code/lobby" element={<LobbyPage />} />
        <Route path="*" element={<span>redirected</span>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("LobbyPage roles", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    vi.spyOn(window, "confirm").mockReturnValue(true);
    setStoredPlayerSession("ABC", { playerId: "host-1", token: "host-token" });
    mockHook("host-1", "host-token");
  });

  it("shows host controls and sends the host token", async () => {
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Начать игру" }));
    await waitFor(() => expect(api.startMatch).toHaveBeenCalledWith("ABC", "host-token"));

    fireEvent.click(screen.getByRole("button", { name: "Убрать" }));
    await waitFor(() => expect(api.kickPlayer).toHaveBeenCalledWith("ABC", "host-token", "guest-2"));

    fireEvent.click(screen.getByRole("button", { name: "Выйти из игры" }));
    await waitFor(() => expect(api.leaveMatch).toHaveBeenCalledWith("ABC", "host-token"));
  });

  it("does not show host controls to a regular player", () => {
    setStoredPlayerSession("ABC", { playerId: "guest-2", token: "guest-token" });
    mockHook("guest-2", "guest-token");
    renderPage();

    expect(screen.queryByRole("button", { name: "Начать игру" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Убрать" })).toBeNull();
  });
});
