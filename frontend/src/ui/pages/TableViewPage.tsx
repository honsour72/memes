import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import * as api from "../../api/client";
import { getPublicOrigin } from "../../api/client";
import type { RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { GameResults } from "../components/GameResults";
import { RoundHeader } from "../components/RoundHeader";
import { SharedTable } from "../components/SharedTable";
import { TableLobby } from "../components/TableLobby";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const TableViewPage = () => {
  const { code } = useParams<{ code: string }>();
  const { state, loading, error, connectionStatus } = useMatchState(code, {
    useWs: true,
    tableView: true,
  });
  const [roundHistory, setRoundHistory] = useState<RoundHistoryItem[]>([]);
  const [historyError, setHistoryError] = useState<string | null>(null);

  useEffect(() => {
    if (!code || state?.match.status !== "completed") return;
    api.getRoundHistory(code)
      .then((rounds) => {
        setRoundHistory(rounds);
        setHistoryError(null);
      })
      .catch((caught: unknown) => {
        const message = caught instanceof Error ? caught.message : "Не удалось загрузить историю";
        setHistoryError(message);
      });
  }, [code, state?.match.status]);

  if (!code) return null;
  if (loading && !state) {
    return <main className="public-table-status"><p className="muted">Загрузка…</p></main>;
  }
  if (error || !state) {
    return (
      <main className="public-table-status">
        <p className="form-error">{error || "Комната не найдена"}</p>
        <Link to="/" className="btn-secondary">На главную</Link>
      </main>
    );
  }

  const { match, players, currentRound } = state;

  return (
    <div className="public-table-page">
      <ConnectionIndicator status={connectionStatus} />
      <header className="public-table-toolbar">
        <Link to="/" className="brand-link" aria-label="Мемы — на главную">Мемы</Link>
        <div>
          {match.status === "in_progress" && <span className="public-table-code">{code}</span>}
          <ThemeToggleButton />
        </div>
      </header>

      <main className="public-table-main">
        {match.status === "waiting_for_players" && (
          <TableLobby
            code={code}
            players={players}
            maxPlayers={match.maxPlayers}
            inviteURL={`${getPublicOrigin()}/match/${code}`}
          />
        )}

        {match.status === "in_progress" && currentRound && (
          <div className="public-table-game">
            <RoundHeader
              roundIndex={currentRound.roundIndex}
              situationLimit={match.situationLimit}
              situation={currentRound.situationText}
              deadlineAt={currentRound.deadlineAt}
              serverTime={state.serverTime}
            />
            <div className="public-table-layout">
              <SharedTable round={currentRound} players={players} />
              <aside className="public-scoreboard" aria-label="Счёт игроков">
                <p className="play-kicker">Счёт</p>
                <ol>
                  {[...players]
                    .sort((a, b) => b.score - a.score || a.joinOrder - b.joinOrder)
                    .map((player) => (
                      <li key={player.id}>
                        <span>{player.displayName}: {player.score}</span>
                      </li>
                    ))}
                </ol>
              </aside>
            </div>
          </div>
        )}

        {match.status === "completed" && (
          <GameResults players={players} rounds={roundHistory} historyError={historyError} />
        )}
      </main>
    </div>
  );
};
