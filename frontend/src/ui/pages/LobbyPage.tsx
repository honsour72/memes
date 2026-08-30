import React from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import * as api from "../../api/client";
import type { MatchState } from "../../api/types";
import { getPublicOrigin } from "../../api/client";
import { clearStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { InviteLink } from "../components/InviteLink";
import { ThemeToggleButton } from "../components/UtilityButtons";

function mutationError(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

export const LobbyPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
  const {
    state,
    loading,
    error,
    refresh,
    session,
    playerId,
    unauthorized,
    connectionStatus,
  } = useMatchState(code, { useWs: true });
  const [starting, setStarting] = React.useState(false);
  const [leaving, setLeaving] = React.useState(false);
  const [busyPlayerId, setBusyPlayerId] = React.useState<string | null>(null);
  const [err, setErr] = React.useState<string | null>(null);

  const navigateForState = React.useCallback((actual: MatchState | null): boolean => {
    if (!code || !actual) return false;
    if (actual.match.status === "in_progress") {
      navigate(`/match/${code}/play`, { replace: true });
      return true;
    }
    if (actual.match.status === "completed") {
      navigate(`/match/${code}/results`, { replace: true });
      return true;
    }
    return false;
  }, [code, navigate]);

  React.useEffect(() => {
    if (
      code
      && state?.match.status === "waiting_for_players"
      && (!session || unauthorized)
    ) {
      navigate(`/match/${code}`, { replace: true });
    }
  }, [code, navigate, session, state?.match.status, unauthorized]);

  React.useEffect(() => {
    const me = state?.players.find((player) => player.id === playerId);
    if (code && playerId && me && !me.isActive) {
      clearStoredPlayerSession(code);
      navigate(`/match/${code}`, { replace: true });
    }
  }, [code, navigate, playerId, state?.players]);

  React.useEffect(() => {
    navigateForState(state);
  }, [navigateForState, state]);

  const handleStart = async () => {
    if (!code || !session) return;
    setErr(null);
    setStarting(true);
    try {
      const next = await api.startMatch(code, session.token);
      const actual = await refresh();
      if (!navigateForState(actual)) navigateForState(next);
    } catch (startError: unknown) {
      const actual = await refresh();
      if (!navigateForState(actual)) {
        setErr(mutationError(startError, "Не удалось начать игру"));
      }
    } finally {
      setStarting(false);
    }
  };

  const handleLeave = async () => {
    if (!code || !session || !window.confirm("Точно выйти из игры?")) return;

    setErr(null);
    setLeaving(true);
    try {
      await api.leaveMatch(code, session.token);
      clearStoredPlayerSession(code);
      navigate("/", { replace: true });
    } catch (leaveError: unknown) {
      const actual = await refresh();
      const me = actual?.players.find((player) => player.id === playerId);
      if (actual && (!me || !me.isActive)) {
        clearStoredPlayerSession(code);
        navigate("/", { replace: true });
      } else if (!navigateForState(actual)) {
        setErr(mutationError(leaveError, "Не удалось выйти из игры"));
      }
    } finally {
      setLeaving(false);
    }
  };

  const handleKick = async (targetPlayerId: string, displayName: string) => {
    if (!code || !session || !window.confirm(`Убрать игрока ${displayName} из игры?`)) return;

    setErr(null);
    setBusyPlayerId(targetPlayerId);
    try {
      await api.kickPlayer(code, session.token, targetPlayerId);
      await refresh();
    } catch (kickError: unknown) {
      const actual = await refresh();
      const target = actual?.players.find((player) => player.id === targetPlayerId);
      const kickConfirmed = Boolean(actual && (!target || !target.isActive));
      if (!kickConfirmed && !navigateForState(actual)) {
        setErr(mutationError(kickError, "Не удалось убрать игрока"));
      }
    } finally {
      setBusyPlayerId(null);
    }
  };

  if (!code) return null;
  if (loading && !state) {
    return (
      <div className="app-shell">
        <main className="app-main"><p className="muted">Загрузка…</p></main>
      </div>
    );
  }
  if (error && !state) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <p className="form-error">{error}</p>
          <Link to="/" className="btn-secondary">На главную</Link>
        </main>
      </div>
    );
  }

  const match = state?.match;
  const players = state?.players ?? [];
  const activePlayers = players.filter((player) => player.isActive);
  const missing = Math.max(0, (match?.maxPlayers ?? 0) - activePlayers.length);
  const canManagePlayers = match?.hostPlayerId === playerId;
  const inviteUrl = `${getPublicOrigin()}/match/${code}`;
  const startLabel = starting
    ? "Запускаем…"
    : missing > 0
      ? `Ждём ещё ${missing} игроков`
      : "Начать игру";

  return (
    <div className="app-shell lobby-page animate-fade-in">
      <ConnectionIndicator status={connectionStatus} />
      <header className="lobby-gamebar">
        <Link className="home-wordmark" to="/">Мемы</Link>
        <div className="lobby-gamebar-actions">
          {session && (
            <button type="button" className="btn-ghost" onClick={handleLeave} disabled={leaving}>
              {leaving ? "Выходим…" : "Выйти из игры"}
            </button>
          )}
          <ThemeToggleButton />
        </div>
      </header>

      <main className="lobby-main animate-fade-in-up animate-slow">
        <section className="lobby-card">
          <header className="lobby-header">
            <div>
              <p className="play-kicker">Комната собирается</p>
              <h1>Лобби</h1>
            </div>
            <p className="lobby-count">{activePlayers.length} / {match?.maxPlayers ?? 0}</p>
          </header>

          {match?.status === "waiting_for_players" && (
            <InviteLink code={code} url={inviteUrl} />
          )}

          <div className="lobby-content">
            <section aria-labelledby="players-title">
              <div className="lobby-section-heading">
                <h2 id="players-title">Игроки</h2>
                <span>{activePlayers.length}</span>
              </div>
              <ol className="lobby-player-list">
                {players.map((player) => (
                  <li key={player.id} className="lobby-player-row">
                    <span className="lobby-player-order">{player.joinOrder}</span>
                    <span className="lobby-player-name">
                      <strong>{player.displayName}</strong>
                      <span className="lobby-player-roles">
                        {player.id === playerId && <span>вы</span>}
                        {player.id === match?.hostPlayerId && <span>организатор</span>}
                        {!player.isActive && <span>вышел</span>}
                      </span>
                    </span>
                    {canManagePlayers && player.id !== playerId && player.isActive && (
                      <button
                        type="button"
                        className="btn-ghost"
                        onClick={() => handleKick(player.id, player.displayName)}
                        disabled={busyPlayerId === player.id}
                      >
                        {busyPlayerId === player.id ? "Убираем…" : "Убрать"}
                      </button>
                    )}
                  </li>
                ))}
              </ol>
            </section>

            <aside className="lobby-table-link">
              <p className="play-kicker">Для общего экрана</p>
              <p>Стол можно открыть на телевизоре, ноутбуке или ещё одном телефоне.</p>
              <Link className="btn-secondary" to={`/match/${code}/table`}>Открыть общий стол</Link>
            </aside>
          </div>

          {err && <p className="form-error lobby-error" role="alert">{err}</p>}
        </section>
      </main>

      {canManagePlayers && match?.status === "waiting_for_players" && (
        <div className="lobby-sticky-action">
          <button
            type="button"
            className="btn sticky-primary"
            onClick={handleStart}
            disabled={missing > 0 || starting}
          >
            {startLabel}
          </button>
        </div>
      )}
    </div>
  );
};
