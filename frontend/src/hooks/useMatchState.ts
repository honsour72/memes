import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import * as api from "../api/client";
import type { ConnectionStatus } from "../api/client";
import type { MatchState } from "../api/types";
import {
  clearStoredPlayerSession,
  getStoredPlayerSession,
  type StoredPlayerSession,
} from "../auth/playerSession";

export function useMatchState(code: string | undefined, options?: { useWs?: boolean; tableView?: boolean }) {
  const normalizedCode = code?.trim().toUpperCase() ?? "";
  const [state, setState] = useState<MatchState | null>(null);
  const [loading, setLoading] = useState(Boolean(normalizedCode));
  const [error, setError] = useState<string | null>(null);
  const [unauthorized, setUnauthorized] = useState(false);
  const [invalidatedCode, setInvalidatedCode] = useState<string | null>(null);
  const [connectionStatus, setConnectionStatus] = useState<ConnectionStatus>("connecting");
  const requestController = useRef<AbortController | null>(null);

  const session = useMemo<StoredPlayerSession | null>(() => {
    if (!normalizedCode || invalidatedCode === normalizedCode) return null;
    return getStoredPlayerSession(normalizedCode);
  }, [normalizedCode, invalidatedCode]);
  const effectiveSession = options?.tableView ? null : session;

  useEffect(() => {
    setUnauthorized(false);
    setInvalidatedCode(null);
    setState(null);
    setError(null);
  }, [normalizedCode]);

  const refresh = useCallback(() => {
    if (!normalizedCode || invalidatedCode === normalizedCode) {
      requestController.current?.abort();
      requestController.current = null;
      setLoading(false);
      return;
    }

    requestController.current?.abort();
    const controller = new AbortController();
    requestController.current = controller;
    setLoading(true);
    setError(null);

    api
      .getMatchState(normalizedCode, effectiveSession?.token, controller.signal)
      .then((nextState) => {
        if (!controller.signal.aborted) {
          setState(nextState);
          setUnauthorized(false);
        }
      })
      .catch((requestError: unknown) => {
        if (controller.signal.aborted) return;
		if (requestError instanceof api.ApiError && (requestError.status === 401 || requestError.status === 403)) {
          clearStoredPlayerSession(normalizedCode);
          setInvalidatedCode(normalizedCode);
          setUnauthorized(true);
          setState(null);
          setError(requestError.message);
          return;
        }
        setError(requestError instanceof Error ? requestError.message : "Failed to load match state");
      })
      .finally(() => {
        if (requestController.current === controller && !controller.signal.aborted) {
          setLoading(false);
        }
      });
  }, [effectiveSession?.token, invalidatedCode, normalizedCode]);

  useEffect(() => {
    refresh();
    return () => {
      requestController.current?.abort();
      requestController.current = null;
    };
  }, [refresh]);

  useEffect(() => {
    if (!normalizedCode || !options?.useWs || invalidatedCode === normalizedCode) return;
    let active = true;
    const subscription: api.MatchSubscription = effectiveSession
      ? { mode: "player", token: effectiveSession.token }
      : { mode: "table" };
    const unsubscribe = api.subscribeMatchState(
      normalizedCode,
      subscription,
      (nextState) => {
        if (!active) return;
        setState(nextState);
        setError(null);
        setLoading(false);
      },
      (status) => {
        if (active) setConnectionStatus(status);
      },
    );
    return () => {
      active = false;
      unsubscribe();
    };
  }, [effectiveSession?.token, invalidatedCode, normalizedCode, options?.useWs]);

  return {
    state,
    loading,
    error,
    refresh,
    session: effectiveSession,
    playerId: effectiveSession?.playerId ?? null,
    unauthorized,
    connectionStatus,
  };
}
