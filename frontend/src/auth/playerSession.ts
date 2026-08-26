export interface StoredPlayerSession {
  playerId: string;
  token: string;
}

const SESSION_STORAGE_KEY = "meme-game-sessions";
const LEGACY_PLAYER_ID_KEY = "meme-game-player";

function normalizeCode(code: string): string {
  return code.trim().toUpperCase();
}

function availableStorages(): Storage[] {
  if (typeof window === "undefined") return [];
  const result: Storage[] = [];
  for (const getStorage of [() => window.localStorage, () => window.sessionStorage]) {
    try {
      const storage = getStorage();
      const probe = "__meme-game-storage-probe__";
      storage.setItem(probe, "1");
      storage.removeItem(probe);
      result.push(storage);
    } catch {
      // Try the next browser storage. Private modes can disable one of them.
    }
  }
  return result;
}

function removeLegacyIdentity(): void {
  for (const storage of availableStorages()) {
    try {
      storage.removeItem(LEGACY_PLAYER_ID_KEY);
    } catch {
      // Storage availability can change while the page is open.
    }
  }
}

function parseSessions(raw: string | null): Record<string, StoredPlayerSession> {
  if (!raw) return {};
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return parsed as Record<string, StoredPlayerSession>;
  } catch {
    return {};
  }
}

function isStoredPlayerSession(value: unknown): value is StoredPlayerSession {
  if (!value || typeof value !== "object") return false;
  const candidate = value as Partial<StoredPlayerSession>;
  return (
    typeof candidate.playerId === "string" &&
    candidate.playerId.trim() !== "" &&
    typeof candidate.token === "string" &&
    candidate.token.trim() !== ""
  );
}

export function getStoredPlayerSession(code: string): StoredPlayerSession | null {
  removeLegacyIdentity();
  const normalizedCode = normalizeCode(code);
  if (!normalizedCode) return null;

  for (const storage of availableStorages()) {
    try {
      const candidate = parseSessions(storage.getItem(SESSION_STORAGE_KEY))[normalizedCode];
      if (isStoredPlayerSession(candidate)) return candidate;
    } catch {
      // Continue with the fallback storage.
    }
  }
  return null;
}

export function setStoredPlayerSession(code: string, session: StoredPlayerSession): void {
  removeLegacyIdentity();
  const normalizedCode = normalizeCode(code);
  if (!normalizedCode || !isStoredPlayerSession(session)) return;

  const [storage] = availableStorages();
  if (!storage) return;
  try {
    const sessions = parseSessions(storage.getItem(SESSION_STORAGE_KEY));
    sessions[normalizedCode] = { playerId: session.playerId, token: session.token };
    storage.setItem(SESSION_STORAGE_KEY, JSON.stringify(sessions));
  } catch {
    // The player can rejoin if persistence becomes unavailable.
  }
}

export function clearStoredPlayerSession(code: string): void {
  removeLegacyIdentity();
  const normalizedCode = normalizeCode(code);
  if (!normalizedCode) return;

  for (const storage of availableStorages()) {
    try {
      const sessions = parseSessions(storage.getItem(SESSION_STORAGE_KEY));
      delete sessions[normalizedCode];
      if (Object.keys(sessions).length === 0) {
        storage.removeItem(SESSION_STORAGE_KEY);
      } else {
        storage.setItem(SESSION_STORAGE_KEY, JSON.stringify(sessions));
      }
    } catch {
      // Best-effort cleanup across localStorage and sessionStorage.
    }
  }
}

export function canPersistPlayerSession(): boolean {
  return availableStorages().length > 0;
}
