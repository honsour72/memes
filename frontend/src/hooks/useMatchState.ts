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
  const effectiveSessionRef = useRef<StoredPlayerSession | null>(null);

  const session = useMemo<StoredPlayerSession | null>(() => {
    if (!normalizedCode || invalidatedCode === normalizedCode) return null;
    return getStoredPlayerSession(normalizedCode);
  }, [normalizedCode, invalidatedCode]);
  const effectiveSession = options?.tableView ? null : session;
  effectiveSessionRef.current = effectiveSession;

  useEffect(() => {
    setUnauthorized(false);
    setInvalidatedCode(null);
    setState(null);
    setError(null);
  }, [normalizedCode]);

  const refresh = useCallback(async (): Promise<MatchState | null> => {
    if (!normalizedCode) {
      requestController.current?.abort();
      requestController.current = null;
      setLoading(false);
      return null;
    }

    requestController.current?.abort();
    const controller = new AbortController();
    requestController.current = controller;
    const requestSession = effectiveSessionRef.current;
    setLoading(true);
    setError(null);

    try {
      const nextState = await api.getMatchState(normalizedCode, requestSession?.token, controller.signal);
      if (controller.signal.aborted || requestController.current !== controller) return null;
      setState(nextState);
      if (requestSession) {
        setUnauthorized(false);
      }
      return nextState;
    } catch (requestError: unknown) {
      if (controller.signal.aborted || requestController.current !== controller) return null;
      if (
        !options?.tableView
        && requestSession
        && requestError instanceof api.ApiError
        && (requestError.status === 401 || requestError.status === 403)
      ) {
        clearStoredPlayerSession(normalizedCode);
        setInvalidatedCode(normalizedCode);
        setUnauthorized(true);

        try {
          const publicState = await api.getMatchState(normalizedCode, undefined, controller.signal);
          if (controller.signal.aborted || requestController.current !== controller) return null;
          setState(publicState);
          setError(null);
          return publicState;
        } catch (publicError: unknown) {
          if (!controller.signal.aborted && requestController.current === controller) {
            setError(publicError instanceof Error ? publicError.message : "Не удалось открыть общий стол");
          }
          return null;
        }
      }

      setError(requestError instanceof Error ? requestError.message : "Не удалось загрузить игру");
      return null;
    } finally {
      if (requestController.current === controller && !controller.signal.aborted) {
        setLoading(false);
      }
    }
  }, [normalizedCode, options?.tableView]);

  useEffect(() => {
    refresh();
    return () => {
      requestController.current?.abort();
      requestController.current = null;
    };
  }, [refresh]);

  useEffect(() => {
    if (!normalizedCode || !options?.useWs) return;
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
  }, [effectiveSession?.token, normalizedCode, options?.useWs]);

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
