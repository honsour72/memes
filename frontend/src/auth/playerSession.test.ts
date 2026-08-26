import { beforeEach, describe, expect, it } from "vitest";
import {
  clearStoredPlayerSession,
  getStoredPlayerSession,
  setStoredPlayerSession,
} from "./playerSession";

describe("player session storage", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
  });

  it("normalizes match codes and stores the token in preferred localStorage", () => {
    setStoredPlayerSession(" abc ", { playerId: "p1", token: "secret" });

    expect(getStoredPlayerSession("ABC")).toEqual({ playerId: "p1", token: "secret" });
    expect(localStorage.getItem("meme-game-sessions")).toContain("secret");
    expect(sessionStorage.getItem("meme-game-sessions")).toBeNull();
  });

  it("falls back to sessionStorage on read", () => {
    sessionStorage.setItem(
      "meme-game-sessions",
      JSON.stringify({ ROOM: { playerId: "p2", token: "session-token" } }),
    );

    expect(getStoredPlayerSession("room")).toEqual({ playerId: "p2", token: "session-token" });
  });

  it("removes the insecure legacy player-id storage", () => {
    localStorage.setItem("meme-game-player", JSON.stringify({ ABC: "legacy-id" }));
    sessionStorage.setItem("meme-game-player", JSON.stringify({ ABC: "legacy-id-2" }));

    expect(getStoredPlayerSession("ABC")).toBeNull();
    expect(localStorage.getItem("meme-game-player")).toBeNull();
    expect(sessionStorage.getItem("meme-game-player")).toBeNull();
  });

  it("clears only the requested match session", () => {
    setStoredPlayerSession("ABC", { playerId: "p1", token: "token-1" });
    setStoredPlayerSession("XYZ", { playerId: "p2", token: "token-2" });

    clearStoredPlayerSession("abc");

    expect(getStoredPlayerSession("ABC")).toBeNull();
    expect(getStoredPlayerSession("XYZ")).toEqual({ playerId: "p2", token: "token-2" });
  });

  it("rejects incomplete or malformed stored sessions", () => {
    localStorage.setItem("meme-game-sessions", JSON.stringify({ ABC: { playerId: "p1" } }));
    expect(getStoredPlayerSession("ABC")).toBeNull();

    localStorage.setItem("meme-game-sessions", "not-json");
    expect(getStoredPlayerSession("ABC")).toBeNull();
  });
});
