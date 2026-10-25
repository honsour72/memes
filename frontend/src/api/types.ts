export interface MatchStateMatch {
  id: string;
  code: string;
  status: "waiting_for_players" | "in_progress" | "completed" | "abandoned";
  hostPlayerId?: string;
  gameStartedAt?: string;
  maxPlayers: number;
  cardHandSize: number;
  situationLimit?: number;
  timeLimitSeconds?: number;
  roundTimeLimitSeconds?: number;
  winnerMode: "leader_only" | "vote_only";
  allowedTagIds: string[];
  memeTagIds: string[];
  situationTagIds: string[];
  situationTagMode: "only_selected" | "selected_plus_all" | "any";
}

export interface MatchStatePlayer {
  id: string;
  displayName: string;
  joinOrder: number;
  score: number;
  isLeader?: boolean;
  isActive: boolean;
}

export interface MatchStateMeme {
  id: string;
  title?: string | null;
  imageUrl: string;
}

export interface MatchStateSubmission {
  id: string;
  playerId: string;
  playerName: string;
  meme: MatchStateMeme;
}

export interface RoundHistorySubmission extends MatchStateSubmission {
  playerId: string;
  playerName: string;
  isWinner: boolean;
}

export interface RoundHistoryItem {
  roundIndex: number;
  situationId: string;
  situationText: string;
  isSkipped: boolean;
  submissions: RoundHistorySubmission[];
}

export interface MatchStateRound {
  id: string;
  roundIndex: number;
  leaderPlayerId: string;
  situationText: string;
  status: string;
  deadlineAt?: string;
  /** Submitted memes are visible on the shared table as soon as they arrive. */
  submissions?: MatchStateSubmission[];
  /** Player IDs who have already submitted — always present. */
  submittedPlayerIds: string[];
  /** Number of submissions so far */
  submittedCount: number;
  /** Expected submissions (non-leader players) */
  playerCount: number;
  /** True if the current player has already submitted this round */
  hasSubmitted: boolean;
  canVote: boolean;
  canLeaderPick: boolean;
  mySubmission?: MatchStateSubmission | null;
}

/** Info about the round that just completed — used to show winner banner. */
export interface MatchStateLastRound {
  roundIndex: number;
  situationText: string;
  winnerNames: string[];
  isSkipped: boolean;
}

export interface MatchState {
  serverTime?: string;
  match: MatchStateMatch;
  players: MatchStatePlayer[];
  currentRound?: MatchStateRound | null;
  myHand?: MatchStateMeme[];
  lastRound?: MatchStateLastRound | null;
}

export interface JoinMatchResponse {
  match: MatchStateMatch & { createdAt?: string };
  player: { id: string; matchId: string; displayName: string; joinOrder: number; score: number; isActive: boolean };
  playerToken: string;
}
