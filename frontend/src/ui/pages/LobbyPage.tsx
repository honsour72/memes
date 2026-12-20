import React from "react";
import { Avatar, Button, Card, Alert, List, Tag } from "antd";
import { DesktopOutlined, ArrowRightOutlined, TeamOutlined } from "@ant-design/icons";
import { useNavigate, useParams } from "react-router-dom";
import * as api from "../../api/client";
import type { MatchState } from "../../api/types";
import { getPublicOrigin } from "../../api/client";
import { clearStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { InviteLink } from "../components/InviteLink";
import { ActionLink, GameBar } from "../components/GameLayout";
import { ConfirmAction, PageStatus } from "../components/GamePanels";

function mutationError(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

export const LobbyPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
  const { state, loading, error, refresh, session, playerId, unauthorized, connectionStatus } = useMatchState(
    code,
    { useWs: true },
  );
  const [starting, setStarting] = React.useState(false);
  const [leaving, setLeaving] = React.useState(false);
  const [busyPlayerId, setBusyPlayerId] = React.useState<string | null>(null);
  const [err, setErr] = React.useState<string | null>(null);

  const navigateForState = React.useCallback(
    (actual: MatchState | null): boolean => {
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
    },
    [code, navigate],
  );

  React.useEffect(() => {
    if (code && state?.match.status === "waiting_for_players" && (!session || unauthorized)) {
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
    if (!code || !session) return;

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

  const handleKick = async (targetPlayerId: string) => {
    if (!code || !session) return;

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
  if (!state) return <PageStatus error={loading ? null : error} />;

  const { match, players } = state;
  const count = players.filter((player) => player.isActive).length;
  const missing = Math.max(0, match.maxPlayers - count);
  const host = match.hostPlayerId === playerId;
  const waiting = match.status === "waiting_for_players";
  const startLabel =
    missing === 0 ? "Начать игру" : `Ждём ещё ${missing} ${missing === 1 ? "игрока" : "игроков"}`;

  return (
    <div className="app-shell lobby-page">
      <ConnectionIndicator status={connectionStatus} />
      <GameBar>
        {session && (
          <ConfirmAction
            title="Точно выйти из игры?"
            label="Выйти из игры"
            danger
            busy={leaving}
            onConfirm={handleLeave}
          />
        )}
      </GameBar>
      <main className="lobby-main">
        <header className="lobby-heading">
          <h1>Лобби</h1>
          <span role="status">{missing ? "Собираем компанию" : "Все в сборе"}</span>
        </header>
        <div className="lobby-content">
          {waiting && (
            <Card variant="borderless" className="game-panel lobby-invite">
              <InviteLink code={code} url={`${getPublicOrigin()}/match/${code}`} />
            </Card>
          )}
          <section aria-labelledby="players-title" className="lobby-roster">
            <Card variant="borderless" className="game-panel">
              <div className="lobby-section-heading">
                <h2 id="players-title">Игроки</h2>
                <span>
                  <TeamOutlined aria-hidden="true" /> {count} / {match.maxPlayers}
                </span>
              </div>
              <List
                className="lobby-player-list"
                split={false}
                dataSource={players}
                rowKey="id"
                renderItem={(player) => (
                  <List.Item className="lobby-player-row">
                    <Avatar aria-hidden="true" className={player.id === playerId ? "lobby-me" : ""} size={38}>
                      {Array.from(player.displayName)[0]?.toUpperCase()}
                    </Avatar>
                    <div className="lobby-player-name">
                      <strong>{player.displayName}</strong>
                      {player.id === playerId && <Tag bordered={false}>вы</Tag>}
                      {player.id === match.hostPlayerId && <span>организатор</span>}
                      {!player.isActive && <span>вышел</span>}
                    </div>
                    {host && player.id !== playerId && player.isActive && (
                      <ConfirmAction
                        title={`Убрать игрока ${player.displayName} из игры?`}
                        label="Убрать"
                        danger
                        busy={busyPlayerId === player.id}
                        onConfirm={() => handleKick(player.id)}
                      />
                    )}
                  </List.Item>
                )}
              />
              {err && <Alert type="error" showIcon message={err} />}
              {host && waiting && (
                <Button
                  className="lobby-start"
                  type="primary"
                  block
                  icon={missing ? undefined : <ArrowRightOutlined aria-hidden="true" />}
                  iconPosition="end"
                  onClick={handleStart}
                  disabled={missing > 0 || starting}
                  loading={starting}
                >
                  {starting ? "Запускаем…" : startLabel}
                </Button>
              )}
            </Card>
          </section>
          <aside className="lobby-table-link">
            <ActionLink to={`/match/${code}/table`} icon={<DesktopOutlined aria-hidden="true" />} block>
              Открыть общий стол
            </ActionLink>
            <p>Для телевизора или второго устройства. Место игрока не требуется.</p>
          </aside>
        </div>
      </main>
    </div>
  );
};
