import type { MatchState, JoinMatchResponse, RoundHistoryItem } from "./types";

const env = import.meta.env;
const isViteDevServer = Boolean(env.DEV);
const explicitApiBase = env.VITE_API_BASE;
const explicitPublicOrigin = env.VITE_PUBLIC_ORIGIN;
const configuredHostIP = env.VITE_HOST_IP;
const devHostIP = isViteDevServer ? configuredHostIP : undefined;
const devApiPort = isViteDevServer ? env.VITE_API_PORT : undefined;

// API base resolution:
// 1. Explicit VITE_API_BASE — highest priority (prod deployments).
// 2. Vite dev server origin with the port swapped to the backend port.
// 3. window.location.origin — Docker/prod where nginx proxies backend paths.
// 4. http://localhost:8080 — final fallback (SSR, tests).
function getApiBase(): string {
  if (explicitApiBase) return explicitApiBase.replace(/\/+$/, "");

  if (typeof window !== "undefined") {
    const origin = window.location.origin;
    // Vite dev server runs on :5173. Use the same hostname for the backend so
    // LAN clients do not try to call localhost on their own device.
    if (/:5173$/.test(origin)) {
      const backendPort = devApiPort || "8080";
      if (devHostIP) return `http://${devHostIP}:${backendPort}`;
      return `${window.location.protocol}//${window.location.hostname}:${backendPort}`;
    }

    // Built frontend is served by nginx, which proxies /api/v1, /api/v1/ws, and /static.
    return origin;
  }

  return "http://localhost:8080";
}

const API_BASE = getApiBase();

export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function requestJSON<T>(path: string, init: RequestInit | undefined, fallbackMessage: string): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, init);
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string; code?: string };
    throw new ApiError(data.error || fallbackMessage, res.status, data.code);
  }
  return res.json() as Promise<T>;
}

function playerHeaders(token: string, json = false): HeadersInit {
  return {
    ...(json ? { "Content-Type": "application/json" } : {}),
    Authorization: `Bearer ${token}`,
  };
}

export function getApiBaseUrl(): string {
  return API_BASE;
}

// Public origin for invite links: what users paste into phones.
// In prod this is the domain we're deployed on; in dev we fall back to HOST_IP
// so the phone on the same WiFi can open the link.
export function getPublicOrigin(): string {
  if (explicitPublicOrigin) return explicitPublicOrigin.replace(/\/+$/, "");

  if (typeof window !== "undefined") {
    const origin = window.location.origin;
    if (configuredHostIP && isLoopbackHost(window.location.hostname)) {
      return `${window.location.protocol}//${configuredHostIP}${window.location.port ? `:${window.location.port}` : ""}`;
    }
    return origin;
  }
  return "";
}

function isLoopbackHost(hostname: string): boolean {
  return hostname === "localhost" || hostname === "127.0.0.1" || hostname === "::1" || hostname === "[::1]";
}

function wsBase(): string {
  if (API_BASE.startsWith("https://")) return API_BASE.replace("https://", "wss://");
  if (API_BASE.startsWith("http://")) return API_BASE.replace("http://", "ws://");
  return "ws://localhost:8080";
}

export async function createMatch(body: {
  displayName: string;
  maxPlayers: number;
  cardHandSize?: number;
  limitType: "situations" | "playtime";
  situationLimit?: number;
  timeLimitMinutes?: number;
  roundTimeLimitSeconds?: number;
  winnerMode?: string;
  allowedTagIds?: string[];
  memeTagIds?: string[];
  situationTagIds?: string[];
  situationTagMode?: "only_selected" | "selected_plus_all" | "any";
}): Promise<JoinMatchResponse> {
  return requestJSON<JoinMatchResponse>("/api/v1/matches", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  }, "Failed to create match");
}

export async function getMatchState(code: string, token?: string, signal?: AbortSignal): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}`, {
    ...(token ? { headers: playerHeaders(token) } : {}),
    ...(signal ? { signal } : {}),
  }, "Не удалось загрузить игру");
}

export async function joinMatch(code: string, displayName: string): Promise<JoinMatchResponse> {
  return requestJSON<JoinMatchResponse>(`/api/v1/matches/${code}/join`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ displayName: displayName || "Player" }),
  }, "Failed to join");
}

export async function startMatch(code: string, token: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/start`, {
    method: "POST",
    headers: playerHeaders(token),
  }, "Failed to start");
}

