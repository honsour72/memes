import { Card, Tag } from "antd";
import type { MatchStatePlayer } from "../../api/types";
import { InviteLink } from "./InviteLink";

type TableLobbyProps = {
  code: string;
  players: MatchStatePlayer[];
  maxPlayers: number;
  inviteURL: string;
};

export const TableLobby = ({ code, players, maxPlayers, inviteURL }: TableLobbyProps) => {
  const activePlayers = players.filter((player) => player.isActive);

  return (
    <section className="table-lobby" aria-labelledby="table-lobby-title">
      <div className="table-lobby-copy">
        <p className="play-kicker">Общий экран</p>
        <h1 id="table-lobby-title">Собирайте компанию</h1>
        <p className="table-lobby-lead">
          Откройте ссылку или отсканируйте QR-код на телефоне. Игра начнётся,
          когда организатор будет готов.
        </p>

        <div className="table-lobby-roster">
          <div className="table-lobby-roster-heading">
            <h2>Уже в комнате</h2>
            <span>{activePlayers.length} из {maxPlayers} игроков</span>
          </div>
          <ul className="table-player-list">
            {activePlayers.map((player) => (
              <li key={player.id}><Tag bordered={false}>{player.displayName}</Tag></li>
            ))}
          </ul>
        </div>
      </div>

      <Card variant="borderless" className="game-panel">
        <InviteLink code={code} url={inviteURL} qrInitiallyVisible />
      </Card>
    </section>
  );
};
