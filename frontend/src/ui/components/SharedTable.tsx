import type {
  MatchStatePlayer,
  MatchStateRound,
  MatchStateSubmission,
} from "../../api/types";
import { MemeImage } from "./MemeImage";

type SharedTableProps = {
  round: MatchStateRound;
  players: MatchStatePlayer[];
  selectedSubmissionId?: string | null;
  onSelectSubmission?: (id: string) => void;
  isSubmissionDisabled?: (submission: MatchStateSubmission) => boolean;
};

export const SharedTable = ({
  round,
  players,
  selectedSubmissionId = null,
  onSelectSubmission,
  isSubmissionDisabled,
}: SharedTableProps) => {
  const submissions = round.submissions ?? [];

  return (
    <section className="shared-table" aria-labelledby="shared-table-title">
      <div className="shared-table-header">
        <div>
          <p className="play-kicker">Видно всем игрокам</p>
          <h2 id="shared-table-title">Общий стол</h2>
        </div>
        {round.status === "waiting_for_submissions" && (
          <p className="shared-table-progress" aria-live="polite">
            Мемы на столе: {round.submittedCount} из {round.playerCount}
          </p>
        )}
      </div>

      {submissions.length === 0 ? (
        <p className="empty-table-message">Первый мем скоро появится.</p>
      ) : (
        <div className="shared-table-grid">
          {submissions.map((submission) => {
            const fallbackName = players.find((player) => player.id === submission.playerId)?.displayName;
            const author = submission.playerName || fallbackName || "Игрок";
            const label = `Мем ${author}`;
            const disabled = isSubmissionDisabled?.(submission) ?? false;
            const readOnly = !onSelectSubmission;
            const selected = submission.id === selectedSubmissionId;

            return (
              <button
                key={submission.id}
                type="button"
                className={`shared-table-card${selected ? " shared-table-card-selected" : ""}`}
                aria-label={label}
                aria-disabled={disabled || readOnly}
                aria-pressed={selected}
                onClick={() => {
                  if (!disabled && onSelectSubmission) onSelectSubmission(submission.id);
                }}
              >
                <MemeImage
                  className="shared-table-image"
                  src={submission.meme.imageUrl}
                  alt={submission.meme.title?.trim() || label}
                />
                <span className="shared-table-author">{author}</span>
              </button>
            );
          })}
        </div>
      )}
    </section>
  );
};
