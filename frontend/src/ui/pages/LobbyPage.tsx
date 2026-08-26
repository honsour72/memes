import React from "react";
import { useParams, Link, useNavigate } from "react-router-dom";
import { InviteLink } from "../components/InviteLink";
import { PlayerBadge } from "../components/PlayerBadge";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import * as api from "../../api/client";
import { getPublicOrigin } from "../../api/client";
import { clearStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { ThemeToggleButton } from "../components/UtilityButtons";

function formatPlayersCount(count: number): string {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return `${count} игрок`;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return `${count} игрока`;
  return `${count} игроков`;
}

export const LobbyPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
  const { state, loading, error, refresh, session, playerId, unauthorized, connectionStatus } = useMatchState(code, { useWs: true });
  const [starting, setStarting] = React.useState(false);
  const [leaving, setLeaving] = React.useState(false);
  const [busyPlayerId, setBusyPlayerId] = React.useState<string | null>(null);
  const [err, setErr] = React.useState<string | null>(null);

  React.useEffect(() => {
	if (code && (!session || unauthorized)) {
      navigate(`/match/${code}`, { replace: true });
    }
	}, [code, navigate, session, unauthorized]);

	React.useEffect(() => {
	  const me = state?.players.find((player) => player.id === playerId);
	  if (code && playerId && me && !me.isActive) {
		clearStoredPlayerSession(code);
		navigate(`/match/${code}`, { replace: true });
	  }
	}, [code, navigate, playerId, state?.players]);

  const handleStart = async () => {
	if (!code || !session) return;
    setErr(null);
    setStarting(true);
    try {
	  await api.startMatch(code, session.token);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось начать игру");
    } finally {
      setStarting(false);
    }
  };

  const handleLeave = async () => {
	if (!code || !session) return;
    const confirmed = window.confirm("Точно выйти из игры?");
    if (!confirmed) return;

    setErr(null);
    setLeaving(true);
    try {
	  await api.leaveMatch(code, session.token);
	  clearStoredPlayerSession(code);
      navigate("/", { replace: true });
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось выйти из игры");
    } finally {
      setLeaving(false);
    }
  };

  const handleKick = async (targetPlayerId: string, displayName: string) => {
	if (!code || !session) return;
    const confirmed = window.confirm(`Убрать игрока ${displayName} из игры?`);
    if (!confirmed) return;

    setErr(null);
    setBusyPlayerId(targetPlayerId);
    try {
	  await api.kickPlayer(code, session.token, targetPlayerId);
      refresh();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось убрать игрока");
    } finally {
      setBusyPlayerId(null);
    }
  };

  React.useEffect(() => {
    if (state?.match?.status === "in_progress") {
      navigate(`/match/${code}/play`, { replace: true });
    }
  }, [state?.match?.status, code, navigate]);

  React.useEffect(() => {
    if (state?.match?.status === "completed") {
      navigate(`/match/${code}/results`, { replace: true });
    }
  }, [state?.match?.status, code, navigate]);

  if (!code) return null;
  if (loading && !state) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <p className="muted">Загрузка…</p>
        </main>
      </div>
    );
  }
  if (error) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <p className="muted" style={{ color: "#f97373" }}>{error}</p>
          <Link to="/" className="btn-secondary">На главную</Link>
        </main>
      </div>
    );
  }
  const m = state?.match;
  const players = state?.players ?? [];
  const activePlayers = players.filter((player) => player.isActive);
  const remainingPlayers = Math.max(0, (m?.maxPlayers ?? 0) - activePlayers.length);
  const canStart = m?.status === "waiting_for_players" && remainingPlayers === 0;
  const startDisabledReason =
    m?.status !== "waiting_for_players"
      ? "Игра уже началась"
      : remainingPlayers > 0
        ? `Осталось: ${formatPlayersCount(remainingPlayers)}`
        : "";
  const inviteUrl = `${getPublicOrigin()}/match/${code}`;
	const canManagePlayers = m?.hostPlayerId === playerId;

  return (
    <div className="app-shell animate-fade-in">
      <ConnectionIndicator status={connectionStatus} />
      <main className="app-main animate-fade-in-up animate-slow">
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title">Лобби</h2>
              <p className="card-subtitle">
                {m?.status === "waiting_for_players"
                  ? `${activePlayers.length} / ${m?.maxPlayers} игроков`
                  : "Игра уже началась"}
              </p>
            </div>
            <div className="card-actions">
              <PlayerBadge state={state} playerId={playerId} />
              <button type="button" className="btn-secondary" onClick={handleLeave} disabled={leaving}>
                {leaving ? "Выходим..." : "Выйти из игры"}
              </button>
              <ThemeToggleButton />
            </div>
          </header>

          {m?.status === "waiting_for_players" && inviteUrl && (
            <InviteLink url={inviteUrl} label="Приглашение" />
          )}

          <div className="field">
            <label className="field-label">Игроки</label>
            <ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
              {players.map((p) => (
                <li key={p.id} className="player-row">
                  <div>
                    <span className="badge" style={{ marginRight: "0.5rem" }}>#{p.joinOrder}</span>
                    {p.displayName}
                    <span className="muted"> ({p.isActive ? "присоединился" : "вышел"})</span>
                  </div>
                  {canManagePlayers && p.id !== playerId && p.isActive && (
                    <button
                      type="button"
                      className="btn-ghost"
                      onClick={() => handleKick(p.id, p.displayName)}
                      disabled={busyPlayerId === p.id}
                    >
                      {busyPlayerId === p.id ? "Убираем..." : "Убрать"}
                    </button>
                  )}
                </li>
              ))}
            </ul>
          </div>

          {err && <p className="field-help" style={{ color: "#f97373" }}>{err}</p>}

		  {canManagePlayers && m?.status === "waiting_for_players" && (
            <button
              type="button"
              className="btn"
              onClick={handleStart}
              disabled={!canStart || starting}
              title={startDisabledReason}
            >
              {starting ? "Запускаем…" : "Начать игру"}
            </button>
          )}
		  {canManagePlayers && startDisabledReason && m?.status === "waiting_for_players" && (
            <p className="field-help" style={{ marginTop: "0.5rem" }}>{startDisabledReason}</p>
          )}
        </section>
      </main>
    </div>
  );
};
