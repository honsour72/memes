import { beforeEach, describe, expect, it } from "vitest";
import { getGuestDisplayName, setGuestDisplayName } from "./guestName";

describe("guest display name", () => {
  beforeEach(() => localStorage.clear());

  it("normalizes and persists a guest display name", () => {
    setGuestDisplayName("  Alice  ");
    expect(getGuestDisplayName()).toBe("Alice");
  });

  it("removes an empty display name", () => {
    localStorage.setItem("meme-game-display-name", "Alice");
    setGuestDisplayName("   ");
    expect(getGuestDisplayName()).toBe("");
  });
});
