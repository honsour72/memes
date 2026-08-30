const GUEST_NAME_KEY = "meme-game-display-name";

export function getGuestDisplayName(): string {
  try {
    return localStorage.getItem(GUEST_NAME_KEY)?.trim() ?? "";
  } catch {
    return "";
  }
}

export function setGuestDisplayName(value: string): void {
  const normalized = value.trim();
  try {
    if (normalized) {
      localStorage.setItem(GUEST_NAME_KEY, normalized);
    } else {
      localStorage.removeItem(GUEST_NAME_KEY);
    }
  } catch {
    // Storage can be unavailable in private or restricted browser contexts.
  }
}
