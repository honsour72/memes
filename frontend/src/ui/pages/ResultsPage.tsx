import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import * as api from "../../api/client";
import type { RoundHistoryItem } from "../../api/types";
import { useMatchState } from "../../hooks/useMatchState";
import { GameResults } from "../components/GameResults";
import { ThemeToggleButton } from "../components/UtilityButtons";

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
    api.getRoundHistory(code)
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
  if (loading && !state) {
    return <main className="public-table-status"><p className="muted">Загрузка…</p></main>;
  }
  if (error || !state) {
    return (
      <main className="public-table-status">
        <p className="form-error">{error || "Игра не найдена"}</p>
        <Link to="/" className="btn-secondary">На главную</Link>
      </main>
    );
  }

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
      <header className="public-table-toolbar">
        <Link to="/" className="brand-link" aria-label="Мемы — на главную">Мемы</Link>
        <ThemeToggleButton />
      </header>

      <main className="results-page-main">
        <GameResults players={state.players} rounds={roundHistory} historyError={historyError} />

        {session && (
          <section className="situation-rating-section" aria-labelledby="rating-title">
            <button
              type="button"
              className="btn-secondary"
              onClick={() => setRatingsOpen((open) => !open)}
              aria-expanded={ratingsOpen}
            >
              Оценить ситуации
            </button>

            {ratingsOpen && (
              <div className="situation-rating-panel">
                <h2 id="rating-title">Оценка ситуаций</h2>
                {ratingError && <p className="form-error" role="alert">{ratingError}</p>}
                {roundHistory.length === 0 && <p className="muted">Пока нечего оценивать.</p>}
                {roundHistory.map((round) => (
                  <div key={round.situationId} className="situation-rating-row">
                    <span>{round.situationText}</span>
                    <div className="star-rating" aria-label={`Оценка ситуации ${round.roundIndex}`}>
                      {[1, 2, 3, 4, 5].map((value) => (
                        <button
                          key={value}
                          type="button"
                          className={value <= (ratings[round.situationId] ?? 0) ? "star-rating-active" : ""}
                          onClick={() => rate(round.roundIndex, round.situationId, value)}
                          aria-label={`Оценить ситуацию ${round.roundIndex} на ${value}`}
                        >
                          ★
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  );
};
