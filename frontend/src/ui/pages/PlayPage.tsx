import React, { useEffect, useRef, useState } from "react";
import { Alert, Button, Tag } from "antd";
import { TrophyOutlined, OrderedListOutlined } from "@ant-design/icons";
import { PageStatus } from "../components/GamePanels";
import { useNavigate, useParams } from "react-router-dom";
import * as api from "../../api/client";
import type { MatchState, MatchStateLastRound, MatchStateRound } from "../../api/types";
import { clearStoredPlayerSession } from "../../auth/playerSession";
import { useMatchState } from "../../hooks/useMatchState";
import { AFKWarningModal, useIdleWarning } from "../components/AFKWarningModal";
import { ConnectionIndicator } from "../components/ConnectionIndicator";
import { GameDrawer } from "../components/GameDrawer";
import { MemeCarousel } from "../components/MemeCarousel";
import { RoundHeader } from "../components/RoundHeader";
import { SessionLostPanel } from "../components/SessionLostPanel";
import { SharedTable } from "../components/SharedTable";
import { ThemeToggleButton } from "../components/UtilityButtons";

type PlayView = "hand" | "table";

type ViewState = {
  roundId: string | null;
  view: PlayView;
};

export function defaultPlayView(round: MatchStateRound, playerId: string | null): PlayView {
  return round.leaderPlayerId === playerId || round.hasSubmitted || round.status === "waiting_for_decision"
    ? "table"
    : "hand";
}