export async function submitMeme(code: string, token: string, memeId: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/rounds/current/submit`, {
    method: "POST",
    headers: playerHeaders(token, true),
    body: JSON.stringify({ memeId }),
  }, "Failed to submit");
}

export async function vote(code: string, token: string, submissionId: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/rounds/current/vote`, {
    method: "POST",
    headers: playerHeaders(token, true),
    body: JSON.stringify({ submissionId }),
  }, "Failed to vote");
}

export async function leaderPick(code: string, token: string, submissionIds: string[]): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/rounds/current/leader-pick`, {
    method: "POST",
    headers: playerHeaders(token, true),
    body: JSON.stringify({ submissionIds }),
  }, "Failed to pick");
}

export async function leaveMatch(code: string, token: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/leave`, {
    method: "POST",
    headers: playerHeaders(token),
  }, "Failed to leave");
}

export async function kickPlayer(code: string, token: string, targetPlayerId: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/players/${targetPlayerId}/kick`, {
    method: "POST",
    headers: playerHeaders(token),
  }, "Failed to remove player");
}

export async function skipRoundWait(code: string, token: string): Promise<MatchState> {
  return requestJSON<MatchState>(`/api/v1/matches/${code}/rounds/current/skip`, {
    method: "POST",
    headers: playerHeaders(token),
  }, "Failed to skip waiting");
}

export async function getRoundHistory(code: string): Promise<RoundHistoryItem[]> {
  const data = await requestJSON<{ rounds?: RoundHistoryItem[] }>(
    `/api/v1/matches/${code}/rounds/history`,
    undefined,
    "Failed to load round history",
  );
  return data.rounds ?? [];
}

export async function submitSuggestion(input: {
  kind?: "meme" | "situation";
  title?: string;
  imageUrl?: string;
  text?: string;
  language?: string;
  notes?: string;
  tagIds?: string[];
}): Promise<{ suggestion: { id: string; status: string } }> {
  return requestJSON<{ suggestion: { id: string; status: string } }>("/api/v1/suggestions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  }, "Failed to submit suggestion");
}

export async function rateSituation(code: string, token: string, situationId: string, rating: number): Promise<void> {
  await requestJSON<unknown>(`/api/v1/matches/${code}/rounds/ratings`, {
    method: "POST",
    headers: playerHeaders(token, true),
    body: JSON.stringify({ situationId, rating }),
  }, "Failed to rate situation");
}

export type ConnectionStatus = "connecting" | "open" | "reconnecting" | "closed";

export type MatchSubscription =
  | { mode: "player"; token: string }
  | { mode: "table" };

/**
 * Subscribe to match state updates via WebSocket.
 * Exponential backoff (1s → 2s → 4s → 8s → 16s max) on disconnect, reset on open.
 * Surfaces connection status so the UI can show "reconnecting" when the phone
 * briefly loses signal.
 */
export function subscribeMatchState(
  code: string,
  subscription: MatchSubscription,
  onState: (state: MatchState) => void,
  onStatus?: (status: ConnectionStatus) => void,
): () => void {
  const wsUrl = `${wsBase()}/api/v1/ws/match/${code}`;

  let ws: WebSocket | null = null;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let closed = false;
  let backoffMs = 1000;
  const maxBackoff = 16000;

  const setStatus = (s: ConnectionStatus) => {
    if (onStatus) onStatus(s);
  };

  function connect() {
    setStatus(backoffMs === 1000 ? "connecting" : "reconnecting");
    const socket = new WebSocket(wsUrl);
    ws = socket;

    socket.onopen = () => {
      socket.send(JSON.stringify({ type: "subscribe", ...subscription }));
      backoffMs = 1000; // reset on success
      setStatus("open");
    };

    socket.onmessage = (e) => {
      try {
        const state = JSON.parse(e.data as string) as MatchState;
        onState(state);
      } catch {
        // ignore malformed frames
      }
    };

    socket.onerror = () => {
      // onclose will fire right after; reconnect is scheduled there.
    };

    socket.onclose = () => {
      if (closed) {
        setStatus("closed");
        return;
      }
      setStatus("reconnecting");
      reconnectTimer = setTimeout(connect, backoffMs);
      backoffMs = Math.min(backoffMs * 2, maxBackoff);
    };
  }

  connect();

  return () => {
    closed = true;
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    if (ws) {
      ws.onopen = null;
      ws.onclose = null;
      ws.onerror = null;
      ws.onmessage = null;
      ws.close();
    }
  };
}
