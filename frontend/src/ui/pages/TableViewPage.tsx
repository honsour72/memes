import { useEffect, useState } from "react";
import { Card, List } from "antd";
import { useParams } from "react-router-dom";
import * as api from "../../api/client";
import { getPublicOrigin } from "../../api/client";
import type { RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { GameResults } from "../components/GameResults";
import { RoundHeader } from "../components/RoundHeader";
import { SharedTable } from "../components/SharedTable";
import { TableLobby } from "../components/TableLobby";
import { GameBar } from "../components/GameLayout";
import { PageStatus } from "../components/GamePanels";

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
    api
      .getRoundHistory(code)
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
  if (loading && !state) return <PageStatus />;
  if (error || !state) return <PageStatus error={error || "Комната не найдена"} />;

  const { match, players, currentRound } = state;

  return (
    <div className="public-table-page">
      <ConnectionIndicator status={connectionStatus} />
      <GameBar>{match.status === "in_progress" && <span className="public-table-code">{code}</span>}</GameBar>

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
                <Card title="Счёт" variant="borderless">
                  <List
                    rowKey="id"
                    split={false}
                    dataSource={[...players].sort((a, b) => b.score - a.score || a.joinOrder - b.joinOrder)}
                    renderItem={(player) => (
                      <List.Item>
                        {player.displayName}: {player.score}
                      </List.Item>
                    )}
                  />
                </Card>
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