function actionError(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

type WinnerBannerProps = {
  data: MatchStateLastRound;
  onClose: () => void;
};

const WinnerBanner = ({ data, onClose }: WinnerBannerProps) => (
  <Alert
    className="winner-banner"
    role="status"
    type="success"
    showIcon
    icon={<TrophyOutlined />}
    message={`Раунд ${data.roundIndex} — ${data.winnerNames.join(", ")}`}
    description={<span className="situation-text">{data.situationText}</span>}
    action={
      <Button type="text" onClick={onClose}>
        Закрыть
      </Button>
    }
  />
);

export const PlayPage: React.FC = () => {
  const { code } = useParams<{ code: string }>();
  const navigate = useNavigate();
  const { state, loading, error, refresh, session, playerId, unauthorized, connectionStatus } = useMatchState(
    code,
    { useWs: true },
  );

  const [viewState, setViewState] = useState<ViewState>({ roundId: null, view: "table" });
  const [selectedMemeId, setSelectedMemeId] = useState<string | null>(null);
  const [selectedSubmissionId, setSelectedSubmissionId] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [picking, setPicking] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [skipping, setSkipping] = useState(false);
  const [busyPlayerId, setBusyPlayerId] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [winnerBanner, setWinnerBanner] = useState<MatchStateLastRound | null>(null);
  const previousRoundIndexRef = useRef(0);
  const bannerTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const round = state?.currentRound ?? null;
  const isLeader = round?.leaderPlayerId === playerId;
  const isHost = state?.match.hostPlayerId === playerId;
  const currentView =
    round && viewState.roundId !== round.id ? defaultPlayView(round, playerId) : viewState.view;

  const chooseView = (view: PlayView) => {
    setViewState({ roundId: round?.id ?? null, view });
  };

  const { show: afkShow, dismiss: afkDismiss } = useIdleWarning(
    Boolean(session && state?.match.status === "in_progress"),
  );

  useEffect(() => {
    if (!round) return;
    setViewState({ roundId: round.id, view: defaultPlayView(round, playerId) });
    setSelectedMemeId(null);
    setSelectedSubmissionId(null);
    setErr(null);
  }, [playerId, round?.id]);

  useEffect(() => {
    if (state?.match.status === "waiting_for_players" && session && code) {
      navigate(`/match/${code}/lobby`, { replace: true });
    } else if (state?.match.status === "completed" && code) {
      navigate(`/match/${code}/results`, { replace: true });
    }
  }, [code, navigate, session, state?.match.status]);

  useEffect(() => {
    const me = state?.players.find((player) => player.id === playerId);
    if (code && playerId && me && !me.isActive) {
      clearStoredPlayerSession(code);
      navigate("/", { replace: true });
    }
  }, [code, navigate, playerId, state?.players]);

  useEffect(() => {
    const roundIndex = round?.roundIndex ?? 0;
    const lastRound = state?.lastRound;
    if (
      roundIndex > previousRoundIndexRef.current &&
      lastRound &&
      !lastRound.isSkipped &&
      lastRound.roundIndex === roundIndex - 1 &&
      lastRound.winnerNames.length > 0
    ) {
      setWinnerBanner(lastRound);
      if (bannerTimerRef.current) clearTimeout(bannerTimerRef.current);
      bannerTimerRef.current = setTimeout(() => setWinnerBanner(null), 6000);
    }
    previousRoundIndexRef.current = roundIndex;
  }, [round?.roundIndex, state?.lastRound]);

  useEffect(
    () => () => {
      if (bannerTimerRef.current) clearTimeout(bannerTimerRef.current);
    },
    [],
  );

  const handleSubmit = async () => {
    if (!code || !session || !round || !selectedMemeId) return;
    setErr(null);
    setSubmitting(true);
    try {
      await api.submitMeme(code, session.token, selectedMemeId);
      chooseView("table");
      setSelectedMemeId(null);
      await refresh();
    } catch (submitError: unknown) {
      const actual = await refresh();
      if (actual?.currentRound?.id === round.id && actual.currentRound.hasSubmitted) {
        chooseView("table");
        setSelectedMemeId(null);
      } else {
        setErr(actionError(submitError, "Не удалось отправить мем"));
      }
    } finally {
      setSubmitting(false);
    }
  };

  const handleDecision = async () => {
    if (!code || !session || !round || !selectedSubmissionId) return;
    const wasVote = round.canVote;
    setErr(null);
    setPicking(true);
    try {
      if (wasVote) {
        await api.vote(code, session.token, selectedSubmissionId);
      } else {
        await api.leaderPick(code, session.token, [selectedSubmissionId]);
      }
      setSelectedSubmissionId(null);
      await refresh();
    } catch (decisionError: unknown) {
      const actual = await refresh();
      const sameRound = actual?.currentRound?.id === round.id;
      const stillAllowed = wasVote ? actual?.currentRound?.canVote : actual?.currentRound?.canLeaderPick;
      if (sameRound && stillAllowed) {
        setErr(
          actionError(decisionError, wasVote ? "Не удалось проголосовать" : "Не удалось выбрать победителя"),
        );
      } else {
        setSelectedSubmissionId(null);
      }
    } finally {
      setPicking(false);
    }
  };

  const handleSkip = async () => {
    if (!code || !session || !round) return;
    setErr(null);
    setSkipping(true);
    try {
      await api.skipRoundWait(code, session.token);
      await refresh();
      setDrawerOpen(false);
    } catch (skipError: unknown) {
      const actual = await refresh();
      if (actual?.currentRound?.id === round.id) {
        setErr(actionError(skipError, "Не удалось пропустить раунд"));
      } else {
        setDrawerOpen(false);
      }
    } finally {
      setSkipping(false);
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
      } else {
        setErr(actionError(leaveError, "Не удалось выйти из игры"));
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
      if (!actual || (target && target.isActive)) {
        setErr(actionError(kickError, "Не удалось убрать игрока"));
      }
    } finally {
      setBusyPlayerId(null);
    }
  };

  if (!code) return null;
  if (!state && (loading || error)) return <PageStatus error={error} />;
  if (state && (!session || unauthorized)) {
    return (
      <div className="app-shell play-shell">
        <ConnectionIndicator status={connectionStatus} />
        <main className="app-main">
          <SessionLostPanel code={code} matchStatus={state.match.status} />
        </main>
      </div>
    );
  }
  if (!state || !round) return <PageStatus text="Готовим раунд…" />;

  const canSubmit = round.status === "waiting_for_submissions" && !isLeader && !round.hasSubmitted;
  const canVote = round.status === "waiting_for_decision" && round.canVote;
  const canLeaderPick = round.status === "waiting_for_decision" && round.canLeaderPick;
  const canChooseSubmission = canVote || canLeaderPick;
  const me = state.players.find((player) => player.id === playerId);

  return (
    <div className="app-shell play-shell">
      <ConnectionIndicator status={connectionStatus} />
      <AFKWarningModal show={afkShow} onDismiss={afkDismiss} />

      <header className="play-gamebar">
        <div className="play-gamebar-player">
          <span>{me?.displayName ?? "Игрок"}</span>
          {isLeader && <Tag bordered={false}>ведущий</Tag>}
        </div>
        <div className="play-gamebar-actions">
          <ThemeToggleButton />
          <Button icon={<OrderedListOutlined aria-hidden="true" />} onClick={() => setDrawerOpen(true)}>
            Игра и счёт
          </Button>
        </div>
      </header>

      <main className="play-surface">
        <RoundHeader
          roundIndex={round.roundIndex}
          situationLimit={state.match.situationLimit}
          situation={round.situationText}
          viewKey={currentView}
          deadlineAt={round.deadlineAt}
          serverTime={state.serverTime}
        />

        {winnerBanner && <WinnerBanner data={winnerBanner} onClose={() => setWinnerBanner(null)} />}

        {!isLeader && (
          <nav className="play-view-switch" aria-label="Раздел игры">
            <Button
              type={currentView === "hand" ? "primary" : "text"}
              aria-pressed={currentView === "hand"}
              onClick={() => chooseView("hand")}
            >
              Моя рука
            </Button>
            <Button
              type={currentView === "table" ? "primary" : "text"}
              aria-pressed={currentView === "table"}
              onClick={() => chooseView("table")}
            >
              Общий стол
            </Button>
          </nav>
        )}

        {err && <Alert showIcon type="error" message={err} />}

        {currentView === "hand" && !isLeader ? (
          <section className="private-hand" aria-labelledby="private-hand-title">
            <div className="private-hand-heading">
              <div>
                <p className="play-kicker">Видно только вам</p>
                <h2 id="private-hand-title">Моя рука</h2>
              </div>
              {round.hasSubmitted && <p>Мем отправлен. Выбор изменить нельзя.</p>}
            </div>
            <MemeCarousel
              items={state.myHand ?? []}
              selectedId={selectedMemeId}
              readOnly={round.hasSubmitted}
              onSelect={(id) => setSelectedMemeId((selected) => (selected === id ? null : id))}
            />
            {canSubmit && (
              <Button
                type="primary"
                className="play-submit-action"
                disabled={!selectedMemeId || submitting}
                onClick={handleSubmit}
              >
                {submitting ? "Отправляем…" : "Отправить мем"}
              </Button>
            )}
          </section>
        ) : (
          <section className="table-view-panel">
            {isLeader && round.status === "waiting_for_submissions" && (
              <Alert type="info" message="Вы ведущий этого раунда. Мемы появляются на столе сразу." />
            )}
            {!isLeader && round.hasSubmitted && round.status === "waiting_for_submissions" && (
              <Alert type="success" message="Ваш мем на столе. Ждём остальных игроков." />
            )}
            <SharedTable
              round={round}
              players={state.players}
              selectedSubmissionId={selectedSubmissionId}
              onSelectSubmission={
                canChooseSubmission
                  ? (id) => setSelectedSubmissionId((selected) => (selected === id ? null : id))
                  : undefined
              }
              isSubmissionDisabled={(submission) => canVote && submission.playerId === playerId}
            />
            {selectedSubmissionId && canChooseSubmission && (
              <Button
                type="primary"
                className="play-decision-action"
                disabled={picking}
                onClick={handleDecision}
              >
                {picking
                  ? canVote
                    ? "Голосуем…"
                    : "Выбираем…"
                  : canVote
                    ? "Проголосовать"
                    : "Выбрать победителя"}
              </Button>
            )}
            {round.status === "waiting_for_decision" && !canChooseSubmission && (
              <p className="play-context-note">
                {isLeader && state.match.winnerMode === "vote_only"
                  ? "Идёт голосование участников."
                  : state.match.winnerMode === "vote_only"
                    ? "Голос учтён. Ждём остальных."
                    : "Ждём выбор ведущего."}
              </p>
            )}
          </section>
        )}
      </main>

      <GameDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        players={state.players}
        viewerPlayerId={playerId}
        hostPlayerId={state.match.hostPlayerId}
        leaderPlayerId={round.leaderPlayerId}
        submittedCount={round.submittedCount}
        playerCount={round.playerCount}
        onLeave={handleLeave}
        leaving={leaving}
        canSkip={Boolean(isHost)}
        onSkip={handleSkip}
        skipping={skipping}
        onKickPlayer={isHost ? (player) => handleKick(player.id) : undefined}
        busyPlayerId={busyPlayerId}
      />
    </div>
  );
};
