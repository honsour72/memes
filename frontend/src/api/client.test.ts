import { afterEach, describe, it, expect, vi, beforeEach } from "vitest";
import * as api from "./client";

describe("api client", () => {
  beforeEach(() => {
    vi.stubGlobal("fetch", vi.fn());
    MockWebSocket.instances = [];
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("createMatch posts to versioned matches endpoint", async () => {
    const mockRes = {
      ok: true,
      json: () => Promise.resolve({
        match: { code: "ABC12345" },
        player: { id: "host-1" },
        playerToken: "host-token",
      }),
    };
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce(mockRes);

    const result = await api.createMatch({
      displayName: "Alice",
      maxPlayers: 6,
      cardHandSize: 6,
      limitType: "situations",
      situationLimit: 15,
      winnerMode: "leader_only",
      allowedTagIds: ["safe"],
    });

    expect(result.match.code).toBe("ABC12345");
    expect(result.playerToken).toBe("host-token");
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/matches"),
      expect.objectContaining({
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          displayName: "Alice",
          maxPlayers: 6,
          cardHandSize: 6,
          limitType: "situations",
          situationLimit: 15,
          winnerMode: "leader_only",
          allowedTagIds: ["safe"],
        }),
      }),
    );
  });

  it("createMatch sends separate meme and situation tag settings", async () => {
    const mockRes = { ok: true, json: () => Promise.resolve({ match: { code: "TAG12345" }, player: { id: "host-1" }, playerToken: "token" }) };
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce(mockRes);

    await api.createMatch({
      displayName: "Alice",
      maxPlayers: 4,
      cardHandSize: 6,
      limitType: "situations",
      situationLimit: 10,
      memeTagIds: ["meme-tag"],
      situationTagIds: ["situation-tag"],
      situationTagMode: "selected_plus_all",
    });

    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/matches"),
      expect.objectContaining({
        body: JSON.stringify({
          displayName: "Alice",
          maxPlayers: 4,
          cardHandSize: 6,
          limitType: "situations",
          situationLimit: 10,
          memeTagIds: ["meme-tag"],
          situationTagIds: ["situation-tag"],
          situationTagMode: "selected_plus_all",
        }),
      }),
    );
  });

  it("createMatch throws backend error text from JSON responses", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      json: () => Promise.resolve({ error: "not enough content" }),
    });

    await expect(api.createMatch({
      displayName: "Alice",
      maxPlayers: 6,
      limitType: "situations",
      situationLimit: 15,
    })).rejects.toThrow("not enough content");
  });

  it("submitSuggestion sends situation suggestions", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ suggestion: { id: "s1", status: "pending" } }),
    });

    const result = await api.submitSuggestion({ kind: "situation", text: "A situation" });

    expect(result.suggestion.status).toBe("pending");
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/suggestions"),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ kind: "situation", text: "A situation" }),
      }),
    );
  });

  it("submitSuggestion throws backend validation errors", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      json: () => Promise.resolve({ error: "text required" }),
    });

    await expect(api.submitSuggestion({ kind: "situation", text: "" })).rejects.toThrow("text required");
  });

  it("joinMatch sends displayName", async () => {
    const mockRes = { ok: true, json: () => Promise.resolve({ match: {}, player: { id: "p1" }, playerToken: "join-token" }) };
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce(mockRes);

    const result = await api.joinMatch("ABC", "Alice");
    expect(result.player.id).toBe("p1");
    expect(result.playerToken).toBe("join-token");
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/matches/ABC/join"),
      expect.objectContaining({
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ displayName: "Alice" }),
      })
    );
  });

  it("joinMatch throws on error", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      status: 409,
      json: () => Promise.resolve({ error: "match_full", code: "match_full" }),
    });

    await expect(api.joinMatch("ABC", "Alice")).rejects.toMatchObject({
      name: "ApiError",
      status: 409,
      code: "match_full",
    });
  });

  it("uses Bearer token for player mutations and never sends X-Player-ID", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ match: {}, players: [] }),
    });

    await api.submitMeme("ABC", "secret-token", "meme-1");

    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/matches/ABC/rounds/current/submit"),
      expect.objectContaining({
        headers: expect.objectContaining({
          "Content-Type": "application/json",
          Authorization: "Bearer secret-token",
        }),
      }),
    );
    expect(JSON.stringify((fetch as ReturnType<typeof vi.fn>).mock.calls)).not.toContain("X-Player-ID");
  });

  it("personalizes state with Authorization and never puts identity in the URL", async () => {
    const controller = new AbortController();
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ match: {}, players: [] }),
    });

    await api.getMatchState("ABC", "secret-token", controller.signal);

    const [url, options] = (fetch as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(url).not.toContain("playerId=");
    expect(options).toEqual(expect.objectContaining({
      headers: { Authorization: "Bearer secret-token" },
      signal: controller.signal,
    }));
  });

  it("keeps the response status when a stored player token is rejected", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      status: 401,
      json: () => Promise.resolve({ error: "invalid player token" }),
    });

    await expect(api.getMatchState("ABC", "expired-token")).rejects.toMatchObject({
      name: "ApiError",
      status: 401,
      message: "invalid player token",
    });
  });

  it("uses a Russian fallback when match state error has no JSON body", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      status: 503,
      json: () => Promise.reject(new Error("not json")),
    });

    await expect(api.getMatchState("ABC")).rejects.toThrow("Не удалось загрузить игру");
  });

  it("sends authenticated subscribe frame on every websocket connection", () => {
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", MockWebSocket);

    const onStatus = vi.fn();
    const unsubscribe = api.subscribeMatchState(
      "ABC",
      { mode: "player", token: "secret-token" },
      vi.fn(),
      onStatus,
    );
    expect(onStatus).toHaveBeenLastCalledWith("connecting");
    expect(MockWebSocket.instances[0].url).not.toContain("playerId=");
    MockWebSocket.instances[0].open();
    expect(onStatus).toHaveBeenLastCalledWith("open");
    expect(MockWebSocket.instances[0].send).toHaveBeenCalledWith(JSON.stringify({
      type: "subscribe",
      mode: "player",
      token: "secret-token",
    }));

    MockWebSocket.instances[0].serverClose();
    expect(onStatus).toHaveBeenLastCalledWith("reconnecting");
    vi.advanceTimersByTime(1000);
    expect(MockWebSocket.instances).toHaveLength(2);
    MockWebSocket.instances[1].open();
    expect(onStatus).toHaveBeenLastCalledWith("open");
    expect(MockWebSocket.instances[1].send).toHaveBeenCalledWith(JSON.stringify({
      type: "subscribe",
      mode: "player",
      token: "secret-token",
    }));
    unsubscribe();
  });

  it("subscribes table view without a token", () => {
    vi.stubGlobal("WebSocket", MockWebSocket);
    const unsubscribe = api.subscribeMatchState("ABC", { mode: "table" }, vi.fn());
    MockWebSocket.instances[0].open();
    expect(MockWebSocket.instances[0].send).toHaveBeenCalledWith(JSON.stringify({
      type: "subscribe",
      mode: "table",
    }));
    unsubscribe();
  });
});

class MockWebSocket {
  static instances: MockWebSocket[] = [];

  send = vi.fn();
  close = vi.fn();
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: (() => void) | null = null;

  constructor(public url: string) {
    MockWebSocket.instances.push(this);
  }

  open() {
    this.onopen?.();
  }

  serverClose() {
    this.onclose?.();
  }
}
