import { Alert, Card, Tag } from "antd";
import { ActionLink } from "./GameLayout";
import type { MatchStatePlayer, RoundHistoryItem } from "../../api/types";
import { MemeImage } from "./MemeImage";
import { ResultsPodium } from "./ResultsPodium";

type GameResultsProps = {
  players: MatchStatePlayer[];
  rounds: RoundHistoryItem[];
  historyError: string | null;
};

function joinNames(names: string[]): string {
  if (names.length < 2) return names[0] ?? "";
  if (names.length === 2) return `${names[0]} и ${names[1]}`;
  return `${names.slice(0, -1).join(", ")} и ${names.at(-1)}`;
}

function scoreLabel(score: number): string {
  const lastTwo = score % 100;
  const last = score % 10;
  const noun =
    lastTwo >= 11 && lastTwo <= 14
      ? "очков"
      : last === 1
        ? "очко"
        : last >= 2 && last <= 4
          ? "очка"
          : "очков";
  return `${score} ${noun}`;
}

export const GameResults = ({ players, rounds, historyError }: GameResultsProps) => {
  const standings = [...players].sort((a, b) => b.score - a.score || a.joinOrder - b.joinOrder);
  const topScore = standings[0]?.score;
  const winners = topScore === undefined ? [] : standings.filter((player) => player.score === topScore);

  return (
    <section className="game-results" aria-labelledby="game-results-title">
      <header className="game-results-header">
        <p className="play-kicker">Финальный счёт</p>
        <h1 id="game-results-title">Итоги игры</h1>
      </header>

      {winners.length > 0 && (
        <section className="game-results-winner" aria-label="Победители игры">
          <p className="game-results-winner-label">{winners.length === 1 ? "Победитель" : "Победители"}</p>
          <h2>{joinNames(winners.map((player) => player.displayName))}</h2>
          <p>{scoreLabel(topScore!)}</p>
        </section>
      )}

      {standings.length > 0 && <ResultsPodium players={standings} />}

      <ActionLink to="/create" type="primary" className="game-results-new-game">
        Новая игра
      </ActionLink>

      <section className="round-history" aria-labelledby="round-history-title">
        <div className="round-history-heading">
          <p className="play-kicker">Как всё было</p>
          <h2 id="round-history-title">Раунды игры</h2>
        </div>

        {historyError && <Alert type="error" showIcon message={historyError} />}
        {!historyError && rounds.length === 0 && <p className="muted">История раундов пока пуста.</p>}

        <div className="round-history-list">
          {rounds.map((round) => {
            const headingId = `round-history-${round.roundIndex}`;
            return (
              <article
                key={`${round.roundIndex}-${round.situationId}`}
                className="round-history-card"
                aria-labelledby={headingId}
              >
                <Card variant="borderless" className="game-panel">
                  <header>
                    <h3 id={headingId}>
                      Раунд {round.roundIndex}
                      {round.isSkipped ? " — пропущен" : ""}
                    </h3>
                    <p>{round.situationText}</p>
                  </header>

                  {round.submissions.length === 0 ? (
                    <p className="muted">В этом раунде мемы не отправляли.</p>
                  ) : (
                    <div className="round-history-memes">
                      {round.submissions.map((submission) => {
                        const isWinner = !round.isSkipped && submission.isWinner;
                        return (
                          <figure
                            key={submission.id}
                            className={`round-history-meme${isWinner ? " round-history-meme-winner" : ""}`}
                          >
                            <MemeImage
                              src={submission.meme.imageUrl}
                              alt={submission.meme.title?.trim() || `Мем ${submission.playerName}`}
                              className="round-history-image"
                            />
                            <figcaption>
                              <span>{submission.playerName}</span>
                              {isWinner && <Tag bordered={false}>Победитель</Tag>}
                            </figcaption>
                          </figure>
                        );
                      })}
                    </div>
                  )}
                </Card>
              </article>
            );
          })}
        </div>
      </section>
    </section>
  );
};
