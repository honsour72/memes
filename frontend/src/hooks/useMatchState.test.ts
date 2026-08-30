import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api/client";
import { getStoredPlayerSession, setStoredPlayerSession } from "../auth/playerSession";
import { useMatchState } from "./useMatchState";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    getMatchState: vi.fn(),
    subscribeMatchState: vi.fn(() => vi.fn()),
  };
});

const matchState = {
  match: {
    id: "match-1",
    code: "ABC",
    status: "waiting_for_players" as const,
    maxPlayers: 4,
    cardHandSize: 6,
    winnerMode: "leader_only" as const,
    allowedTagIds: [],
    memeTagIds: [],
    situationTagIds: [],
    situationTagMode: "any" as const,
  },
  players: [],
};

describe("useMatchState", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    vi.mocked(api.getMatchState).mockResolvedValue(matchState);
    vi.mocked(api.subscribeMatchState).mockReturnValue(vi.fn());
  });

  it("loads and subscribes with the stored player token", async () => {
    setStoredPlayerSession("ABC", { playerId: "player-1", token: "secret-token" });

    const { result } = renderHook(() => useMatchState("ABC", { useWs: true }));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(api.getMatchState).toHaveBeenCalledWith("ABC", "secret-token", expect.any(AbortSignal));
    expect(api.subscribeMatchState).toHaveBeenCalledWith(
      "ABC",
      { mode: "player", token: "secret-token" },
      expect.any(Function),
      expect.any(Function),
    );
    expect(result.current.session).toEqual({ playerId: "player-1", token: "secret-token" });
    expect(result.current.playerId).toBe("player-1");
  });

  it("uses a public table subscription when no player session exists", async () => {
    const { result } = renderHook(() => useMatchState("ABC", { useWs: true }));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(api.getMatchState).toHaveBeenCalledWith("ABC", undefined, expect.any(AbortSignal));
    expect(api.subscribeMatchState).toHaveBeenCalledWith(
      "ABC",
      { mode: "table" },
      expect.any(Function),
      expect.any(Function),
    );
  });

	it("keeps table view public even when this browser has a player session", async () => {
	  setStoredPlayerSession("ABC", { playerId: "player-1", token: "must-not-leak" });
	  const { result } = renderHook(() => useMatchState("ABC", { useWs: true, tableView: true }));

	  await waitFor(() => expect(result.current.loading).toBe(false));
	  expect(api.getMatchState).toHaveBeenCalledWith("ABC", undefined, expect.any(AbortSignal));
	  expect(api.subscribeMatchState).toHaveBeenCalledWith(
		"ABC",
		{ mode: "table" },
		expect.any(Function),
		expect.any(Function),
	  );
	  expect(result.current.session).toBeNull();
	});

  it("clears only the current session on 401", async () => {
    setStoredPlayerSession("ABC", { playerId: "player-1", token: "expired-token" });
    setStoredPlayerSession("XYZ", { playerId: "player-2", token: "valid-token" });
    vi.mocked(api.getMatchState).mockRejectedValueOnce(new api.ApiError("invalid player token", 401));

    const { result } = renderHook(() => useMatchState("ABC"));

    await waitFor(() => expect(result.current.unauthorized).toBe(true));
    expect(result.current.session).toBeNull();
    expect(getStoredPlayerSession("ABC")).toBeNull();
    expect(getStoredPlayerSession("XYZ")).toEqual({ playerId: "player-2", token: "valid-token" });
  });

  it("clears an invalid token and reloads public in-progress state", async () => {
    setStoredPlayerSession("ABC", { playerId: "player-1", token: "expired" });
    vi.mocked(api.getMatchState)
      .mockRejectedValueOnce(new api.ApiError("invalid token", 401))
      .mockResolvedValueOnce({
        ...matchState,
        match: { ...matchState.match, status: "in_progress" },
      });

    const { result } = renderHook(() => useMatchState("ABC", { useWs: true }));

    await waitFor(() => expect(result.current.unauthorized).toBe(true));
    expect(api.getMatchState).toHaveBeenLastCalledWith("ABC", undefined, expect.any(AbortSignal));
    expect(result.current.state?.match.status).toBe("in_progress");
    expect(result.current.session).toBeNull();
    expect(api.subscribeMatchState).toHaveBeenLastCalledWith(
      "ABC",
      { mode: "table" },
      expect.any(Function),
      expect.any(Function),
    );
  });

  it("returns the state resolved by refresh", async () => {
    const { result } = renderHook(() => useMatchState("ABC"));
    await waitFor(() => expect(result.current.loading).toBe(false));

    const refreshedState = {
      ...matchState,
      match: { ...matchState.match, status: "in_progress" as const },
    };
    vi.mocked(api.getMatchState).mockResolvedValueOnce(refreshedState);

    let resolved: unknown;
    await act(async () => {
      resolved = await result.current.refresh();
    });

    expect(resolved).toEqual(refreshedState);
    expect(result.current.state).toEqual(refreshedState);
  });

  it("does not let an aborted request clear newer state", async () => {
    let rejectStale: ((error: Error) => void) | undefined;
    vi.mocked(api.getMatchState)
      .mockImplementationOnce(() => new Promise((_resolve, reject) => {
        rejectStale = reject;
      }))
      .mockResolvedValueOnce({
        ...matchState,
        match: { ...matchState.match, status: "in_progress" },
      });

    const { result } = renderHook(() => useMatchState("ABC"));
    await waitFor(() => expect(api.getMatchState).toHaveBeenCalledOnce());

    await act(async () => {
      await result.current.refresh();
    });
    await act(async () => {
      rejectStale?.(new Error("stale request failed"));
      await Promise.resolve();
    });

    expect(result.current.state?.match.status).toBe("in_progress");
    expect(result.current.error).toBeNull();
    expect(result.current.loading).toBe(false);
  });

  it("aborts stale fetches when the match code changes", async () => {
    const requests: AbortSignal[] = [];
    vi.mocked(api.getMatchState).mockImplementation((_code, _token, signal) => {
      requests.push(signal!);
      return new Promise(() => undefined);
    });

    const { rerender } = renderHook(
      ({ code }) => useMatchState(code),
      { initialProps: { code: "ABC" } },
    );
    await waitFor(() => expect(requests).toHaveLength(1));

    rerender({ code: "XYZ" });

    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[0].aborted).toBe(true);
    expect(requests[1].aborted).toBe(false);
  });

  it("unsubscribes and aborts when unmounted", async () => {
    const unsubscribe = vi.fn();
    let signal: AbortSignal | undefined;
    vi.mocked(api.subscribeMatchState).mockReturnValue(unsubscribe);
    vi.mocked(api.getMatchState).mockImplementation((_code, _token, requestSignal) => {
      signal = requestSignal;
      return new Promise(() => undefined);
    });

    const { unmount } = renderHook(() => useMatchState("ABC", { useWs: true }));
    await waitFor(() => expect(signal).toBeDefined());
    act(() => unmount());

    expect(signal?.aborted).toBe(true);
    expect(unsubscribe).toHaveBeenCalledOnce();
  });
});
