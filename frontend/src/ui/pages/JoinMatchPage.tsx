import React, { useEffect, useState } from "react";
import { useParams, Link, useNavigate } from "react-router-dom";
import * as api from "../../api/client";
import {
  canPersistPlayerSession,
  clearStoredPlayerSession,
  getStoredPlayerSession,
  setStoredPlayerSession,
} from "../../auth/playerSession";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const JoinMatchPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [joining, setJoining] = useState(false);
  const [restoring, setRestoring] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [joinedAs, setJoinedAs] = useState<string | null>(null);

  useEffect(() => {
	const storedSession = code ? getStoredPlayerSession(code) : null;
	if (!code || !storedSession) {
      setRestoring(false);
      return;
    }

    api
	  .getMatchState(code, storedSession.token)
      .then((state) => {
		const me = state.players.find((player) => player.id === storedSession.playerId);
        if (!me || !me.isActive) {
		  clearStoredPlayerSession(code);
          setRestoring(false);
          return;
        }
        if (state.match.status === "waiting_for_players") {
          navigate(`/match/${code}/lobby`, { replace: true });
          return;
        }
        if (state.match.status === "in_progress") {
          navigate(`/match/${code}/play`, { replace: true });
          return;
        }
        navigate(`/match/${code}/results`, { replace: true });
      })
	  .catch((requestError) => {
		if (requestError instanceof api.ApiError && (requestError.status === 401 || requestError.status === 403)) {
		  clearStoredPlayerSession(code);
		}
		setRestoring(false);
	  });
  }, [code, navigate]);

  const handleJoin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!code) return;
    setError(null);
    setJoinedAs(null);
    setJoining(true);

    try {
      const data = await api.joinMatch(code, name || "Игрок");
	  setStoredPlayerSession(code, { playerId: data.player.id, token: data.playerToken });
      setJoinedAs(data.player.displayName);
	  navigate(`/match/${code}/lobby`, { replace: true });
    } catch (err: any) {
      setError(err?.message ?? "Не удалось войти в игру");
    } finally {
      setJoining(false);
    }
  };

  return (
    <div className="app-shell">
      <main className="app-main">
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title">Войти в игру</h2>
              <p className="card-subtitle">
                Код игры: <strong>{code}</strong>
              </p>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">
                ← На главную
              </Link>
              <ThemeToggleButton />
            </div>
          </header>

          {restoring ? (
            <p className="field-help">Возвращаем вас в текущую игру…</p>
          ) : (
            <form onSubmit={handleJoin}>
              <div className="field">
				<label className="field-label" htmlFor="join-display-name">Имя в игре</label>
                <input
				  id="join-display-name"
                  type="text"
                  className="field-input"
                  placeholder="Как вас будут видеть остальные"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
                {!canPersistPlayerSession() && (
                  <p className="field-help" style={{ color: "#f59e0b" }}>
                    Браузер не даёт запомнить вашу сессию. Если закрыть вкладку, в игру придётся входить заново.
                  </p>
                )}
              </div>

              <button type="submit" className="btn" disabled={joining}>
                {joining ? "Входим..." : "Войти"}
              </button>
            </form>
          )}

          {error && (
            <p className="field-help" style={{ color: "#f97373", marginTop: "0.75rem" }}>
              {error}
            </p>
          )}

          {joinedAs && (
            <p className="field-help" style={{ marginTop: "0.75rem" }}>
              Вы вошли как <strong>{joinedAs}</strong>. Переходим в лобби…
            </p>
          )}
        </section>
      </main>
    </div>
  );
};
