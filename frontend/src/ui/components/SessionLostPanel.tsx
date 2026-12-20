import { ActionLink } from "./GameLayout";
import type { MatchStateMatch } from "../../api/types";

type SessionLostPanelProps = {
  code: string;
  matchStatus: MatchStateMatch["status"];
};

export const SessionLostPanel = ({ code, matchStatus }: SessionLostPanelProps) => {
  const canRejoin = matchStatus === "waiting_for_players";

  return (
    <section className="notice-panel" role="alert">
      <p className="play-kicker">Сессия игрока</p>
      <h1>Игровая сессия потеряна</h1>
      <p>
        {canRejoin
          ? "Можно войти в комнату заново."
          : "После начала игры занять новое место нельзя, но общий стол доступен."}
      </p>
      <ActionLink type="primary" to={canRejoin ? `/match/${code}` : `/match/${code}/table`}>
        {canRejoin ? "Войти заново" : "Открыть общий стол"}
      </ActionLink>
    </section>
  );
};
