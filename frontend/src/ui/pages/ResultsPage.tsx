import { useEffect, useState } from "react";
import { Alert, Button, Card, Rate } from "antd";
import { StarFilled } from "@ant-design/icons";
import { useParams } from "react-router-dom";
import * as api from "../../api/client";
import type { RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { GameResults } from "../components/GameResults";
import { GameBar } from "../components/GameLayout";
import { PageStatus } from "../components/GamePanels";

export const ResultsPage = () => {
  const { code } = useParams<{ code: string }>();
  const { state, loading, error, session } = useMatchState(code, { useWs: false });
  const [roundHistory, setRoundHistory] = useState<RoundHistoryItem[]>([]);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const [ratingsOpen, setRatingsOpen] = useState(false);
  const [ratings, setRatings] = useState<Record<string, number>>({});
  const [ratingError, setRatingError] = useState<string | null>(null);

  useEffect(() => {
    if (!code) return;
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
  }, [code]);

  if (!code) return null;
  if (loading && !state) return <PageStatus />;
  if (error || !state) return <PageStatus error={error || "Игра не найдена"} />;

  const rate = async (roundIndex: number, situationId: string, rating: number) => {
    if (!session) return;
    const previousRating = ratings[situationId];
    setRatings((current) => ({ ...current, [situationId]: rating }));
    setRatingError(null);
    try {
      await api.rateSituation(code, session.token, situationId, rating);
    } catch (caught: unknown) {
      setRatings((current) => {
        const next = { ...current };
        if (previousRating === undefined) delete next[situationId];
        else next[situationId] = previousRating;
        return next;
      });
      const message = caught instanceof Error ? caught.message : `Не удалось оценить ситуацию ${roundIndex}`;
      setRatingError(message);
    }
  };

  return (
    <div className="results-page">
      <GameBar />

      <main className="results-page-main">
        <GameResults players={state.players} rounds={roundHistory} historyError={historyError} />

        {session && (
          <section className="situation-rating-section" aria-labelledby="rating-title">
            <Button onClick={() => setRatingsOpen((open) => !open)} aria-expanded={ratingsOpen}>
              Оценить ситуации
            </Button>

            {ratingsOpen && (
              <Card className="situation-rating-panel" variant="borderless">
                <h2 id="rating-title">Оценка ситуаций</h2>
                {ratingError && <Alert type="error" showIcon message={ratingError} />}
                {roundHistory.length === 0 && <p className="muted">Пока нечего оценивать.</p>}
                {roundHistory.map((round) => (
                  <div key={round.situationId} className="situation-rating-row">
                    <span className="situation-text">{round.situationText}</span>
                    <Rate
                      allowClear={false}
                      value={ratings[round.situationId] ?? 0}
                      character={({ index = 0 }) => (
                        <StarFilled aria-label={`Оценить ситуацию ${round.roundIndex} на ${index + 1}`} />
                      )}
                      onChange={(value) => rate(round.roundIndex, round.situationId, value)}
                    />
                  </div>
                ))}
              </Card>
            )}
          </section>
        )}
      </main>
    </div>
  );
};
