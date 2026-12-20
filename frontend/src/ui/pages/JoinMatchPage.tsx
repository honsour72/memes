import { Alert, Button, Input } from "antd";
import React, { useEffect, useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
import * as api from "../../api/client";
import {
  canPersistPlayerSession,
  clearStoredPlayerSession,
  getStoredPlayerSession,
  setStoredPlayerSession,
} from "../../auth/playerSession";
import { FormPage } from "../components/GamePanels";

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
        if (
          requestError instanceof api.ApiError &&
          (requestError.status === 401 || requestError.status === 403)
        ) {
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
    <FormPage title="Войти в игру">
      <form className="game-form" onSubmit={handleJoin}>
        <div>
          Комната <strong>{code}</strong>
        </div>
        {restoring ? (
          <span role="status">Возвращаем вас в текущую игру…</span>
        ) : (
          <>
            <label htmlFor="join-display-name">Имя в игре</label>
            <Input
              id="join-display-name"
              placeholder="Как вас будут видеть остальные"
              value={name}
              autoComplete="nickname"
              maxLength={50}
              onChange={(event) => setName(event.target.value)}
            />
            {!canPersistPlayerSession() && (
              <Alert
                type="warning"
                message="Браузер не сохраняет сессию. Не закрывайте вкладку во время игры."
              />
            )}
            <Button type="primary" htmlType="submit" loading={joining} disabled={joining}>
              Войти
            </Button>
          </>
        )}
        {error && <Alert showIcon type="error" message={error} />}
        {joinedAs && <span role="status">Вы вошли как {joinedAs}. Переходим в лобби…</span>}
      </form>
    </FormPage>
  );
};
