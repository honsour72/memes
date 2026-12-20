import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import type { MatchState } from "../../api/types";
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
vi.mock("../components/ConnectionIndicator", () => ({ ConnectionIndicator: () => null }));

const host = { id: "host-1", displayName: "Host", joinOrder: 1, score: 0, isActive: true };
const guest = { id: "guest-2", displayName: "Guest", joinOrder: 2, score: 0, isActive: true };

const baseState: MatchState = {
  match: {
    id: "match-1",
    code: "ABCD",
    status: "waiting_for_players",
    hostPlayerId: "host-1",
    maxPlayers: 2,
    cardHandSize: 6,
    winnerMode: "leader_only",
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any",
  },
  players: [host, guest],
};

function mockHook(options: {
  state?: MatchState | null;
  playerId?: string | null;
  token?: string | null;
  unauthorized?: boolean;
  loading?: boolean;
  refresh?: ReturnType<typeof vi.fn>;
} = {}) {
  const state = options.state === undefined ? baseState : options.state;
  const playerId = options.playerId === undefined ? "host-1" : options.playerId;
  const token = options.token === undefined ? "host-token" : options.token;
  const refresh = options.refresh ?? vi.fn().mockResolvedValue(state);
  vi.mocked(useMatchState).mockReturnValue({
    state,
    loading: options.loading ?? false,
    error: null,
    refresh,
    session: playerId && token ? { playerId, token } : null,
    playerId,
    unauthorized: options.unauthorized ?? false,
    connectionStatus: "open",
  });
  return refresh;
}

function LocationProbe() {
  return <span data-testid="location">{useLocation().pathname}</span>;
}

function LobbyRoute() {
  return (
    <>
      <LocationProbe />
      <Routes>
        <Route path="/match/:code/lobby" element={<LobbyPage />} />
        <Route path="*" element={<span>redirected</span>} />
      </Routes>
    </>
  );
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/match/ABCD/lobby"]}>
      <LobbyRoute />
    </MemoryRouter>,
  );
}

describe("LobbyPage", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    vi.mocked(api.startMatch).mockResolvedValue(baseState);
    vi.mocked(api.leaveMatch).mockResolvedValue(baseState);
    vi.mocked(api.kickPlayer).mockResolvedValue(baseState);
    setStoredPlayerSession("ABCD", { playerId: "host-1", token: "host-token" });
    mockHook();
  });

  it("shows the room code and gates start until the roster is ready", () => {
    mockHook({
      state: {
        ...baseState,
        match: { ...baseState.match, maxPlayers: 4 },
        players: [host],
      },
    });
    renderPage();

    expect(screen.getByText("ABCD")).toBeTruthy();
    const start = screen.getByRole("button", { name: "Ждём ещё 3 игроков" }) as HTMLButtonElement;
    expect(start.disabled).toBe(true);
    expect(screen.getByRole("link", { name: "Открыть общий стол" }).getAttribute("href")).toBe(
      "/match/ABCD/table",
    );
  });

  it("keeps host mutations token-authenticated and reconciled", async () => {
    const refresh = mockHook();
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Начать игру" }));
    await waitFor(() => expect(api.startMatch).toHaveBeenCalledWith("ABCD", "host-token"));
    expect(refresh).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Убрать" }));
    fireEvent.click((await screen.findAllByRole("button", { name: "Убрать" })).at(-1)!);
    await waitFor(() => expect(api.kickPlayer).toHaveBeenCalledWith("ABCD", "host-token", "guest-2"));

    fireEvent.click(screen.getByRole("button", { name: "Выйти из игры" }));
    fireEvent.click((await screen.findAllByRole("button", { name: "Выйти из игры" })).at(-1)!);
    await waitFor(() => expect(api.leaveMatch).toHaveBeenCalledWith("ABCD", "host-token"));
  });

  it("does not show organizer controls to a regular player", () => {
    setStoredPlayerSession("ABCD", { playerId: "guest-2", token: "guest-token" });
    mockHook({ playerId: "guest-2", token: "guest-token" });
    renderPage();

    expect(screen.queryByRole("button", { name: "Начать игру" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Убрать" })).toBeNull();
    expect(screen.getByText("вы")).toBeTruthy();
    expect(screen.getByText("организатор")).toBeTruthy();
  });

  it("waits for public lobby state before routing a lost session to join", async () => {
    mockHook({ state: null, playerId: null, token: null, unauthorized: true, loading: true });
    const view = renderPage();
    expect(screen.getByTestId("location").textContent).toBe("/match/ABCD/lobby");

    mockHook({ state: baseState, playerId: null, token: null, unauthorized: true });
    view.rerender(
      <MemoryRouter initialEntries={["/match/ABCD/lobby"]}>
        <LobbyRoute />
      </MemoryRouter>,
    );

    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/match/ABCD"));
  });

  it("navigates to play when a failed start actually committed", async () => {
    const inProgress: MatchState = {
      ...baseState,
      match: { ...baseState.match, status: "in_progress" },
    };
    const refresh = vi.fn().mockResolvedValue(inProgress);
    mockHook({ refresh });
    vi.mocked(api.startMatch).mockRejectedValueOnce(new Error("connection reset"));
    renderPage();

    fireEvent.click(screen.getByRole("button", { name: "Начать игру" }));

    await waitFor(() => expect(refresh).toHaveBeenCalled());
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/match/ABCD/play"));
  });
});
